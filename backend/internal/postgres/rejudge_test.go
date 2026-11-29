package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/leaderboard"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/google/uuid"
)

func TestRejudgeHonoursTheStoreContract(t *testing.T) {
	conteststest.RejudgeStoreContract(t, func(t *testing.T, run func(context.Context, conteststest.RejudgeTarget)) {
		withTx(t, func(ctx context.Context) {
			author := makeUser(t, ctx, "author-rejudge")
			now := txNow(t, ctx)
			run(ctx, conteststest.RejudgeTarget{
				Store:         NewRejudge(testPool),
				Registrations: NewRegistrations(testPool),
				Questions:     NewQuestions(testPool),
				Submissions:   NewSubmissions(testPool),
				ContestID:     makeContest(t, ctx, author.ID),
				NewRegistration: func(contestID uuid.UUID, name string) uuid.UUID {
					return makeRegistration(t, ctx, contestID, makeUser(t, ctx, name).ID)
				},
				NewContest: func() uuid.UUID { return makeContest(t, ctx, author.ID) },
				Now:        func() time.Time { return now },
			})
		})
	})
}

// rejudgeService is the contest service over PostgreSQL as internal/app
// composes it for a rejudge.
func rejudgeService() *contests.Service {
	return contests.NewService(contests.ServiceConfig{
		Contests:      NewContests(testPool),
		Questions:     NewQuestions(testPool),
		Registrations: NewRegistrations(testPool),
		Submissions:   NewSubmissions(testPool),
		Sequence:      NewSequence(testPool),
		Rejudge:       NewRejudge(testPool),
		Audit:         audit.New(NewAuditSink(testPool)),
		UnitOfWork:    storage.NewUnitOfWork(testPool),
		Gate:          contests.NewGate(0),
		GameReadiness: conteststest.NewGames(),
		Covers:        NewCovers(testPool),
		Appointees:    NewUsers(testPool),
	})
}

