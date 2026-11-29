package conteststest

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/google/uuid"
)

// RejudgeTarget is a store over a contest with no questions, registrations or
// submissions yet, and the repositories that write what it reads. State is
// arranged only through those repositories, as in production.
type RejudgeTarget struct {
	Store         contests.RejudgeStore
	Registrations contests.RegistrationRepository
	Questions     contests.QuestionRepository
	Submissions   contests.SubmissionRepository
	ContestID     uuid.UUID
	// NewRegistration registers a new account, whose login and full name are
	// both name, for the contest.
	NewRegistration func(contestID uuid.UUID, name string) uuid.UUID
	NewContest      func() uuid.UUID
	// Now is the submission store's clock, which deadlines are checked
	// against.
	Now func() time.Time
}

// RejudgeStoreContract is what every contests.RejudgeStore must do; both the
// in-memory Rejudge and postgres.Rejudge run it. each prepares a fresh target
// for one case and calls run with it inside a unit of work. The answer
// counters and the blind mark, which only the database keeps, and the bounded
// wait for the locks are tested against PostgreSQL alone.
func RejudgeStoreContract(t *testing.T, each func(t *testing.T, run func(context.Context, RejudgeTarget))) {
	question := func(t *testing.T, ctx context.Context, target RejudgeTarget, q contests.Question) contests.Question {
		t.Helper()
		if q.ContestID == uuid.Nil {
			q.ContestID = target.ContestID
		}
		q.Kind, q.IsVisible = contests.KindText, true
		created, err := target.Questions.Create(ctx, q)
		if err != nil {
			t.Fatalf("Create() = %v", err)
		}
		return created
	}
	// answer records one answer the way Submit does.
	answer := func(t *testing.T, ctx context.Context, target RejudgeTarget, registration uuid.UUID, q contests.Question, value string, correct bool) contests.Submission {
		t.Helper()
		s, err := target.Submissions.Insert(ctx, contests.SubmissionRequest{
			RegistrationID:    registration,
			QuestionID:        q.ID,
			Value:             value,
			IsCorrect:         correct,
			Points:            q.Points,
			PenaltyPerAttempt: q.Points * q.PenaltyPct / 100,
			Deadline:          target.Now().Add(24 * time.Hour),
		})
		if err != nil {
			t.Fatalf("Insert(%q) = %v", value, err)
		}
		return s
	}
	regraded := func(s contests.Submission, correct bool, points int, afterSolve bool) contests.RegradedRow {
		return contests.RegradedRow{
			SubmissionID: s.ID, RegistrationID: s.RegistrationID, QuestionID: s.QuestionID,
			IsCorrect: correct, PointsAwarded: points, AfterSolve: afterSolve,
		}
	}
	all := func(target RejudgeTarget) contests.RejudgeScope {
		return contests.RejudgeScope{ContestID: target.ContestID, AllRegistrations: true, AllQuestions: true}
	}
	read := func(t *testing.T, ctx context.Context, target RejudgeTarget, scope contests.RejudgeScope) []contests.RegradeInput {
		t.Helper()
		var got []contests.RegradeInput
		if err := target.Store.EachSubmission(ctx, scope, func(in contests.RegradeInput) error {
			got = append(got, in)
			return nil
		}); err != nil {
			t.Fatalf("EachSubmission() = %v", err)
		}
		count, err := target.Store.CountScope(ctx, scope)
		if err != nil {
			t.Fatalf("CountScope() = %v", err)
		}
		if count != len(got) {
			t.Errorf("CountScope() = %d, but EachSubmission handed over %d", count, len(got))
		}
		return got
	}
	expectScope := func(t *testing.T, ctx context.Context, target RejudgeTarget, scope contests.RejudgeScope, why string, want ...contests.RegradeInput) {
		t.Helper()
		slices.SortFunc(want, regradeOrder)
		if got := read(t, ctx, target, scope); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", why, got, want)
		}
	}
	locked := func(t *testing.T, ctx context.Context, target RejudgeTarget, scope contests.RejudgeScope) []contests.RejudgeRegistration {
		t.Helper()
		got, err := target.Store.LockRegistrations(ctx, scope)
		if err != nil {
			t.Fatalf("LockRegistrations() = %v", err)
		}
		return got
	}
	lockedOne := func(t *testing.T, ctx context.Context, target RejudgeTarget, registration uuid.UUID) contests.RejudgeRegistration {
		t.Helper()
		got := locked(t, ctx, target, contests.RejudgeScope{ContestID: target.ContestID, Registrations: []uuid.UUID{registration}, AllQuestions: true})
		if len(got) != 1 || got[0].ID != registration {
			t.Fatalf("LockRegistrations(%s) = %+v, want that registration alone", registration, got)
		}
		return got[0]
	}
	write := func(t *testing.T, ctx context.Context, target RejudgeTarget, reached map[uuid.UUID]int, changes ...contests.RegradedRow) {
		t.Helper()
		if err := target.Store.WriteRegrade(ctx, target.ContestID, changes, reached); err != nil {
			t.Fatalf("WriteRegrade() = %v", err)
		}
	}

	t.Run("hands over a scope by registration, question and attempt", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q1 := question(t, ctx, target, contests.Question{Points: 10})
			q2 := question(t, ctx, target, contests.Question{Points: 5})
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")

			// Written out of order on purpose: the order is the store's.
			want := []contests.RegradeInput{
				regradeInput(answer(t, ctx, target, bob, q2, "b-q2-1", false)),
				regradeInput(answer(t, ctx, target, ann, q1, "a-q1-1", false)),
				regradeInput(answer(t, ctx, target, bob, q1, "b-q1-1", true)),
				regradeInput(answer(t, ctx, target, ann, q2, "a-q2-1", false)),
				regradeInput(answer(t, ctx, target, ann, q1, "a-q1-2", true)),
				regradeInput(answer(t, ctx, target, bob, q2, "b-q2-2", false)),
			}

			expectScope(t, ctx, target, all(target), "the whole contest", want...)
		})
	})

	t.Run("narrows a scope to the registrations and questions it names", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q1 := question(t, ctx, target, contests.Question{Points: 10})
			q2 := question(t, ctx, target, contests.Question{Points: 5})
			q3 := question(t, ctx, target, contests.Question{Points: 5})
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")
			annQ1 := regradeInput(answer(t, ctx, target, ann, q1, "a-q1", false))
			annQ2 := regradeInput(answer(t, ctx, target, ann, q2, "a-q2", false))
			annQ3 := regradeInput(answer(t, ctx, target, ann, q3, "a-q3", false))
			bobQ1 := regradeInput(answer(t, ctx, target, bob, q1, "b-q1", false))

			elsewhere := target.NewContest()
			foreign := question(t, ctx, target, contests.Question{ContestID: elsewhere, Points: 3})
			guest := target.NewRegistration(elsewhere, "guest")
			answer(t, ctx, target, guest, foreign, "elsewhere", true)
			// No writer pairs a registration with another contest's question,
			// and nothing in the schema forbids the row.
			answer(t, ctx, target, guest, q2, "astray", true)

			expectScope(t, ctx, target, all(target),
				"another contest's answers are not this contest's", annQ1, annQ2, annQ3, bobQ1)
			expectScope(t, ctx, target,
				contests.RejudgeScope{ContestID: target.ContestID, Registrations: []uuid.UUID{ann}, Questions: []uuid.UUID{q1.ID, q3.ID}},
				"one registration, two of its three questions", annQ1, annQ3)
			expectScope(t, ctx, target,
				contests.RejudgeScope{ContestID: target.ContestID, AllRegistrations: true, Questions: []uuid.UUID{q1.ID}},
				"one question, everyone", annQ1, bobQ1)
			expectScope(t, ctx, target,
				contests.RejudgeScope{ContestID: target.ContestID, AllRegistrations: true, Questions: []uuid.UUID{foreign.ID}},
				"a question of another contest is never in scope")
			expectScope(t, ctx, target,
				contests.RejudgeScope{ContestID: target.ContestID, AllRegistrations: true, Registrations: []uuid.UUID{bob}, AllQuestions: true, Questions: []uuid.UUID{q3.ID}},
				"an axis asked for whole ignores its list", annQ1, annQ2, annQ3, bobQ1)
			expectScope(t, ctx, target,
				contests.RejudgeScope{ContestID: target.ContestID, Registrations: []uuid.UUID{guest}, AllQuestions: true},
				"another contest's registration is never in scope, whatever it answered")
		})
	})

	t.Run("a list left empty names none, on either axis", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q := question(t, ctx, target, contests.Question{Points: 10})
			ann := target.NewRegistration(target.ContestID, "ann")
			answer(t, ctx, target, ann, q, "a-q", false)

			for name, scope := range map[string]contests.RejudgeScope{
				"no registration list":       {ContestID: target.ContestID, AllQuestions: true},
				"an empty registration list": {ContestID: target.ContestID, Registrations: []uuid.UUID{}, AllQuestions: true},
				"no question list":           {ContestID: target.ContestID, AllRegistrations: true},
				"an empty question list":     {ContestID: target.ContestID, AllRegistrations: true, Questions: []uuid.UUID{}},
			} {
				expectScope(t, ctx, target, scope, name+" names no submission")
			}
			for name, scope := range map[string]contests.RejudgeScope{
				"no registration list":       {ContestID: target.ContestID, AllQuestions: true},
				"an empty registration list": {ContestID: target.ContestID, Registrations: []uuid.UUID{}, AllQuestions: true},
			} {
				if got := locked(t, ctx, target, scope); len(got) != 0 {
					t.Errorf("LockRegistrations(%s) = %+v, want none locked", name, got)
				}
			}
		})
	})

	t.Run("stops at the first error of the function it feeds", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q := question(t, ctx, target, contests.Question{Points: 10})
			ann := target.NewRegistration(target.ContestID, "ann")
			answer(t, ctx, target, ann, q, "one", false)
			answer(t, ctx, target, ann, q, "two", false)

			stop := errors.New("enough")
			calls := 0
			err := target.Store.EachSubmission(ctx, all(target), func(contests.RegradeInput) error {
				calls++
				return stop
			})
			if !errors.Is(err, stop) || calls != 1 {
				t.Fatalf("EachSubmission() = %v after %d calls, want the function's error after one", err, calls)
			}
		})
	})

	t.Run("stores what a regrade decided and nothing else", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q := question(t, ctx, target, contests.Question{Points: 10})
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")
			first := answer(t, ctx, target, ann, q, "first", false)
			second := answer(t, ctx, target, ann, q, "second", true)
			untouched := answer(t, ctx, target, bob, q, "bob's", true)
			locked(t, ctx, target, all(target))

			write(t, ctx, target, nil,
				regraded(first, true, 10, false),
				regraded(second, false, 0, true))

			solved, after := regradeInput(first), regradeInput(second)
			solved.IsCorrect, solved.PointsAwarded = true, 10
			after.IsCorrect, after.PointsAwarded, after.AfterSolve = false, 0, true
			expectScope(t, ctx, target, all(target),
				"the regraded rows carry the new grade; the value, the attempt and the other rows stay",
				solved, after, regradeInput(untouched))
		})
	})

	t.Run("refuses a row named under another registration or question", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q := question(t, ctx, target, contests.Question{Points: 10})
			other := question(t, ctx, target, contests.Question{Points: 10})
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")
			answered := answer(t, ctx, target, ann, q, "ann's", false)
			locked(t, ctx, target, all(target))

			misfiled := regraded(answered, true, 10, false)
			misfiled.RegistrationID = bob
			if err := target.Store.WriteRegrade(ctx, target.ContestID, []contests.RegradedRow{misfiled}, nil); err == nil {
				t.Error("WriteRegrade(a row under another registration) = nil, want a refusal")
			}
			misfiled = regraded(answered, true, 10, false)
			misfiled.QuestionID = other.ID
			if err := target.Store.WriteRegrade(ctx, target.ContestID, []contests.RegradedRow{misfiled}, nil); err == nil {
				t.Error("WriteRegrade(a row under another question) = nil, want a refusal")
			}
		})
	})

	t.Run("refuses a submission named twice", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			q := question(t, ctx, target, contests.Question{Points: 10})
			ann := target.NewRegistration(target.ContestID, "ann")
			answered := answer(t, ctx, target, ann, q, "ann's", false)
			locked(t, ctx, target, all(target))

			twice := []contests.RegradedRow{regraded(answered, true, 10, false), regraded(answered, false, 0, false)}
			if _, err := target.Store.TotalsWith(ctx, target.ContestID, twice); err == nil {
				t.Error("TotalsWith(a submission named twice) = nil, want a refusal")
			}
			if err := target.Store.WriteRegrade(ctx, target.ContestID, twice, nil); err == nil {
				t.Error("WriteRegrade(a submission named twice) = nil, want a refusal")
			}
			expectScope(t, ctx, target, all(target), "a refused regrade writes nothing", regradeInput(answered))
		})
	})

	t.Run("refuses a row or a reached position outside the contest", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			elsewhere := target.NewContest()
			foreign := question(t, ctx, target, contests.Question{ContestID: elsewhere, Points: 3})
			guest := target.NewRegistration(elsewhere, "guest")
			theirs := answer(t, ctx, target, guest, foreign, "elsewhere", false)
			there := contests.RejudgeScope{ContestID: elsewhere, AllRegistrations: true, AllQuestions: true}
			locked(t, ctx, target, there)

			row := regraded(theirs, true, 3, false)
			totals, err := target.Store.TotalsWith(ctx, target.ContestID, []contests.RegradedRow{row})
			if err != nil || len(totals) != 0 {
				t.Errorf("TotalsWith(another contest's row) = %v, %v, want no total read", totals, err)
			}
			if err := target.Store.WriteRegrade(ctx, target.ContestID, []contests.RegradedRow{row}, nil); err == nil {
				t.Error("WriteRegrade(another contest's row) = nil, want a refusal")
			}
			if err := target.Store.WriteRegrade(ctx, target.ContestID, nil, map[uuid.UUID]int{guest: 4}); err == nil {
				t.Error("WriteRegrade(a reached position for another contest's registration) = nil, want a refusal")
			}
			expectScope(t, ctx, target, there, "the other contest's answer keeps its grade", regradeInput(theirs))
			if got := locked(t, ctx, target, there); len(got) != 1 || got[0].SequenceReachedOrd != nil {
				t.Errorf("the other contest's registration after the refusals = %+v, want no reached position", got)
			}
		})
	})

	t.Run("foretells the total a recount writes once the regrade is stored", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			regular := question(t, ctx, target, contests.Question{Points: 10, PenaltyPct: 30})
			bonus := question(t, ctx, target, contests.Question{Points: 5, IsBonus: true})
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")
			answer(t, ctx, target, ann, regular, "wrong", false)
			answer(t, ctx, target, ann, regular, "right", true)
			missed := answer(t, ctx, target, ann, bonus, "missed", false)
			lost := answer(t, ctx, target, bob, regular, "right", true)
			locked(t, ctx, target, all(target))
			if err := target.Registrations.RefreshScores(ctx, []uuid.UUID{ann, bob}); err != nil {
				t.Fatalf("RefreshScores() = %v", err)
			}
			if got := lockedOne(t, ctx, target, ann).TotalScore; got != 7 {
				t.Fatalf("total before the regrade = %d, want 7 (10 less one 30%% penalty)", got)
			}

			// A bonus answer awards nothing itself: solved, it gives back the
			// 3 penalty points, never more than its own 5.
			changes := []contests.RegradedRow{regraded(missed, true, 0, false), regraded(lost, false, 0, false)}
			foretold, err := target.Store.TotalsWith(ctx, target.ContestID, changes)
			if err != nil {
				t.Fatalf("TotalsWith() = %v", err)
			}
			if len(foretold) != 2 || foretold[ann] != 10 || foretold[bob] != 0 {
				t.Errorf("TotalsWith() = %v, want 10 for %s and 0 for %s", foretold, ann, bob)
			}
			if got := lockedOne(t, ctx, target, ann).TotalScore; got != 7 {
				t.Errorf("total after TotalsWith alone = %d, want it still 7: it writes nothing", got)
			}

			write(t, ctx, target, nil, changes...)
			if got := lockedOne(t, ctx, target, ann).TotalScore; got != 7 {
				t.Errorf("total after WriteRegrade alone = %d, want it still 7: the recount is RefreshScores'", got)
			}
			if err := target.Registrations.RefreshScores(ctx, []uuid.UUID{ann, bob}); err != nil {
				t.Fatalf("RefreshScores() = %v", err)
			}
			for id, want := range foretold {
				if got := lockedOne(t, ctx, target, id).TotalScore; got != want {
					t.Errorf("RefreshScores wrote %d for %s, TotalsWith foretold %d", got, id, want)
				}
			}
		})
	})

	t.Run("a reached position only ever rises", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			ann := target.NewRegistration(target.ContestID, "ann")
			bob := target.NewRegistration(target.ContestID, "bob")
			reached := func(id uuid.UUID) int {
				t.Helper()
				ord := lockedOne(t, ctx, target, id).SequenceReachedOrd
				if ord == nil {
					return 0
				}
				return *ord
			}
			if got := lockedOne(t, ctx, target, ann).SequenceReachedOrd; got != nil {
				t.Fatalf("reached position before any rejudge = %d, want none", *got)
			}

			write(t, ctx, target, map[uuid.UUID]int{ann: 5})
			write(t, ctx, target, map[uuid.UUID]int{ann: 3})
			if got := reached(ann); got != 5 {
				t.Errorf("reached position after 5 then 3 = %d, want 5", got)
			}
			write(t, ctx, target, map[uuid.UUID]int{ann: 6})
			if got := reached(ann); got != 6 {
				t.Errorf("reached position after 6 = %d, want 6", got)
			}
			if got := lockedOne(t, ctx, target, bob).SequenceReachedOrd; got != nil {
				t.Errorf("reached position of a registration no rejudge named = %d, want none", *got)
			}
		})
	})

	t.Run("locks the contest's registrations in identifier order", func(t *testing.T) {
		each(t, func(ctx context.Context, target RejudgeTarget) {
			want := map[uuid.UUID]string{}
			for _, name := range []string{"ann", "bob", "cyd", "dee"} {
				want[target.NewRegistration(target.ContestID, name)] = name
			}
			guest := target.NewRegistration(target.NewContest(), "guest")

			got := locked(t, ctx, target, all(target))
			if len(got) != len(want) {
				t.Fatalf("LockRegistrations(all) = %+v, want the contest's %d registrations and no other", got, len(want))
			}
			for i, r := range got {
				if name, ok := want[r.ID]; !ok || r.FullName != name || r.TotalScore != 0 {
					t.Errorf("registration %d = %+v, want one of the contest's with its full name and no score", i, r)
				}
				if i > 0 && bytes.Compare(got[i-1].ID[:], r.ID[:]) >= 0 {
					t.Errorf("registration %d (%s) does not follow %s in identifier order", i, r.ID, got[i-1].ID)
				}
			}

			named := locked(t, ctx, target, contests.RejudgeScope{
				ContestID: target.ContestID, Registrations: []uuid.UUID{got[2].ID, guest, got[0].ID}, AllQuestions: true,
			})
			if len(named) != 2 || named[0].ID != got[0].ID || named[1].ID != got[2].ID {
				t.Errorf("LockRegistrations(two of ours and another contest's) = %+v, want ours alone, in order", named)
			}
		})
	})

	t.Run("refuses to lock or write outside a transaction", func(t *testing.T) {
		each(t, func(_ context.Context, target RejudgeTarget) {
			outside := context.Background()
			if _, err := target.Store.LockRegistrations(outside, all(target)); err == nil {
				t.Error("LockRegistrations outside a transaction = nil, want a refusal: the locks would be dropped at once")
			}
			if err := target.Store.WriteRegrade(outside, target.ContestID, nil, nil); err == nil {
				t.Error("WriteRegrade outside a transaction = nil, want a refusal")
			}
		})
	})
}
