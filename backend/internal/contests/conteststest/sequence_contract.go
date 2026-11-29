package conteststest

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/google/uuid"
)

// SequenceTarget is a gate over a contest with no questions yet, and the
// repositories that write what it reads. State is arranged only through those
// repositories, as in production, never through anything only a fake offers.
type SequenceTarget struct {
	Gate            contests.SequentialGate
	Questions       contests.QuestionRepository
	Submissions     contests.SubmissionRepository
	ContestID       uuid.UUID
	RegistrationID  uuid.UUID
	NewRegistration func() uuid.UUID
	NewContest      func() uuid.UUID
	// Reach arranges what a rejudge writes: the highest position the
	// registration reached, kept open whatever the answers say now.
	Reach func(ctx context.Context, registrationID uuid.UUID, ord int)
	// Now is the submission store's clock, which deadlines are checked
	// against.
	Now func() time.Time
}

// SequentialGateContract is what every contests.SequentialGate must do; both
// the in-memory SequentialProgress and postgres.Sequence run it. each prepares
// a fresh target for one case, calls run with it, and cleans up.
func SequentialGateContract(t *testing.T, each func(t *testing.T, run func(context.Context, SequenceTarget))) {
	type shape struct {
		contest     uuid.UUID
		hidden      bool
		maxAttempts *int
	}
	create := func(t *testing.T, ctx context.Context, target SequenceTarget, s shape) contests.Question {
		t.Helper()
		if s.contest == uuid.Nil {
			s.contest = target.ContestID
		}
		q, err := target.Questions.Create(ctx, contests.Question{
			ContestID: s.contest, Kind: contests.KindText, Points: 5,
			MaxAttempts: s.maxAttempts, IsVisible: !s.hidden,
		})
		if err != nil {
			t.Fatalf("Create() = %v", err)
		}
		return q
	}
	question := func(t *testing.T, ctx context.Context, target SequenceTarget) contests.Question {
		t.Helper()
		return create(t, ctx, target, shape{})
	}
	capped := func(t *testing.T, ctx context.Context, target SequenceTarget, max int) contests.Question {
		t.Helper()
		return create(t, ctx, target, shape{maxAttempts: &max})
	}
	// answer records one answer the way Submit does, with the question's cap,
	// so the write is refused where Submit's would be.
	answer := func(t *testing.T, ctx context.Context, target SequenceTarget, registration uuid.UUID, q contests.Question, correct bool) {
		t.Helper()
		if _, err := target.Submissions.Insert(ctx, contests.SubmissionRequest{
			RegistrationID: registration,
			QuestionID:     q.ID,
			Value:          "an answer",
			IsCorrect:      correct,
			Points:         q.Points,
			MaxAttempts:    q.MaxAttempts,
			Deadline:       target.Now().Add(24 * time.Hour),
		}); err != nil {
			t.Fatalf("Insert() = %v", err)
		}
	}
	openThrough := func(t *testing.T, ctx context.Context, target SequenceTarget, registration uuid.UUID, contest uuid.UUID) int {
		t.Helper()
		got, err := target.Gate.OpenThroughOf(ctx, contest, []uuid.UUID{registration})
		if err != nil {
			t.Fatalf("OpenThroughOf() = %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("OpenThroughOf(one registration) = %v, want its position alone", got)
		}
		return got[registration]
	}
	expectOpenThrough := func(t *testing.T, ctx context.Context, target SequenceTarget, want int, why string) {
		t.Helper()
		if got := openThrough(t, ctx, target, target.RegistrationID, target.ContestID); got != want {
			t.Errorf("OpenThroughOf() = %d, want %d: %s", got, want, why)
		}
	}

	t.Run("a contest with no questions is open through everything", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			expectOpenThrough(t, ctx, target, math.MaxInt, "there is no question to point at")
		})
	})

	t.Run("the first question is open before anything is answered", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			question(t, ctx, target)

			expectOpenThrough(t, ctx, target, q1.Ord, "the first question is the lowest one not closed")
		})
	})

	t.Run("a correct answer closes a question", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := question(t, ctx, target)
			question(t, ctx, target)
			answer(t, ctx, target, target.RegistrationID, q1, true)

			expectOpenThrough(t, ctx, target, q2.Ord, "question 1 is closed")
		})
	})

	t.Run("spending every attempt closes a question", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := capped(t, ctx, target, 2)
			q2 := question(t, ctx, target)

			answer(t, ctx, target, target.RegistrationID, q1, false)
			expectOpenThrough(t, ctx, target, q1.Ord, "one of question 1's two attempts is left")

			answer(t, ctx, target, target.RegistrationID, q1, false)
			expectOpenThrough(t, ctx, target, q2.Ord, "both of question 1's attempts are spent")
		})
	})

	t.Run("wrong answers never close a question without a cap", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			question(t, ctx, target)
			for range 3 {
				answer(t, ctx, target, target.RegistrationID, q1, false)
			}

			expectOpenThrough(t, ctx, target, q1.Ord, "question 1 has no cap and no correct answer")
		})
	})

	t.Run("every question before the target must be closed, not only the last", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := question(t, ctx, target)
			q3 := question(t, ctx, target)
			answer(t, ctx, target, target.RegistrationID, q2, true)

			expectOpenThrough(t, ctx, target, q1.Ord, "question 1 is the lowest one not closed, whatever follows it")

			answer(t, ctx, target, target.RegistrationID, q1, true)
			expectOpenThrough(t, ctx, target, q3.Ord, "questions 1 and 2 are both closed")
		})
	})

	t.Run("every position is open once every question is closed", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := capped(t, ctx, target, 1)
			answer(t, ctx, target, target.RegistrationID, q1, true)
			answer(t, ctx, target, target.RegistrationID, q2, false)

			expectOpenThrough(t, ctx, target, math.MaxInt, "one question is answered and the other's only attempt is spent")
		})
	})

	t.Run("a hidden question counts like a visible one", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			hidden := create(t, ctx, target, shape{hidden: true})
			visible := question(t, ctx, target)

			expectOpenThrough(t, ctx, target, hidden.Ord, "the hidden question is first in order")

			answer(t, ctx, target, target.RegistrationID, hidden, true)
			expectOpenThrough(t, ctx, target, visible.Ord, "the hidden question is now closed")
		})
	})

	t.Run("follows display order, not the order questions were created in", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			created := question(t, ctx, target)
			moved := question(t, ctx, target)
			if err := target.Questions.Reorder(ctx, target.ContestID, []uuid.UUID{moved.ID, created.ID}); err != nil {
				t.Fatalf("Reorder() = %v", err)
			}

			// Reorder numbers the questions 1..n in the order given, so the
			// stale Ord of moved and created is not used below.
			expectOpenThrough(t, ctx, target, 1, "the question moved to the front comes first")

			answer(t, ctx, target, target.RegistrationID, moved, true)
			expectOpenThrough(t, ctx, target, 2, "the question now first is closed")
		})
	})

	t.Run("another participant's answers close nothing for this one", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := question(t, ctx, target)
			other := target.NewRegistration()
			answer(t, ctx, target, other, q1, true)

			expectOpenThrough(t, ctx, target, q1.Ord, "only the other participant answered question 1")

			if got := openThrough(t, ctx, target, other, target.ContestID); got != q2.Ord {
				t.Errorf("the other participant: OpenThroughOf() = %d, want question 2's %d", got, q2.Ord)
			}
		})
	})

	t.Run("answers for several registrations at once, each by its own answers", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := capped(t, ctx, target, 1)
			q3 := question(t, ctx, target)
			ahead, done, reached := target.NewRegistration(), target.NewRegistration(), target.NewRegistration()
			answer(t, ctx, target, ahead, q1, true)
			for _, q := range []contests.Question{q1, q2, q3} {
				answer(t, ctx, target, done, q, q.ID != q2.ID)
			}
			target.Reach(ctx, reached, q3.Ord)
			stranger := uuid.New()

			got, err := target.Gate.OpenThroughOf(ctx, target.ContestID,
				[]uuid.UUID{target.RegistrationID, ahead, done, reached, stranger})
			if err != nil {
				t.Fatalf("OpenThroughOf() = %v", err)
			}
			want := map[uuid.UUID]int{
				target.RegistrationID: q1.Ord, ahead: q2.Ord, done: math.MaxInt, reached: q3.Ord, stranger: q1.Ord,
			}
			if len(got) != len(want) {
				t.Errorf("OpenThroughOf() = %v, want %v", got, want)
			}
			for id, ord := range want {
				if got[id] != ord {
					t.Errorf("OpenThroughOf()[%s] = %d, want %d", id, got[id], ord)
				}
			}
			if none, err := target.Gate.OpenThroughOf(ctx, target.ContestID, nil); err != nil || len(none) != 0 {
				t.Errorf("OpenThroughOf(no registration) = %v, %v, want nothing", none, err)
			}
		})
	})

	t.Run("another contest's questions do not count", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			elsewhere := create(t, ctx, target, shape{contest: target.NewContest()})
			q1 := question(t, ctx, target)
			q2 := question(t, ctx, target)
			answer(t, ctx, target, target.RegistrationID, q1, true)

			// Unanswered at position 1 there, it would block question 2 here
			// if the contests were not kept apart.
			if elsewhere.Ord != 1 {
				t.Fatalf("the other contest's question has position %d, want 1", elsewhere.Ord)
			}
			expectOpenThrough(t, ctx, target, q2.Ord, "this contest's question 1 is closed")
		})
	})

	t.Run("a reached position keeps its questions open while a later one stays locked", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			question(t, ctx, target)
			q3 := question(t, ctx, target)
			q4 := question(t, ctx, target)
			target.Reach(ctx, target.RegistrationID, q3.Ord)

			expectOpenThrough(t, ctx, target, q3.Ord, "question 1 is open and question 3 was reached")
			if q4.Ord <= q3.Ord {
				t.Fatalf("question 4 has position %d, want it past question 3's %d", q4.Ord, q3.Ord)
			}
			if got := openThrough(t, ctx, target, target.NewRegistration(), target.ContestID); got != q1.Ord {
				t.Errorf("another participant: OpenThroughOf() = %d, want question 1's %d: only this one reached question 3", got, q1.Ord)
			}
		})
	})

	t.Run("a reached position below the lowest unclosed question changes nothing", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			q2 := question(t, ctx, target)
			q3 := question(t, ctx, target)
			answer(t, ctx, target, target.RegistrationID, q1, true)
			answer(t, ctx, target, target.RegistrationID, q2, true)
			target.Reach(ctx, target.RegistrationID, q1.Ord)

			expectOpenThrough(t, ctx, target, q3.Ord, "questions 1 and 2 are closed, so question 3 is the lowest unclosed one")
		})
	})

	t.Run("a reached position is open through the whole contest once everything is closed", func(t *testing.T) {
		each(t, func(ctx context.Context, target SequenceTarget) {
			q1 := question(t, ctx, target)
			answer(t, ctx, target, target.RegistrationID, q1, true)
			target.Reach(ctx, target.RegistrationID, 5)

			expectOpenThrough(t, ctx, target, math.MaxInt, "every question is closed")
		})
	})
}