// The whole apply on the real schema: answers recorded by the statement
// that records them in production are left alone while the reference answers
// stand, and once those are corrected the submissions, the totals, the
// answer counters and the trail all follow.
func TestARejudgeThroughTheServiceRewritesTheAnswersAndWhatFollowsFromThem(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		organiser := makeUser(t, ctx, "rejudge-organiser")
		contest := makeContest(t, ctx, organiser.ID)
		exec(t, ctx, `UPDATE contests SET status = 'running', starts_at = now() - interval '1 hour',
			ends_at = now() + interval '1 hour' WHERE id = $1`, contest)
		questions, submissions := NewQuestions(testPool), NewSubmissions(testPool)
		q, err := questions.Create(ctx, contests.Question{
			ContestID: contest, Kind: contests.KindText, Points: 10, PenaltyPct: 20, IsVisible: true,
		})
		if err != nil {
			t.Fatalf("Create() = %v", err)
		}
		accept := func(value string) {
			t.Helper()
			if err := questions.ReplaceAnswers(ctx, q.ID, []contests.Answer{{MatchKind: contests.MatchExact, Value: value}}); err != nil {
				t.Fatalf("ReplaceAnswers() = %v", err)
			}
		}
		accept("a")
		ann := makeRegistration(t, ctx, contest, makeUser(t, ctx, "rejudge-ann").ID)
		bob := makeRegistration(t, ctx, contest, makeUser(t, ctx, "rejudge-bob").ID)
		answer := func(registration uuid.UUID, value string) {
			t.Helper()
			if _, err := submissions.Insert(ctx, contests.SubmissionRequest{
				RegistrationID: registration, QuestionID: q.ID, Value: value, IsCorrect: value == "a",
				Points: q.Points, PenaltyPerAttempt: q.Points * q.PenaltyPct / 100, Deadline: txNow(t, ctx).Add(time.Hour),
			}); err != nil {
				t.Fatalf("Insert(%q) = %v", value, err)
			}
		}
		answer(ann, "x")
		answer(ann, "b")
		answer(ann, "a")
		answer(bob, "a")
		if err := NewRegistrations(testPool).RefreshScores(ctx, []uuid.UUID{ann, bob}); err != nil {
			t.Fatalf("RefreshScores() = %v", err)
		}

		service := rejudgeService()
		all := contests.RejudgeScope{ContestID: contest, AllRegistrations: true, AllQuestions: true}
		rejudge := func() contests.RejudgePlan {
			t.Helper()
			plan, err := service.PreviewRejudge(ctx, contests.RejudgeCommand{ActorID: organiser.ID, Scope: all})
			if err != nil {
				t.Fatalf("PreviewRejudge() = %v", err)
			}
			applied, err := service.ApplyRejudge(ctx, contests.RejudgeCommand{
				ActorID: organiser.ID, Scope: all, ExpectedVersion: &plan.ContestVersion, PlanDigest: plan.Digest, ConfirmLosses: true,
			})
			if err != nil {
				t.Fatalf("ApplyRejudge() = %v", err)
			}
			if applied.Digest != plan.Digest {
				t.Fatalf("applied the plan %s, previewed %s", applied.Digest, plan.Digest)
			}
			return applied
		}
		if plan := rejudge(); len(plan.Changes) != 0 || plan.PairsExamined != 2 {
			t.Fatalf("rejudge with the answers unchanged = %+v, want 2 pairs examined and nothing to change", plan)
		}

		accept("b")
		before, err := NewContests(testPool).ByID(ctx, contest)
		if err != nil {
			t.Fatalf("ByID() = %v", err)
		}
		plan := rejudge()
		if plan.Gainers != 1 || plan.Losers != 1 || plan.Reopened != 1 || plan.NetPoints != -8 {
			t.Errorf("plan = %+v, want ann gaining 2, bob losing 10 with his question open again", plan)
		}

		rows, err := storage.QuerierFrom(ctx, testPool).Query(ctx, `
			SELECT s.registration_id, s.attempt_no, s.is_correct, s.points_awarded, s.after_solve
			FROM submissions s WHERE s.question_id = $1 ORDER BY s.registration_id = $2 DESC, s.attempt_no`, q.ID, ann)
		if err != nil {
			t.Fatalf("read the submissions: %v", err)
		}
		var got []string
		for rows.Next() {
			var (
				registration        uuid.UUID
				attempt, points     int
				correct, afterSolve bool
			)
			if err := rows.Scan(&registration, &attempt, &correct, &points, &afterSolve); err != nil {
				t.Fatalf("scan a submission: %v", err)
			}
			got = append(got, fmt.Sprintf("%d:%t/%d/%t", attempt, correct, points, afterSolve))
		}
		rows.Close()
		want := []string{"1:false/0/false", "2:true/8/false", "3:false/0/true", "1:false/0/false"}
		if !slices.Equal(got, want) {
			t.Errorf("submissions (attempt:correct/points/after-solve), ann's then bob's = %v, want %v", got, want)
		}

		total := func(registration uuid.UUID) (total int) {
			t.Helper()
			if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx,
				`SELECT total_score FROM registrations WHERE id = $1`, registration).Scan(&total); err != nil {
				t.Fatalf("read the total: %v", err)
			}
			return total
		}
		if total(ann) != 8 || total(bob) != 0 {
			t.Errorf("totals = %d and %d, want 8 for ann and 0 for bob", total(ann), total(bob))
		}
		if c := readAnswerCounters(t, ctx, ann); c.correct != 1 || c.wrong != 1 {
			t.Errorf("ann's counters = %+v, want 1 correct and 1 wrong: the attempt after the solve is neither", c)
		}
		if c := readAnswerCounters(t, ctx, bob); c.correct != 0 || c.wrong != 1 {
			t.Errorf("bob's counters = %+v, want none correct and 1 wrong", c)
		}

		after, err := NewContests(testPool).ByID(ctx, contest)
		if err != nil {
			t.Fatalf("ByID() = %v", err)
		}
		if after.Version != before.Version {
			t.Errorf("the rejudge moved the contest's version from %d to %d, want it left alone", before.Version, after.Version)
		}

		var entries, withAnAnswer int
		if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE payload::text LIKE '%"value"%')
			FROM audit_log WHERE action = $1 AND entity_id = $2`,
			audit.ActionContestRejudge, contest.String()).Scan(&entries, &withAnAnswer); err != nil {
			t.Fatalf("read the trail: %v", err)
		}
		if entries != 2 || withAnAnswer != 0 {
			t.Errorf("the trail holds %d rejudge entries, %d with a value key, want the 2 applies and none", entries, withAnAnswer)
		}
	})
}

// Review focus 5: a frozen table is cut off at the freeze on submitted_at,
// which a rejudge never moves, so it shows the answers given before the
// freeze graded by the corrected list, and none given after; the staff table
// shows everything regraded.
func TestAFrozenTableRanksTheAnswersBeforeTheFreezeByTheRejudgesGrading(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		organiser := makeUser(t, ctx, "frozen-organiser")
		contest := makeContest(t, ctx, organiser.ID)
		exec(t, ctx, `UPDATE contests SET status = 'finished', starts_at = $2, ends_at = $3,
			leaderboard_freeze_min = 30 WHERE id = $1`, contest, boardAt(0), boardAt(120))
		questions := NewQuestions(testPool)
		q, err := questions.Create(ctx, contests.Question{ContestID: contest, Kind: contests.KindText, Points: 10, IsVisible: true})
		if err != nil {
			t.Fatalf("Create() = %v", err)
		}
		if err := questions.ReplaceAnswers(ctx, q.ID, []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}}); err != nil {
			t.Fatalf("ReplaceAnswers() = %v", err)
		}
		registrations := map[string]uuid.UUID{}
		answer := func(login, value string, minute int) {
			t.Helper()
			id := makeRegistration(t, ctx, contest, makeUser(t, ctx, login).ID)
			exec(t, ctx, `UPDATE registrations SET created_at = $2 WHERE id = $1`, id, boardAt(0))
			correct, points := value == "a", 0
			if correct {
				points = q.Points
			}
			exec(t, ctx, `
				INSERT INTO submissions (registration_id, question_id, attempt_no, value, is_correct, points_awarded, submitted_at)
				VALUES ($1, $2, 1, $3, $4, $5, $6)`, id, q.ID, value, correct, points, boardAt(minute))
			registrations[login] = id
		}
		answer("frozen-ann", "b", 10)
		answer("frozen-bob", "a", 20)
		answer("frozen-cat", "b", 100) // after the freeze, at minute 90
		ids := []uuid.UUID{registrations["frozen-ann"], registrations["frozen-bob"], registrations["frozen-cat"]}
		if err := NewRegistrations(testPool).RefreshScores(ctx, ids); err != nil {
			t.Fatalf("RefreshScores() = %v", err)
		}

		if err := questions.ReplaceAnswers(ctx, q.ID, []contests.Answer{{MatchKind: contests.MatchExact, Value: "b"}}); err != nil {
			t.Fatalf("ReplaceAnswers() = %v", err)
		}
		service := rejudgeService()
		all := contests.RejudgeScope{ContestID: contest, AllRegistrations: true, AllQuestions: true}
		plan, err := service.PreviewRejudge(ctx, contests.RejudgeCommand{ActorID: organiser.ID, Scope: all})
		if err != nil {
			t.Fatalf("PreviewRejudge() = %v", err)
		}
		if _, err := service.ApplyRejudge(ctx, contests.RejudgeCommand{
			ActorID: organiser.ID, Scope: all, ExpectedVersion: &plan.ContestVersion, PlanDigest: plan.Digest, ConfirmLosses: true,
		}); err != nil {
			t.Fatalf("ApplyRejudge() = %v", err)
		}

		board := leaderboard.NewService(leaderboard.Config{
			Contests:     NewContests(testPool),
			Participants: NewRegistrations(testPool),
			Standings:    NewLeaderboard(testPool),
			Audit:        audit.New(NewAuditSink(testPool)),
			UnitOfWork:   storage.NewUnitOfWork(testPool),
			Now:          func() time.Time { return boardAt(180) },
		})
		points := func(rows []leaderboard.Row) map[string]int {
			out := map[string]int{}
			for _, row := range rows {
				out[row.Login] = row.Points
			}
			return out
		}
		places := func(rows []leaderboard.Row) map[string]int {
			out := map[string]int{}
			for _, row := range rows {
				out[row.Login] = row.Place
			}
			return out
		}
		public, err := board.Public(ctx, contest)
		if err != nil {
			t.Fatalf("Public() = %v", err)
		}
		if public.State != leaderboard.StateFrozen {
			t.Fatalf("state = %s, want frozen", public.State)
		}
		if got := points(public.Rows); got["frozen-ann"] != 10 || got["frozen-bob"] != 0 || got["frozen-cat"] != 0 {
			t.Errorf("frozen points = %v, want ann's answer before the freeze worth 10 now, bob's nothing, cat's not shown", got)
		}
		if got := places(public.Rows); got["frozen-ann"] != 1 || got["frozen-bob"] != 2 || got["frozen-cat"] != 0 {
			t.Errorf("frozen places = %v, want ann first, bob second, cat unplaced: her answer came after the freeze", got)
		}
		live, err := board.Live(ctx, contest)
		if err != nil {
			t.Fatalf("Live() = %v", err)
		}
		if got := points(live.Rows); got["frozen-ann"] != 10 || got["frozen-bob"] != 0 || got["frozen-cat"] != 10 {
			t.Errorf("staff points = %v, want ann's and cat's answers worth 10, bob's nothing", got)
		}
	})
}

// everything is the fixture's whole contest as a rejudge's scope.
func (f answerFixture) everything() contests.RejudgeScope {
	return contests.RejudgeScope{ContestID: f.question.ContestID, AllRegistrations: true, AllQuestions: true}
}

// storeAnAnswer commits one wrong answer of the fixture's registration, which
// is what puts the registration among those a rejudge locks.
func (f answerFixture) storeAnAnswer(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(t.Context(), `
		INSERT INTO submissions (registration_id, question_id, attempt_no, value, is_correct)
		VALUES ($1, $2, 1, 'stored', false)`, f.registrationID, f.question.ID); err != nil {
		t.Fatalf("store an answer: %v", err)
	}
}

// answerCounters is the part of registration_activity the answers feed.
type answerCounters struct {
	correct, wrong, blind int
	lastAnswerAt          time.Time
}

func readAnswerCounters(t *testing.T, ctx context.Context, registration uuid.UUID) answerCounters {
	t.Helper()
	var c answerCounters
	if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx, `
		SELECT correct, wrong, blind, last_answer_at FROM registration_activity WHERE registration_id = $1`,
		registration).Scan(&c.correct, &c.wrong, &c.blind, &c.lastAnswerAt); err != nil {
		t.Fatalf("read the answer counters: %v", err)
	}
	return c
}

func blindAnswers(t *testing.T, ctx context.Context, registration uuid.UUID) map[uuid.UUID]bool {
	t.Helper()
	rows, err := storage.QuerierFrom(ctx, testPool).Query(ctx,
		`SELECT id FROM submissions WHERE registration_id = $1 AND blind`, registration)
	if err != nil {
		t.Fatalf("read the blind answers: %v", err)
	}
	defer rows.Close()
	blind := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("read a blind answer: %v", err)
		}
		blind[id] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the blind answers: %v", err)
	}
	return blind
}

// The counters and the blind mark are written by the submissions insert
// trigger, which a regrade's UPDATE does not fire: the regrade recounts them
// by the trigger's definitions, and a query that finishes afterwards still
// clears the mark it explains.
func TestARegradeRecountsTheAnswerCountersAndTheBlindMarks(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		f := newWatchFixture(t, ctx)
		q1, q2, q3, q4 := f.question, f.makeQuestion(2), f.makeQuestion(3), f.makeQuestion(4)
		ann, _ := f.participant("ann")
		bob, _ := f.participant("bob")
		minute := func(n int) time.Time { return f.at(time.Duration(n) * time.Minute) }

		s1 := f.answer(ann, q1, 1, false, minute(1))
		f.query(ann, "SELECT 1", "ok", "", minute(2))
		s2 := f.answer(ann, q2, 1, false, minute(3))
		s3 := f.answer(ann, q3, 1, true, minute(4))
		s4 := f.answer(ann, q1, 2, false, minute(5))
		inFlight := f.query(ann, "SELECT 2", "running", "", minute(6))
		s5 := f.answer(ann, q4, 1, false, minute(7))
		s6 := f.answer(ann, q4, 2, true, minute(8))
		f.answer(bob, q1, 1, true, minute(1))
		if got := readAnswerCounters(t, ctx, ann); got.correct != 2 || got.wrong != 4 || got.blind != 2 {
			t.Fatalf("counters the trigger kept = %+v, want 2 correct, 4 wrong, 2 blind", got)
		}

		row := func(id, question uuid.UUID, correct bool, points int, afterSolve bool) contests.RegradedRow {
			return contests.RegradedRow{SubmissionID: id, RegistrationID: ann, QuestionID: question,
				IsCorrect: correct, PointsAwarded: points, AfterSolve: afterSolve}
		}
		store := NewRejudge(testPool)
		if _, err := store.LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.contest, AllRegistrations: true, AllQuestions: true}); err != nil {
			t.Fatalf("LockRegistrations() = %v", err)
		}
		if err := store.WriteRegrade(ctx, f.contest, []contests.RegradedRow{
			row(s1, q1, true, 10, false),
			row(s4, q1, false, 0, true),
			row(s2, q2, true, 10, false),
			row(s3, q3, false, 0, false),
			row(s5, q4, true, 10, false),
			row(s6, q4, false, 0, true),
		}, nil); err != nil {
			t.Fatalf("WriteRegrade() = %v", err)
		}

		blind := blindAnswers(t, ctx, ann)
		for _, tc := range []struct {
			id   uuid.UUID
			want bool
			why  string
		}{
			{s1, true, "newly correct, and no query ran before it"},
			{s2, false, "newly correct, with a successful query since the previous answer"},
			{s3, false, "no longer correct"},
			{s4, false, "after the solve"},
			{s5, true, "newly correct, and the only query in its window has not finished"},
			{s6, false, "after the solve, where it was correct and blind"},
		} {
			if blind[tc.id] != tc.want {
				t.Errorf("blind = %v, want %v: %s", blind[tc.id], tc.want, tc.why)
			}
		}
		// Correct: s1, s2, s5. Wrong: s3 alone, since the two attempts after
		// a solve are neither.
		if got := readAnswerCounters(t, ctx, ann); got.correct != 3 || got.wrong != 1 || got.blind != 2 || !got.lastAnswerAt.Equal(minute(8)) {
			t.Errorf("counters after the regrade = %+v, want 3 correct, 1 wrong, 2 blind, last at %v", got, minute(8))
		}
		if got := readAnswerCounters(t, ctx, bob); got.correct != 1 || got.wrong != 0 || got.blind != 1 {
			t.Errorf("counters of a registration the regrade did not name = %+v, want them as they were", got)
		}

		f.exec(`UPDATE query_log SET status = 'ok', completed_at = $2 WHERE id = $1`, inFlight, minute(9))
		if blind := blindAnswers(t, ctx, ann); blind[s5] || !blind[s1] {
			t.Errorf("blind answers after the query in flight succeeded = %v, want the answer it preceded cleared and the other kept", blind)
		}
		if got := readAnswerCounters(t, ctx, ann); got.blind != 1 || got.correct != 3 || got.wrong != 1 {
			t.Errorf("counters after the query in flight succeeded = %+v, want 1 blind and the rest unchanged", got)
		}
	})
}

// An answer and a rejudge take the same lock, so neither writes a
// registration's submissions while the other holds it.
func TestAnAnswerWaitsForTheRejudgeHoldingItsRegistration(t *testing.T) {
	f := makeAnswerFixture(t)
	f.storeAnAnswer(t)
	var holder int32
	release := holdTransaction(t, func(ctx context.Context) error {
		var err error
		if holder, err = backendPID(ctx); err != nil {
			return err
		}
		_, err = NewRejudge(testPool).LockRegistrations(ctx, f.everything())
		return err
	})

	answered := f.answerAsync(contests.SubmissionRequest{Value: "x", Deadline: farDeadline})
	if err := waitForABackendBlockedBy(t, holder); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("rejudge: %v", err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("answer that waited for the rejudge = %v, want it recorded", err)
	}
}

// Registrations held by answers for longer than the wait refuse the rejudge
// as busy, and the organiser runs it again.
func TestARejudgeWhoseRegistrationsStayLockedIsRefusedAsBusy(t *testing.T) {
	f := makeAnswerFixture(t)
	f.storeAnAnswer(t)
	release := holdTransaction(t, func(ctx context.Context) error {
		return f.registrations.Lock(ctx, f.registrationID)
	})

	err := f.uow.Do(t.Context(), func(ctx context.Context) error {
		_, err := NewRejudge(testPool).LockRegistrations(ctx, f.everything())
		return err
	})
	if herr := release(); herr != nil {
		t.Fatalf("holder: %v", herr)
	}
	if !errors.Is(err, contests.ErrRejudgeBusy) {
		t.Fatalf("rejudge behind a lock held past the wait = %v, want ErrRejudgeBusy", err)
	}
}

// The statement timeout ending the lock statement is busy too (lockRows).
func TestARejudgeWhoseLockStatementTimesOutIsRefusedAsBusy(t *testing.T) {
	f := makeAnswerFixture(t)
	f.storeAnAnswer(t)
	release := holdTransaction(t, func(ctx context.Context) error {
		return f.registrations.Lock(ctx, f.registrationID)
	})

	err := f.uow.Do(t.Context(), func(ctx context.Context) error {
		if _, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `SET LOCAL statement_timeout = '200ms'`); err != nil {
			return err
		}
		_, err := NewRejudge(testPool).LockRegistrations(ctx, f.everything())
		return err
	})
	if herr := release(); herr != nil {
		t.Fatalf("holder: %v", herr)
	}
	if !errors.Is(err, contests.ErrRejudgeBusy) {
		t.Fatalf("rejudge whose lock statement timed out = %v, want ErrRejudgeBusy", err)
	}
}

// A statement of the apply's transaction ended by the statement timeout is
// contention, not a failure: the organiser is told to run the rejudge again,
// and what the transaction had written is gone.
func TestAnApplyWhoseStatementTimesOutIsRefusedAsBusyAndWritesNothing(t *testing.T) {
	f := makeAnswerFixture(t)
	err := NewRejudge(testPool).Apply(t.Context(), func(ctx context.Context) error {
		querier := storage.QuerierFrom(ctx, testPool)
		if _, err := querier.Exec(ctx, `UPDATE registrations SET total_score = 99 WHERE id = $1`, f.registrationID); err != nil {
			return err
		}
		if _, err := querier.Exec(ctx, `SET LOCAL statement_timeout = '50ms'`); err != nil {
			return err
		}
		_, err := querier.Exec(ctx, `SELECT pg_sleep(5)`)
		return fmt.Errorf("a statement of the apply: %w", err)
	})
	if !errors.Is(err, contests.ErrRejudgeBusy) {
		t.Fatalf("Apply() whose statement timed out = %v, want ErrRejudgeBusy", err)
	}
	var total int
	if err := testPool.QueryRow(t.Context(), `SELECT total_score FROM registrations WHERE id = $1`, f.registrationID).Scan(&total); err != nil {
		t.Fatalf("read the total: %v", err)
	}
	if total != 0 {
		t.Errorf("total_score after the refused apply = %d, want 0: its transaction rolled back", total)
	}
}

// A preview's statement the database cancels is the same answer as an
// apply's, not an internal error.
func TestASnapshotWhoseStatementTimesOutIsRefusedAsBusy(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	err := NewRejudge(testPool).Snapshot(t.Context(), func(ctx context.Context) error {
		querier := storage.QuerierFrom(ctx, testPool)
		if _, err := querier.Exec(ctx, `SET LOCAL statement_timeout = '50ms'`); err != nil {
			return err
		}
		_, err := querier.Exec(ctx, `SELECT pg_sleep(5)`)
		return fmt.Errorf("a statement of the preview: %w", err)
	})
	if !errors.Is(err, contests.ErrRejudgeBusy) {
		t.Fatalf("Snapshot() whose statement timed out = %v, want ErrRejudgeBusy", err)
	}
}

// Two applies that each hold what the other waits for: the database ends one
// of them as the deadlock's victim, which is answered busy, and the other
// goes through.
func TestAnApplyChosenAsADeadlockVictimIsRefusedAsBusy(t *testing.T) {
	if testPool == nil {
		t.Skip("set CORE_DB_DSN to run the database tests")
	}
	first, second := rand.Int64(), rand.Int64()
	lock := func(ctx context.Context, key int64) error {
		_, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, key)
		return err
	}
	store := NewRejudge(testPool)
	holding := make(chan struct{}, 2)
	proceed := make(chan struct{})
	apply := func(mine, theirs int64) error {
		return store.Apply(context.Background(), func(ctx context.Context) error {
			err := lock(ctx, mine)
			holding <- struct{}{}
			if err != nil {
				return err
			}
			<-proceed
			return lock(ctx, theirs)
		})
	}
	results := make(chan error, 2)
	go func() { results <- apply(first, second) }()
	go func() { results <- apply(second, first) }()
	<-holding
	<-holding
	close(proceed)

	a, b := <-results, <-results
	if a == nil {
		a, b = b, a
	}
	if !errors.Is(a, contests.ErrRejudgeBusy) || b != nil {
		t.Fatalf("the two applies ended %v and %v, want one ErrRejudgeBusy and one through", a, b)
	}
}

// The bound is the lock statement's alone: the statements a rejudge runs next
// wait as the session's own setting says.
func TestLockRegistrationsPutsTheLockTimeoutBack(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		f := newWatchFixture(t, ctx)
		ann, _ := f.participant("ann")
		f.answer(ann, f.question, 1, false, f.at(time.Minute))
		timeout := func() (setting string) {
			t.Helper()
			if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx, `SELECT current_setting('lock_timeout')`).Scan(&setting); err != nil {
				t.Fatalf("read lock_timeout: %v", err)
			}
			return setting
		}
		before := timeout()

		if _, err := NewRejudge(testPool).LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.contest, AllRegistrations: true, AllQuestions: true}); err != nil {
			t.Fatalf("LockRegistrations() = %v", err)
		}
		if after := timeout(); after != before {
			t.Errorf("lock_timeout after LockRegistrations = %q, want it back at %q", after, before)
		}
	})
}

// A query's completion writes registration_activity and then the blind mark,
// under no registration lock. A regrade that judged blind while a completion
// was still uncommitted would leave the answer marked blind for good, with
// nothing left to clear it: it waits for the completion instead.
func TestARegradeWaitsForAQueryCompletionStillBeingWritten(t *testing.T) {
	f := makeAnswerFixture(t)
	ctx := t.Context()
	var (
		inFlight int64
		answered uuid.UUID
	)
	if err := testPool.QueryRow(ctx, `
		INSERT INTO query_log (registration_id, request_id, sql_text, status, executed_at)
		VALUES ($1, gen_random_uuid(), 'SELECT 1', 'running', now() - interval '1 minute') RETURNING id`,
		f.registrationID).Scan(&inFlight); err != nil {
		t.Fatalf("journal a query: %v", err)
	}
	if err := testPool.QueryRow(ctx, `
		INSERT INTO submissions (registration_id, question_id, attempt_no, value, is_correct)
		VALUES ($1, $2, 1, 'x', false) RETURNING id`, f.registrationID, f.question.ID).Scan(&answered); err != nil {
		t.Fatalf("record an answer: %v", err)
	}

	var completing int32
	release := holdTransaction(t, func(ctx context.Context) error {
		var err error
		if completing, err = backendPID(ctx); err != nil {
			return err
		}
		_, err = storage.QuerierFrom(ctx, testPool).Exec(ctx, `UPDATE query_log SET status = 'ok' WHERE id = $1`, inFlight)
		return err
	})
	regraded := make(chan error, 1)
	go func() {
		regraded <- f.uow.Do(context.Background(), func(ctx context.Context) error {
			store := NewRejudge(testPool)
			if _, err := store.LockRegistrations(ctx, f.everything()); err != nil {
				return err
			}
			return store.WriteRegrade(ctx, f.question.ContestID, []contests.RegradedRow{{
				SubmissionID: answered, RegistrationID: f.registrationID, QuestionID: f.question.ID, IsCorrect: true,
			}}, nil)
		})
	}()
	if err := waitForABackendBlockedBy(t, completing); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("completion: %v", err)
	}
	if err := <-regraded; err != nil {
		t.Fatalf("regrade: %v", err)
	}

	if blind := blindAnswers(t, ctx, f.registrationID); blind[answered] {
		t.Error("the answer is marked blind, though the query before it succeeded")
	}
	if got := readAnswerCounters(t, ctx, f.registrationID); got.correct != 1 || got.wrong != 0 || got.blind != 0 {
		t.Errorf("counters = %+v, want 1 correct and none wrong or blind", got)
	}
}
