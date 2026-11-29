package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/devrdn/olymp-db-platform/backend/internal/provisioning"
	"github.com/devrdn/olymp-db-platform/backend/internal/sqlpolicy"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
	"github.com/google/uuid"
)

// The shared contract covers what a single caller can observe; the tests
// below cover racing starts, the work tables and queryproxy's combined
// lookups.
func TestRegistrationsHonoursTheRepositoryContract(t *testing.T) {
	conteststest.RegistrationRepositoryContract(t, func(t *testing.T, run func(context.Context, conteststest.RegistrationTarget)) {
		withTx(t, func(ctx context.Context) {
			accounts := NewUsers(testPool)
			author := makeUser(t, ctx, "author-reg")
			now := txNow(t, ctx)
			run(ctx, conteststest.RegistrationTarget{
				Repo: NewRegistrations(testPool),
				NewUser: func(login, fullName string) uuid.UUID {
					created, err := accounts.Create(ctx, users.User{
						Login: login, FullName: fullName, Status: users.StatusActive, PasswordHash: "not-a-real-hash",
					})
					if err != nil {
						t.Fatalf("create user %q: %v", login, err)
					}
					return created.ID
				},
				NewUserWithEmail: func(login, email string, verified bool) uuid.UUID {
					created, err := accounts.Create(ctx, users.User{
						Login: login, FullName: login, Email: email, Status: users.StatusActive, PasswordHash: "not-a-real-hash",
					})
					if err != nil {
						t.Fatalf("create user %q: %v", login, err)
					}
					if verified {
						if err := accounts.MarkEmailVerified(ctx, created.ID, now); err != nil {
							t.Fatalf("verify %q: %v", login, err)
						}
					}
					return created.ID
				},
				NewContest: func() uuid.UUID { return makeContest(t, ctx, author.ID) },
				// The seeded admin role carries contest.admin_all.
				GrantAdminAll: func(user uuid.UUID) {
					if err := accounts.ReplaceRoles(ctx, user, []string{"admin"}); err != nil {
						t.Fatalf("ReplaceRoles() = %v", err)
					}
				},
				RecordWork: func(registration uuid.UUID) {
					exec(t, ctx, `INSERT INTO participant_notes (registration_id, body, updated_at)
						VALUES ($1, 'kept', now())`, registration)
				},
				Now: func() time.Time { return now },
				Answer: func(contest, registration uuid.UUID, a conteststest.ScoredAnswer) {
					exec(t, ctx, `
						WITH q AS (
							INSERT INTO questions (contest_id, ord, kind, points, is_bonus, is_visible)
							VALUES ($1, (SELECT COALESCE(MAX(ord), 0) + 1 FROM questions WHERE contest_id = $1),
							        'text', $3, $4, true)
							RETURNING id
						)
						INSERT INTO submissions (registration_id, question_id, attempt_no, value, is_correct, points_awarded)
						SELECT $2, q.id, 1, 'an answer', $5, $6 FROM q`,
						contest, registration, a.Points, a.Bonus, a.Correct, a.Awarded)
				},
			})
		})
	})
}

