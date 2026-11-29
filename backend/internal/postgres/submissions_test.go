package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/google/uuid"
)

// farDeadline is a deadline no test here means to trip.
var farDeadline = time.Now().UTC().Add(24 * time.Hour)

// The shared contract also run against the in-memory repository; the tests
// below cover what only the real statement can: int4 arithmetic and races.
func TestSubmissionsHonoursTheRepositoryContract(t *testing.T) {
	conteststest.SubmissionRepositoryContract(t, func(t *testing.T, run func(context.Context, conteststest.SubmissionTarget)) {
		withTx(t, func(ctx context.Context) {
			author := makeUser(t, ctx, "author-submit")
			student := makeUser(t, ctx, "student-submit")
			contestID := makeContest(t, ctx, author.ID)
			registrationID := makeRegistration(t, ctx, contestID, student.ID)
			q, err := NewQuestions(testPool).Create(ctx, contests.Question{ContestID: contestID, Kind: contests.KindText, IsVisible: true})
			if err != nil {
				t.Fatalf("Create() = %v", err)
			}
			run(ctx, conteststest.SubmissionTarget{
				Repo: NewSubmissions(testPool), RegistrationID: registrationID, QuestionID: q.ID,
				Now: func() time.Time { return statementNow(t, ctx) },
			})
		})
	})
}

// The largest points and penalty the domain allows must not overflow the
// penalty product into "integer out of range".
func TestInsertNeverOverflowsInt4AtTheDomainsOwnPointsAndPenaltyCeiling(t *testing.T) {
	withTx(t, func(ctx context.Context) {
		author := makeUser(t, ctx, "author-submit-8")
		student := makeUser(t, ctx, "student-submit-8")
		contestID := makeContest(t, ctx, author.ID)
		registrationID := makeRegistration(t, ctx, contestID, student.ID)
		q, err := NewQuestions(testPool).Create(ctx, contests.Question{ContestID: contestID, Kind: contests.KindText, IsVisible: true})
		if err != nil {
			t.Fatalf("Create() = %v", err)
		}

		// A 100% penalty on a question worth the points ceiling.
		const points = 10_000_000
		const penaltyPerAttempt = points

		// 215 * 10,000,000 is the first product above int4's 2,147,483,647.
		const alreadyCommitted = 215
		repo := NewSubmissions(testPool)
		for i := 0; i < alreadyCommitted; i++ {
			if _, err := repo.Insert(ctx, contests.SubmissionRequest{
				RegistrationID: registrationID, QuestionID: q.ID, Value: "wrong",
				Points: points, PenaltyPerAttempt: penaltyPerAttempt, Deadline: farDeadline,
			}); err != nil {
				t.Fatalf("wrong attempt %d: Insert() = %v", i+1, err)
			}
		}

		correct, err := repo.Insert(ctx, contests.SubmissionRequest{
			RegistrationID: registrationID, QuestionID: q.ID, Value: "correct", IsCorrect: true,
			Points: points, PenaltyPerAttempt: penaltyPerAttempt, Deadline: farDeadline,
		})
		if err != nil {
			t.Fatalf("correct attempt after %d wrong ones: Insert() = %v (want no int4 overflow)", alreadyCommitted, err)
		}
		if correct.PointsAwarded != 0 {
			t.Fatalf("PointsAwarded = %d, want 0 (the penalty floors it long before this many attempts)", correct.PointsAwarded)
		}
	})
}

