package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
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
		if _, err := store.LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.contest, AllRegistrations: true}); err != nil {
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
	var holder int32
	release := holdTransaction(t, func(ctx context.Context) error {
		var err error
		if holder, err = backendPID(ctx); err != nil {
			return err
		}
		_, err = NewRejudge(testPool).LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.question.ContestID, AllRegistrations: true})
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
	release := holdTransaction(t, func(ctx context.Context) error {
		return f.registrations.Lock(ctx, f.registrationID)
	})

	err := f.uow.Do(t.Context(), func(ctx context.Context) error {
		_, err := NewRejudge(testPool).LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.question.ContestID, AllRegistrations: true})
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
	release := holdTransaction(t, func(ctx context.Context) error {
		return f.registrations.Lock(ctx, f.registrationID)
	})

	err := f.uow.Do(t.Context(), func(ctx context.Context) error {
		if _, err := storage.QuerierFrom(ctx, testPool).Exec(ctx, `SET LOCAL statement_timeout = '200ms'`); err != nil {
			return err
		}
		_, err := NewRejudge(testPool).LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.question.ContestID, AllRegistrations: true})
		return err
	})
	if herr := release(); herr != nil {
		t.Fatalf("holder: %v", herr)
	}
	if !errors.Is(err, contests.ErrRejudgeBusy) {
		t.Fatalf("rejudge whose lock statement timed out = %v, want ErrRejudgeBusy", err)
	}
}

// The bound is the lock statement's alone: the statements a rejudge runs next
// wait as the session's own setting says.
func TestLockRegistrationsPutsTheLockTimeoutBack(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		f := newWatchFixture(t, ctx)
		f.participant("ann")
		timeout := func() (setting string) {
			t.Helper()
			if err := storage.QuerierFrom(ctx, testPool).QueryRow(ctx, `SELECT current_setting('lock_timeout')`).Scan(&setting); err != nil {
				t.Fatalf("read lock_timeout: %v", err)
			}
			return setting
		}
		before := timeout()

		if _, err := NewRejudge(testPool).LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.contest, AllRegistrations: true}); err != nil {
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
			if _, err := store.LockRegistrations(ctx, contests.RejudgeScope{ContestID: f.question.ContestID, AllRegistrations: true}); err != nil {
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