// A recount that starts while another answer's transaction is still open
// must wait for it and count its answer, which the registration's lock its
// caller holds makes it do. Without the lock the recount's snapshot predates
// that commit, and its write would put back a total missing the answer.
// (Answers by one registration already queue behind each other on
// registration_activity; the lock does not rely on that trigger.)
func TestALockedRecountWaitsForAnAnswerStillBeingWritten(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	ctx := t.Context()

	author := makeUser(t, ctx, "author-"+uuid.NewString()[:8])
	student := makeUser(t, ctx, "student-"+uuid.NewString()[:8])
	contestID := makeContest(t, ctx, author.ID)
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = testPool.Exec(clean, `DELETE FROM contests WHERE id = $1`, contestID)
	})
	registrationID := makeRegistration(t, ctx, contestID, student.ID)
	// A stale total, so the waiting recount has a write to make; one that
	// matched the old snapshot would skip the row and never meet the lock.
	if _, err := testPool.Exec(ctx, `UPDATE registrations SET total_score = 3 WHERE id = $1`, registrationID); err != nil {
		t.Fatalf("stale the total: %v", err)
	}
	var question uuid.UUID
	if err := testPool.QueryRow(ctx, `
		INSERT INTO questions (contest_id, ord, kind, points, is_visible)
		VALUES ($1, 1, 'text', 10, true) RETURNING id`, contestID).Scan(&question); err != nil {
		t.Fatalf("create question: %v", err)
	}

	repo := NewRegistrations(testPool)
	uow := storage.NewUnitOfWork(testPool)
	recount := func(ctx context.Context) error {
		if err := repo.Lock(ctx, registrationID); err != nil {
			return err
		}
		return repo.RefreshScores(ctx, []uuid.UUID{registrationID})
	}
	answered := make(chan struct{})
	recounted := make(chan error, 1)
	go func() {
		<-answered
		recounted <- uow.Do(context.Background(), func(ctx context.Context) error {
			return recount(ctx)
		})
	}()
	err := uow.Do(context.Background(), func(ctx context.Context) error {
		if _, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `
			INSERT INTO submissions (registration_id, question_id, attempt_no, value, is_correct, points_awarded)
			VALUES ($1, $2, 1, 'right', true, 10)`, registrationID, question); err != nil {
			return err
		}
		if err := recount(ctx); err != nil {
			return err
		}
		answering, err := backendPID(ctx)
		if err != nil {
			return err
		}
		close(answered)
		// Commit only once the other recount is blocked behind this
		// transaction; one that started after the commit would see the
		// answer and pass for the wrong reason.
		return waitForABackendBlockedBy(t, answering)
	})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if err := <-recounted; err != nil {
		t.Fatalf("recount: %v", err)
	}

	final, err := repo.ByUser(ctx, contestID, student.ID)
	if err != nil {
		t.Fatalf("ByUser() = %v", err)
	}
	if final.TotalScore != 10 {
		t.Errorf("TotalScore = %d, want 10: the recount must count the answer it waited for", final.TotalScore)
	}
}

// waitForABackendBlockedBy polls, from a connection of its own, until some
// backend waits on a lock the backend blocker holds, or gives up after five
// seconds. Tied to blocker, so another test's waiting statement cannot pass it.
func waitForABackendBlockedBy(t *testing.T, blocker int32) error {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		if err := testPool.QueryRow(context.Background(), `
			SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY (pg_blocking_pids(pid)))`,
			blocker).Scan(&waiting); err != nil {
			return err
		}
		if waiting {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("no backend ever waited on a lock backend %d holds", blocker)
}

func TestRefreshScoresRefusesToRunOutsideATransaction(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	if err := NewRegistrations(testPool).RefreshScores(t.Context(), []uuid.UUID{uuid.New()}); err == nil {
		t.Error("RefreshScores() outside a transaction = nil, want a refusal")
	}
}

// A total with no answer behind it is zero, not left as it was: the recount
// reads registrations, so one without submissions is still written.
func TestRefreshScoresZeroesARegistrationWithNoAnswers(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		contest := makeContest(t, ctx, makeUser(t, ctx, "author-recount").ID)
		registration := makeRegistration(t, ctx, contest, makeUser(t, ctx, "student-recount").ID)
		exec(t, ctx, `UPDATE registrations SET total_score = 3 WHERE id = $1`, registration)

		repo := NewRegistrations(testPool)
		if err := repo.Lock(ctx, registration); err != nil {
			t.Fatalf("Lock() = %v", err)
		}
		if err := repo.RefreshScores(ctx, []uuid.UUID{registration}); err != nil {
			t.Fatalf("RefreshScores() = %v", err)
		}
		var total int
		if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx,
			`SELECT total_score FROM registrations WHERE id = $1`, registration).Scan(&total); err != nil {
			t.Fatalf("read the total: %v", err)
		}
		if total != 0 {
			t.Errorf("total_score = %d, want 0", total)
		}
	})
}