// Racers each use their own connection; withTx would serialise them through
// one. Losers are not retried (that is contests.Service.Submit's job): the
// test checks only that the landed attempt numbers are 1..N, unique, and
// N <= max_attempts.
func TestInsertConcurrentlyNeverExceedsMaxAttemptsOrDuplicatesAnAttemptNumber(t *testing.T) {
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

	// Questions.Create refuses to run outside a transaction, so it gets its
	// own committed one.
	var question contests.Question
	err := storage.NewUnitOfWork(testPool).Do(ctx, func(ctx context.Context) error {
		var err error
		question, err = NewQuestions(testPool).Create(ctx, contests.Question{ContestID: contestID, Kind: contests.KindText, IsVisible: true})
		return err
	})
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}

	const (
		racers      = 30
		maxAttempts = 10
	)
	repo := NewSubmissions(testPool)

	type outcome struct {
		submission contests.Submission
		err        error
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
			max := maxAttempts
			s, err := repo.Insert(context.Background(), contests.SubmissionRequest{
				RegistrationID: registrationID, QuestionID: question.ID,
				Value: "wrong", Deadline: farDeadline, MaxAttempts: &max,
			})
			results <- outcome{s, err}
		}(i)
	}
	start.Done()
	done.Wait()
	close(results)

	seen := map[int]int{}
	succeeded := 0
	for r := range results {
		switch {
		case r.err == nil:
			succeeded++
			seen[r.submission.AttemptNo]++
		case errors.Is(r.err, contests.ErrQuestionClosed), errors.Is(r.err, contests.ErrAttemptConflict):
			// Too late, or lost the race for an attempt number.
		default:
			t.Fatalf("Insert() = %v, want nil, ErrQuestionClosed or ErrAttemptConflict", r.err)
		}
	}

	if succeeded > maxAttempts {
		t.Fatalf("%d submissions succeeded, want at most max_attempts (%d)", succeeded, maxAttempts)
	}
	for attemptNo, count := range seen {
		if count != 1 {
			t.Fatalf("attempt_no %d was recorded %d times, want exactly once", attemptNo, count)
		}
	}
	for n := 1; n <= succeeded; n++ {
		if seen[n] != 1 {
			t.Fatalf("the successful attempt numbers are %v, want exactly {1, ..., %d} with no gaps", seen, succeeded)
		}
	}

	// The table agrees with what the racers saw.
	var stored int
	if err := testPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM submissions WHERE registration_id = $1 AND question_id = $2`,
		registrationID, question.ID).Scan(&stored); err != nil {
		t.Fatalf("count stored submissions: %v", err)
	}
	if stored != succeeded {
		t.Fatalf("stored submissions = %d, want %d (what the racers saw succeed)", stored, succeeded)
	}
}

// An answer that waits for the registration's lock is judged against the
// deadline when it is written, not when its transaction began: now() would be
// the start of the wait and accept an answer that reached the write late.
func TestInsertRefusesAnAnswerWhoseTransactionWaitedPastTheDeadline(t *testing.T) {
	f := makeAnswerFixture(t)
	var holder int32
	release := holdTransaction(t, func(ctx context.Context) error {
		if err := f.registrations.Lock(ctx, f.registrationID); err != nil {
			return err
		}
		var err error
		holder, err = backendPID(ctx)
		return err
	})

	deadline := statementNow(t, t.Context()).Add(400 * time.Millisecond)
	answered := f.answerAsync(contests.SubmissionRequest{Value: "late", Deadline: deadline})
	if err := waitForABackendBlockedBy(t, holder); err != nil {
		t.Fatal(err)
	}
	waitForTheDatabaseClockPast(t, t.Context(), deadline)
	if err := release(); err != nil {
		t.Fatalf("holder: %v", err)
	}
	if err := <-answered; !errors.Is(err, contests.ErrDeadlinePassed) {
		t.Fatalf("Insert() after waiting past the deadline = %v, want ErrDeadlinePassed", err)
	}
}

// waitForTheDatabaseClockPast polls the database's own clock, so the wait does
// not depend on how far this process's clock is from it.
func waitForTheDatabaseClockPast(t *testing.T, ctx context.Context, at time.Time) {
	t.Helper()
	for !statementNow(t, ctx).After(at) {
		time.Sleep(10 * time.Millisecond)
	}
}

// A writer that holds the registration's lock and commits while an answer
// waits must be read by the answer: under READ COMMITTED the question read
// after the lock sees the replaced answers.
func TestAnAnswerWaitingOnTheRegistrationLockReadsWhatTheHolderCommitted(t *testing.T) {
	f := makeAnswerFixture(t)
	questions := NewQuestions(testPool)
	if err := f.uow.Do(t.Context(), func(ctx context.Context) error {
		return questions.ReplaceAnswers(ctx, f.question.ID, []contests.Answer{{MatchKind: contests.MatchExact, Value: "old"}})
	}); err != nil {
		t.Fatalf("set the answers: %v", err)
	}
	var holder int32
	release := holdTransaction(t, func(ctx context.Context) error {
		if err := f.registrations.Lock(ctx, f.registrationID); err != nil {
			return err
		}
		var err error
		if holder, err = backendPID(ctx); err != nil {
			return err
		}
		return questions.ReplaceAnswers(ctx, f.question.ID, []contests.Answer{{MatchKind: contests.MatchExact, Value: "new"}})
	})

	var got contests.Question
	answered := make(chan error, 1)
	go func() {
		answered <- f.uow.Do(context.Background(), func(ctx context.Context) error {
			if err := f.registrations.Lock(ctx, f.registrationID); err != nil {
				return err
			}
			var err error
			got, err = questions.ByID(ctx, f.question.ID)
			return err
		})
	}()
	// Commit only once the answer is blocked behind the holder.
	if err := waitForABackendBlockedBy(t, holder); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("holder: %v", err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("answer: %v", err)
	}
	if len(got.Answers) != 1 || got.Answers[0].Value != "new" {
		t.Fatalf("answers read after the wait = %+v, want the one the holder committed, %q", got.Answers, "new")
	}
}

// A registration held longer than the wait is refused as busy and nothing is
// written, so the participant can simply send the answer again.
func TestAnAnswerWhoseRegistrationStaysLockedIsRefusedAsBusy(t *testing.T) {
	f := makeAnswerFixture(t)
	release := holdTransaction(t, func(ctx context.Context) error {
		return f.registrations.Lock(ctx, f.registrationID)
	})

	err := <-f.answerAsync(contests.SubmissionRequest{Value: "x", Deadline: farDeadline})
	if herr := release(); herr != nil {
		t.Fatalf("holder: %v", herr)
	}
	if !errors.Is(err, contests.ErrRegistrationBusy) {
		t.Fatalf("answer behind a lock held past the wait = %v, want ErrRegistrationBusy", err)
	}
	var rows int
	if err := testPool.QueryRow(t.Context(), `SELECT count(*) FROM submissions WHERE registration_id = $1`, f.registrationID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("submissions after the refusal = %d (%v), want none", rows, err)
	}
}

// The bound covers the wait for the registration's lock only. The insert's
// trigger writes registration_activity, which the query journal and the
// monitor write without that lock; an answer meeting such a hold waits it out
// for as long as the statement timeout allows, however far past the lock's
// bound.
func TestAnAnswerWaitsOutAHoldOnTheActivityRowLongerThanTheLockBound(t *testing.T) {
	f := makeAnswerFixture(t)
	var holder int32
	release := holdTransaction(t, func(ctx context.Context) error {
		var err error
		if holder, err = backendPID(ctx); err != nil {
			return err
		}
		_, err = storage.QuerierFrom(ctx, testPool).Exec(ctx, `
			INSERT INTO registration_activity (registration_id, queries) VALUES ($1, 1)
			ON CONFLICT (registration_id) DO UPDATE SET queries = registration_activity.queries + 1`, f.registrationID)
		return err
	})

	answered := f.answerAsync(contests.SubmissionRequest{Value: "x", Deadline: farDeadline})
	if err := waitForABackendBlockedBy(t, holder); err != nil {
		t.Fatal(err)
	}
	time.Sleep(registrationLockWait + 1500*time.Millisecond)
	if err := release(); err != nil {
		t.Fatalf("holder: %v", err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("answer that waited on the activity row = %v, want it recorded", err)
	}
}