// Racers each use their own connection, outside a rolled-back transaction,
// which would serialise the race away. Every racer and the stored row must
// agree on one start time, and exactly one racer must report recording it,
// since that report decides who writes the audit entry. Cleanup deletes the
// contest, cascading to the registration.
func TestStartingConcurrentlyProducesOneStartTimeNotTwo(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	ctx := t.Context()

	author := makeUser(t, ctx, "author-"+uuid.NewString()[:8])
	student := makeUser(t, ctx, "student-"+uuid.NewString()[:8])
	contestID := makeContest(t, ctx, author.ID)
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = testPool.Exec(clean, `DELETE FROM contests WHERE id = $1`, contestID)
	})
	registrationID := makeRegistration(t, ctx, contestID, student.ID)

	repo := NewRegistrations(testPool)
	const racers = 20

	type outcome struct {
		participant contests.Participant
		recorded    bool
		err         error
	}
	results := make(chan outcome, racers)

	var start sync.WaitGroup
	start.Add(1)
	var done sync.WaitGroup
	for i := range racers {
		done.Add(1)
		go func(i int) {
			defer done.Done()
			start.Wait() // all of them go at once
			now := time.Date(2026, 3, 1, 10, 0, i, 0, time.UTC)
			p, recorded, err := repo.Start(context.Background(), registrationID, now)
			results <- outcome{p, recorded, err}
		}(i)
	}
	start.Done()
	done.Wait()
	close(results)

	seen := map[time.Time]int{}
	recorders := 0
	for r := range results {
		if r.err != nil {
			t.Fatalf("Start() = %v", r.err)
		}
		if r.participant.StartedAt == nil {
			t.Fatal("Start() returned a participant with no StartedAt")
		}
		seen[r.participant.StartedAt.UTC()]++
		if r.recorded {
			recorders++
		}
	}

	if recorders != 1 {
		t.Errorf("%d racers reported they recorded the start, want exactly 1", recorders)
	}

	if len(seen) != 1 {
		t.Fatalf("the %d racers saw %d distinct start times, want exactly 1: %v", racers, len(seen), seen)
	}

	final, err := repo.ByUser(context.Background(), contestID, student.ID)
	if err != nil {
		t.Fatalf("ByUser() = %v", err)
	}
	if final.Status != contests.RegistrationActive {
		t.Errorf("status = %q, want %q", final.Status, contests.RegistrationActive)
	}
	for started := range seen {
		if !final.StartedAt.Equal(started) {
			t.Errorf("the stored StartedAt %v does not match what every racer read back %v", final.StartedAt, started)
		}
	}
}

// In a contest on a shared clock nothing sets started_at, so these records
// are the only sign a participant has worked. Each table is checked alone.
func TestAParticipantWithAnythingRecordedHasWork(t *testing.T) {
	for _, tc := range []struct {
		name string
		put  func(t *testing.T, ctx context.Context, registration uuid.UUID)
	}{
		{"a query", func(t *testing.T, ctx context.Context, registration uuid.UUID) {
			exec(t, ctx, `INSERT INTO query_log (registration_id, request_id, sql_text, status, executed_at)
				VALUES ($1, gen_random_uuid(), 'SELECT 1', 'ok', now())`, registration)
		}},
		{"a note", func(t *testing.T, ctx context.Context, registration uuid.UUID) {
			exec(t, ctx, `INSERT INTO participant_notes (registration_id, body, updated_at)
				VALUES ($1, 'kept', now())`, registration)
		}},
		{"an SQL tab", func(t *testing.T, ctx context.Context, registration uuid.UUID) {
			exec(t, ctx, `INSERT INTO participant_sql_tabs (registration_id, title, body, position, updated_at)
				VALUES ($1, 'Tab 1', 'SELECT 1', 0, now())`, registration)
		}},
		{"a signal", func(t *testing.T, ctx context.Context, registration uuid.UUID) {
			exec(t, ctx, `INSERT INTO participant_events (contest_id, registration_id, kind)
				SELECT contest_id, id, 'page_left' FROM registrations WHERE id = $1`, registration)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withTx(t, func(ctx context.Context) {
				repo := NewRegistrations(testPool)
				author := makeUser(t, ctx, "author-work-"+tc.name)
				student := makeUser(t, ctx, "student-work-"+tc.name)
				contest := makeContest(t, ctx, author.ID)
				p, err := repo.Add(ctx, contest, student.ID)
				if err != nil {
					t.Fatalf("Add() = %v", err)
				}

				clean, err := repo.HasWork(ctx, p.ID)
				if err != nil {
					t.Fatalf("HasWork() = %v", err)
				}
				if clean {
					t.Fatal("a registration with nothing behind it reports work")
				}

				tc.put(t, ctx, p.ID)

				has, err := repo.HasWork(ctx, p.ID)
				if err != nil {
					t.Fatalf("HasWork() = %v", err)
				}
				if !has {
					t.Errorf("HasWork() = false, want true with %s recorded", tc.name)
				}
			})
		})
	}
}

func putReadyTemplate(t *testing.T, ctx context.Context, contest uuid.UUID, database string, version int) {
	t.Helper()
	_, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `
		INSERT INTO game_templates (contest_id, template_db, version, init_script, status)
		VALUES ($1, $2, $3, 'SELECT 1', 'ready')`, contest, database, version)
	if err != nil {
		t.Fatalf("insert ready template: %v", err)
	}
}

func putPolicy(t *testing.T, ctx context.Context, contest uuid.UUID, mode string, writable []string) {
	t.Helper()
	_, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `
		INSERT INTO contest_sql_policies (contest_id, mode, writable_tables, allow_create_view, allow_temp_tables, disk_quota_ratio)
		VALUES ($1, $2, $3, true, true, 8)`, contest, mode, writable)
	if err != nil {
		t.Fatalf("insert sql policy: %v", err)
	}
}

// The policy must be the row the test wrote, not a coalesced default.
func TestForRunReadsTheParticipantContestAndReadyGameTogether(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-forrun")
		student := makeUser(t, ctx, "student-forrun")
		contestID := makeContest(t, ctx, author.ID)
		makeRegistration(t, ctx, contestID, student.ID)
		putReadyTemplate(t, ctx, contestID, "game_tpl_forrun", 3)
		putPolicy(t, ctx, contestID, string(sqlpolicy.ModeReadWrite), []string{"suspects"})

		got, err := repo.ForRun(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForRun() = %v", err)
		}
		if got.Participant.UserID != student.ID || got.Participant.ContestID != contestID {
			t.Errorf("participant = %+v, want user %s on contest %s", got.Participant, student.ID, contestID)
		}
		if got.Contest.ID != contestID {
			t.Errorf("contest = %+v, want %s", got.Contest, contestID)
		}
		if got.GameErr != nil {
			t.Fatalf("GameErr = %v, want nil — a ready template exists", got.GameErr)
		}
		if got.Game.Template != "game_tpl_forrun" || got.Game.Version != 3 {
			t.Errorf("game = %+v, want template game_tpl_forrun version 3", got.Game)
		}
		if got.Game.Policy.Mode != sqlpolicy.ModeReadWrite {
			t.Errorf("policy mode = %q, want read_write", got.Game.Policy.Mode)
		}
		if len(got.Game.Policy.WritableTables) != 1 || got.Game.Policy.WritableTables[0] != "suspects" {
			t.Errorf("writable tables = %v, want [suspects]", got.Game.Policy.WritableTables)
		}
		if got.Game.Policy.DiskQuotaRatio != 8 {
			t.Errorf("disk quota ratio = %d, want 8", got.Game.Policy.DiskQuotaRatio)
		}
	})
}

// The participant and contest still come back; only GameErr carries
// provisioning.ErrNoGame.
func TestForRunReportsNoGameForAContestWithoutAReadyTemplate(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-forrun-nogame")
		student := makeUser(t, ctx, "student-forrun-nogame")
		contestID := makeContest(t, ctx, author.ID)
		makeRegistration(t, ctx, contestID, student.ID)

		got, err := repo.ForRun(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForRun() = %v, want a nil top-level error — the participant and contest were found", err)
		}
		if !errors.Is(got.GameErr, provisioning.ErrNoGame) {
			t.Errorf("GameErr = %v, want provisioning.ErrNoGame", got.GameErr)
		}
		if got.Participant.UserID != student.ID {
			t.Errorf("participant = %+v, want user %s even with no game yet", got.Participant, student.ID)
		}
		if !errors.Is(got.InstanceErr, provisioning.ErrNoInstance) {
			t.Errorf("InstanceErr = %v, want provisioning.ErrNoInstance — the registration has no copy", got.InstanceErr)
		}
	})
}

// The instance must match what GameInstances.Of reads.
func TestForRunReadsTheParticipantsOwnInstance(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-forrun-instance")
		student := makeUser(t, ctx, "student-forrun-instance")
		contestID := makeContest(t, ctx, author.ID)
		registration := makeRegistration(t, ctx, contestID, student.ID)
		putReadyTemplate(t, ctx, contestID, "game_tpl_forrun_instance", 3)
		instances := NewGameInstances(testPool)
		if err := instances.Assign(ctx, contestID, registration, "game_db_forrun_instance", 2); err != nil {
			t.Fatalf("Assign() = %v", err)
		}

		got, err := repo.ForRun(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForRun() = %v", err)
		}
		want, err := instances.Of(ctx, registration)
		if err != nil {
			t.Fatalf("Of() = %v", err)
		}
		if got.InstanceErr != nil || got.Instance != want {
			t.Errorf("instance = %+v, %v; want %+v as Of reads it", got.Instance, got.InstanceErr, want)
		}
	})
}

func TestForAccessReadsTheParticipantAndTheContestTogether(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-foraccess")
		student := makeUser(t, ctx, "student-foraccess")
		stranger := makeUser(t, ctx, "stranger-foraccess")
		contestID := makeContest(t, ctx, author.ID)
		makeRegistration(t, ctx, contestID, student.ID)

		participant, contest, err := repo.ForAccess(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForAccess() = %v", err)
		}
		byUser, err := repo.ByUser(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ByUser() = %v", err)
		}
		if !reflect.DeepEqual(participant, byUser) {
			t.Errorf("participant = %+v, want %+v as ByUser reads it", participant, byUser)
		}
		byID, err := NewContests(testPool).ByID(ctx, contestID)
		if err != nil {
			t.Fatalf("ByID() = %v", err)
		}
		if !reflect.DeepEqual(contest, byID) {
			t.Errorf("contest = %+v, want %+v as ByID reads it", contest, byID)
		}

		if _, _, err := repo.ForAccess(ctx, contestID, stranger.ID); !errors.Is(err, contests.ErrParticipantNotFound) {
			t.Errorf("ForAccess(stranger) = %v, want ErrParticipantNotFound", err)
		}
		if _, _, err := repo.ForAccess(ctx, uuid.New(), student.ID); !errors.Is(err, contests.ErrParticipantNotFound) {
			t.Errorf("ForAccess(unknown contest) = %v, want ErrParticipantNotFound", err)
		}
	})
}

// Both participant lookups return the contest as ByID reads it, languages and
// settings included, except that Translations is empty.
func TestParticipantLookupsReadTheContestWithoutItsTranslations(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-lookup-texts")
		student := makeUser(t, ctx, "student-lookup-texts")
		contestID := makeContest(t, ctx, author.ID)
		makeRegistration(t, ctx, contestID, student.ID)
		store := NewContests(testPool)
		if err := store.ReplaceLanguages(ctx, contestID, []contests.ContestLanguage{
			{Code: "en", IsDefault: true}, {Code: "ro"},
		}); err != nil {
			t.Fatalf("ReplaceLanguages() = %v", err)
		}
		if err := store.ReplaceTranslations(ctx, contestID, []contests.Translation{
			{Lang: "en", Title: "Night in the archive", Description: "A long brief."},
			{Lang: "ro", Title: "Noapte în arhivă", Description: "O descriere lungă."},
		}); err != nil {
			t.Fatalf("ReplaceTranslations() = %v", err)
		}
		if _, err := storage.QuerierFrom(ctx, testPool).Exec(ctx,
			`UPDATE contests SET settings = '{"query_rate_limit_per_min": 7}' WHERE id = $1`, contestID); err != nil {
			t.Fatalf("set settings: %v", err)
		}
		staff, err := store.ByID(ctx, contestID)
		if err != nil {
			t.Fatalf("ByID() = %v", err)
		}
		if len(staff.Translations) != 2 || staff.Settings.QueryRateLimitPerMin != 7 {
			t.Fatalf("staff read = %+v, want two translations and a rate of 7", staff)
		}

		_, forAccess, err := repo.ForAccess(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForAccess() = %v", err)
		}
		forRun, err := repo.ForRun(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForRun() = %v", err)
		}
		want := staff
		want.Translations = nil
		for name, got := range map[string]contests.Contest{"ForAccess": forAccess, "ForRun": forRun.Contest} {
			if len(got.Translations) != 0 {
				t.Errorf("%s translations = %v, want none", name, got.Translations)
			}
			got.Translations = nil
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s contest = %+v, want %+v as ByID reads it, translations aside", name, got, want)
			}
		}
	})
}

func TestForRunReportsNoGameForATemplateStillBuilding(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-forrun-building")
		student := makeUser(t, ctx, "student-forrun-building")
		contestID := makeContest(t, ctx, author.ID)
		makeRegistration(t, ctx, contestID, student.ID)
		if _, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `
			INSERT INTO game_templates (contest_id, template_db, version, init_script, status)
			VALUES ($1, 'game_tpl_building2', 1, 'SELECT 1', 'building')`, contestID); err != nil {
			t.Fatalf("insert building template: %v", err)
		}

		got, err := repo.ForRun(ctx, contestID, student.ID)
		if err != nil {
			t.Fatalf("ForRun() = %v", err)
		}
		if !errors.Is(got.GameErr, provisioning.ErrNoGame) {
			t.Errorf("GameErr = %v, want provisioning.ErrNoGame for a template still building", got.GameErr)
		}
	})
}

func TestForRunReportsNotAParticipantForAnUnregisteredUser(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		author := makeUser(t, ctx, "author-forrun-unreg")
		stranger := makeUser(t, ctx, "stranger-forrun")
		contestID := makeContest(t, ctx, author.ID)

		if _, err := repo.ForRun(ctx, contestID, stranger.ID); !errors.Is(err, contests.ErrParticipantNotFound) {
			t.Errorf("ForRun() = %v, want ErrParticipantNotFound", err)
		}
	})
}

func TestForRunReportsNotAParticipantForAnUnknownContest(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		stranger := makeUser(t, ctx, "stranger-forrun-nocontest")

		if _, err := repo.ForRun(ctx, uuid.New(), stranger.ID); !errors.Is(err, contests.ErrParticipantNotFound) {
			t.Errorf("ForRun() = %v, want ErrParticipantNotFound — the same answer a never-registered user gets", err)
		}
	})
}

func TestCountActiveCountsParticipantsWhoseTimeIsRunning(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		repo := NewRegistrations(testPool)
		now := txNow(t, ctx)
		const grace = 5 * time.Minute
		before, err := repo.CountActive(ctx, now, grace)
		if err != nil {
			t.Fatal(err)
		}

		author := makeUser(t, ctx, "author-count-active")
		contest := func(status, timing string, durationMin any, endsIn *time.Duration) uuid.UUID {
			id := makeContest(t, ctx, author.ID)
			var ends *time.Time
			if endsIn != nil {
				e := now.Add(*endsIn)
				ends = &e
			}
			exec(t, ctx, `UPDATE contests SET status = $2, timing = $3, duration_min = $4, ends_at = $5 WHERE id = $1`,
				id, status, timing, durationMin, ends)
			return id
		}
		in := func(d time.Duration) *time.Duration { return &d }
		register := func(contestID uuid.UUID, login, status string, started *time.Duration) {
			user := makeUser(t, ctx, login)
			var at *time.Time
			if started != nil {
				v := now.Add(*started)
				at = &v
			}
			exec(t, ctx, `INSERT INTO registrations (contest_id, user_id, status, started_at) VALUES ($1, $2, $3, $4)`,
				contestID, user.ID, status, at)
		}

		fixed := contest("running", "fixed", nil, in(time.Hour))
		register(fixed, "count-active-fixed-1", "active", in(-time.Minute))
		register(fixed, "count-active-fixed-2", "active", in(-time.Minute))
		register(fixed, "count-active-registered", "registered", nil)
		register(fixed, "count-active-finished", "finished", in(-time.Minute))

		// Past ends_at but inside the grace: a late answer is still accepted.
		graced := contest("running", "fixed", nil, in(-time.Minute))
		register(graced, "count-active-graced", "active", in(-time.Hour))
		// Still running by status, but its time and grace are over.
		lapsed := contest("running", "fixed", nil, in(-time.Hour))
		register(lapsed, "count-active-lapsed", "active", in(-2*time.Hour))

		individual := contest("running", "individual", 60, in(time.Hour))
		register(individual, "count-active-inside", "active", in(-30*time.Minute))
		register(individual, "count-active-outside", "active", in(-90*time.Minute))
		register(individual, "count-active-unstarted", "active", nil)

		// started_at + duration is still ahead, but the contest's own end is not.
		capped := contest("running", "individual", 60, in(-30*time.Minute))
		register(capped, "count-active-capped", "active", in(-10*time.Minute))

		over := contest("finished", "fixed", nil, in(time.Hour))
		register(over, "count-active-over", "active", in(-time.Minute))

		after, err := repo.CountActive(ctx, now, grace)
		if err != nil {
			t.Fatal(err)
		}
		if after-before != 4 {
			t.Errorf("CountActive rose by %d, want 4: two in a running fixed contest, one within its grace and one inside an individual session", after-before)
		}
	})
}

// The count runs every thirty seconds against the largest table, so it must
// be a range of the partial index migration 000065 made for it (CLAUDE.md
// rule 7).
func TestCountActiveReadsItsPartialIndex(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		q := storage.QuerierFrom(ctx, testPool)
		author := makeUser(t, ctx, "author-count-plan")
		contest := makeContest(t, ctx, author.ID)
		exec(t, ctx, `UPDATE contests SET status = 'running', ends_at = now() + interval '1 hour' WHERE id = $1`, contest)
		exec(t, ctx, `
			WITH people AS (
				INSERT INTO users (login, full_name, password_hash)
				SELECT 'count-plan-' || n, 'P', 'x' FROM generate_series(1, 3000) n RETURNING id
			)
			INSERT INTO registrations (contest_id, user_id, status)
			SELECT $1, id, 'registered' FROM people`, contest)
		exec(t, ctx, `UPDATE registrations SET status = 'active' WHERE id IN (
			SELECT id FROM registrations WHERE contest_id = $1 LIMIT 30)`, contest)
		// ANALYZE writes its row estimates in place, where a rollback does not
		// reach them; they are refreshed once the rows are gone, so a later
		// plan test does not price its tables by this one's.
		t.Cleanup(func() {
			for _, table := range []string{"users", "contests", "registrations"} {
				if _, err := testPool.Exec(context.Background(), "ANALYZE "+table); err != nil {
					t.Logf("ANALYZE %s after the test: %v", table, err)
				}
			}
		})
		for _, table := range []string{"users", "contests", "registrations"} {
			exec(t, ctx, "ANALYZE "+table)
		}
		// Whether the planner prefers the index on a table this small is its
		// own arithmetic; what the test owns is that the index can serve the
		// query.
		exec(t, ctx, `SET LOCAL enable_seqscan = off`)

		var raw []byte
		if err := q.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+countActiveSQL, txNow(t, ctx), time.Minute).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var plans []struct {
			Plan planNode `json:"Plan"`
		}
		if err := json.Unmarshal(raw, &plans); err != nil {
			t.Fatal(err)
		}
		var used bool
		var walk func(n planNode)
		walk = func(n planNode) {
			used = used || n.Index == "registrations_active_idx"
			for _, child := range n.Plans {
				walk(child)
			}
		}
		walk(plans[0].Plan)
		if !used {
			t.Errorf("the count does not read registrations_active_idx; plan: %s", raw)
		}
	})
}

func TestLockRefusesToRunOutsideATransaction(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	if err := NewRegistrations(testPool).Lock(t.Context(), uuid.New()); err == nil {
		t.Error("Lock() outside a transaction = nil, want a refusal")
	}
}
