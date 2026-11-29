package contests_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/google/uuid"
)

// rejudgeRig is a running contest on the fixture, with what a rejudge test
// arranges: questions, participants, their answers and a corrected answer
// list.
type rejudgeRig struct {
	t     *testing.T
	f     *conteststest.Fixture
	c     contests.Contest
	actor uuid.UUID
}

func newRejudgeRig(t *testing.T, shape ...func(*contests.Contest)) rejudgeRig {
	t.Helper()
	f := conteststest.NewFixture()
	c := runningFixedContest(f)
	for _, change := range shape {
		change(&c)
	}
	return rejudgeRig{t: t, f: f, c: f.Contests.Put(c), actor: f.AddUser("organiser").ID}
}

// question stores a text question accepting exactly the given values.
func (r rejudgeRig) question(q contests.Question, accepted ...string) contests.Question {
	r.t.Helper()
	q.ContestID, q.IsVisible = r.c.ID, true
	if q.Kind == "" {
		q.Kind = contests.KindText
	}
	q = r.f.Questions.Put(q)
	r.accept(q, accepted...)
	return q
}

// accept replaces the question's reference answers, as an organiser's
// correction does.
func (r rejudgeRig) accept(q contests.Question, values ...string) {
	r.t.Helper()
	answers := make([]contests.Answer, 0, len(values))
	for _, v := range values {
		answers = append(answers, contests.Answer{MatchKind: contests.MatchExact, Value: v})
	}
	if err := r.f.Questions.ReplaceAnswers(r.t.Context(), q.ID, answers); err != nil {
		r.t.Fatalf("ReplaceAnswers() = %v", err)
	}
}

func (r rejudgeRig) participant(name string) contests.Participant {
	r.t.Helper()
	return r.f.Registrations.Put(contests.Participant{
		ContestID: r.c.ID, UserID: r.f.AddUser(name).ID, Status: contests.RegistrationActive,
	})
}

// answer submits values in order, as the participant did during the contest.
func (r rejudgeRig) answer(p contests.Participant, q contests.Question, values ...string) {
	r.t.Helper()
	for _, v := range values {
		if _, err := r.f.Service.Submit(r.t.Context(), contests.SubmitCommand{
			Participant: p, Contest: r.c, QuestionID: q.ID, Value: v,
		}); err != nil {
			r.t.Fatalf("Submit(%q) = %v", v, err)
		}
	}
}

func (r rejudgeRig) everything() contests.RejudgeScope {
	return contests.RejudgeScope{ContestID: r.c.ID, AllRegistrations: true, AllQuestions: true}
}

func (r rejudgeRig) preview(scope contests.RejudgeScope) contests.RejudgePlan {
	r.t.Helper()
	plan, err := r.f.Service.PreviewRejudge(r.t.Context(), contests.RejudgeCommand{ActorID: r.actor, Scope: scope})
	if err != nil {
		r.t.Fatalf("PreviewRejudge() = %v", err)
	}
	return plan
}

// apply applies what plan previewed.
func (r rejudgeRig) apply(scope contests.RejudgeScope, plan contests.RejudgePlan, confirmLosses bool) (contests.RejudgePlan, error) {
	r.t.Helper()
	return r.f.Service.ApplyRejudge(r.t.Context(), contests.RejudgeCommand{
		ActorID: r.actor, Scope: scope, ExpectedVersion: &plan.ContestVersion,
		PlanDigest: plan.Digest, ConfirmLosses: confirmLosses,
	})
}

// rejudge previews and applies scope, confirming whatever it loses.
func (r rejudgeRig) rejudge(scope contests.RejudgeScope) contests.RejudgePlan {
	r.t.Helper()
	applied, err := r.apply(scope, r.preview(scope), true)
	if err != nil {
		r.t.Fatalf("ApplyRejudge() = %v", err)
	}
	return applied
}

func (r rejudgeRig) total(p contests.Participant) int {
	r.t.Helper()
	stored, err := r.f.Registrations.ByUser(r.t.Context(), r.c.ID, p.UserID)
	if err != nil {
		r.t.Fatalf("ByUser() = %v", err)
	}
	return stored.TotalScore
}

// grades is each stored attempt of a pair as "correct/points/after-solve".
func (r rejudgeRig) grades(p contests.Participant, q contests.Question) []string {
	var out []string
	for _, s := range r.f.Submissions.All(p.ID, q.ID) {
		out = append(out, fmt.Sprintf("%t/%d/%t", s.IsCorrect, s.PointsAwarded, s.AfterSolve))
	}
	return out
}

func (r rejudgeRig) wantGrades(p contests.Participant, q contests.Question, want ...string) {
	r.t.Helper()
	if got := r.grades(p, q); !slices.Equal(got, want) {
		r.t.Errorf("stored attempts (correct/points/after-solve) = %v, want %v", got, want)
	}
}

func (r rejudgeRig) rejudgeEntries() []audit.Entry {
	var entries []audit.Entry
	for _, e := range r.f.Audit.Entries {
		if e.Action == audit.ActionContestRejudge {
			entries = append(entries, e)
		}
	}
	return entries
}

func attempts(n int) *int { return &n }

// An attempt the corrected answers accept becomes the solving one, with the
// penalty of the attempts before it, exactly as if it had been graded so when
// it was made.
func TestRejudgeUpgradesTheFirstAttemptTheCorrectedAnswersAccept(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10, PenaltyPct: 20, MaxAttempts: attempts(5)}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "x", "y", "b")
	r.accept(q, "a", "b")

	plan := r.preview(r.everything())

	want := contests.RejudgeChange{
		RegistrationID: ann.ID, ParticipantName: "ann", QuestionID: q.ID,
		CorrectBefore: false, CorrectAfter: true, PointsBefore: 0, PointsAfter: 6, TotalBefore: 0, TotalAfter: 6,
	}
	if len(plan.Changes) != 1 || plan.Changes[0] != want {
		t.Fatalf("Changes = %+v, want %+v alone", plan.Changes, want)
	}
	if plan.PairsExamined != 1 || plan.Gainers != 1 || plan.Losers != 0 || plan.Reopened != 0 || plan.NetPoints != 6 {
		t.Errorf("plan = %+v, want 1 pair examined, 1 gainer, nobody losing or reopened, 6 points net", plan)
	}
	if plan.ContestVersion != r.c.Version || plan.Digest == "" {
		t.Errorf("plan carries version %d and digest %q, want version %d and a digest", plan.ContestVersion, plan.Digest, r.c.Version)
	}
	r.wantGrades(ann, q, "false/0/false", "false/0/false", "false/0/false")
	if r.total(ann) != 0 || len(r.rejudgeEntries()) != 0 {
		t.Errorf("a preview wrote: total %d, %d audit entries", r.total(ann), len(r.rejudgeEntries()))
	}

	applied, err := r.apply(r.everything(), plan, false)
	if err != nil {
		t.Fatalf("ApplyRejudge() = %v", err)
	}
	if !slices.Equal(applied.Changes, plan.Changes) || applied.Digest != plan.Digest {
		t.Errorf("applied %+v, want what the preview showed, %+v", applied, plan)
	}
	r.wantGrades(ann, q, "false/0/false", "false/0/false", "true/6/false")
	if got := r.total(ann); got != 6 {
		t.Errorf("total after the rejudge = %d, want 6", got)
	}
}

// A solved question the corrected answers no longer accept is taken away;
// with attempts left it is open again. Nobody loses anything without the
// organiser's confirmation.
func TestRejudgeTakesASolveAwayOnlyOnceTheLossIsConfirmed(t *testing.T) {
	r := newRejudgeRig(t)
	reopens := r.question(contests.Question{Ord: 1, Points: 10, MaxAttempts: attempts(3)}, "a")
	spent := r.question(contests.Question{Ord: 2, Points: 4, MaxAttempts: attempts(1)}, "a")
	ann := r.participant("ann")
	r.answer(ann, reopens, "a")
	r.answer(ann, spent, "a")
	r.accept(reopens, "b")
	r.accept(spent, "b")

	plan := r.preview(r.everything())
	if plan.Losers != 2 || plan.Reopened != 1 || plan.Gainers != 0 || plan.NetPoints != -14 {
		t.Fatalf("plan = %+v, want 2 losers, 1 of them reopened, 14 points lost", plan)
	}
	// The larger loss is listed first.
	if plan.Changes[0].QuestionID != reopens.ID || plan.Changes[0].TotalBefore != 14 || plan.Changes[0].TotalAfter != 0 {
		t.Errorf("first change = %+v, want the 10-point loss, the total falling from 14 to 0", plan.Changes[0])
	}

	if _, err := r.apply(r.everything(), plan, false); !errors.Is(err, contests.ErrRejudgeLossesUnconfirmed) {
		t.Fatalf("ApplyRejudge() without the confirmation = %v, want ErrRejudgeLossesUnconfirmed", err)
	}
	r.wantGrades(ann, reopens, "true/10/false")
	if r.total(ann) != 14 || len(r.rejudgeEntries()) != 0 {
		t.Errorf("the refused apply wrote: total %d, %d audit entries", r.total(ann), len(r.rejudgeEntries()))
	}

	if _, err := r.apply(r.everything(), plan, true); err != nil {
		t.Fatalf("ApplyRejudge() with the confirmation = %v", err)
	}
	r.wantGrades(ann, reopens, "false/0/false")
	r.wantGrades(ann, spent, "false/0/false")
	if got := r.total(ann); got != 0 {
		t.Errorf("total after the rejudge = %d, want 0", got)
	}
	// Open again: the participant answers it with what is now right.
	r.answer(ann, reopens, "b")
	r.wantGrades(ann, reopens, "false/0/false", "true/10/false")
}

// At most one attempt of a pair is correct, the first match; the ones after
// it are kept and marked as after the solve.
func TestRejudgeMarksTheAttemptsAfterTheSolveAsNotCounted(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10, PenaltyPct: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "x", "b", "c", "a")
	r.accept(q, "a", "b", "c")

	plan := r.rejudge(r.everything())

	r.wantGrades(ann, q, "false/0/false", "true/9/false", "false/0/true", "false/0/true")
	// Solved before and after, at an earlier attempt: 7 points become 9.
	if plan.Gainers != 1 || plan.Losers != 0 || plan.NetPoints != 2 {
		t.Errorf("plan = %+v, want one gainer of 2 points", plan)
	}
}

func TestRejudgeUnderICPCMovesTheSolveAndAwardsNoPoints(t *testing.T) {
	r := newRejudgeRig(t, func(c *contests.Contest) { c.Scoring = contests.ScoringICPC })
	q := r.question(contests.Question{Points: 10, PenaltyPct: 50}, "a")
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, q, "b")
	r.answer(bob, q, "a")
	r.accept(q, "b")

	plan := r.rejudge(r.everything())

	r.wantGrades(ann, q, "true/0/false")
	r.wantGrades(bob, q, "false/0/false")
	if plan.Gainers != 1 || plan.Losers != 1 || plan.NetPoints != 0 {
		t.Errorf("plan = %+v, want the solve gained by one and lost by the other, no points moved", plan)
	}
	if plan.Changes[0].RegistrationID != bob.ID {
		t.Errorf("first change is %s's, want the loser's first", plan.Changes[0].ParticipantName)
	}
}

// The pair counts say how many results move; the participant counts say how
// many people, one who gains on a question and loses on another counted in
// both.
func TestRejudgeCountsTheParticipantsWhoGainAndWhoLose(t *testing.T) {
	r := newRejudgeRig(t)
	q1 := r.question(contests.Question{Ord: 1, Points: 10}, "a")
	q2 := r.question(contests.Question{Ord: 2, Points: 10}, "a")
	ann, bob, cat := r.participant("ann"), r.participant("bob"), r.participant("cat")
	r.answer(ann, q1, "a")
	r.answer(ann, q2, "a")
	r.answer(bob, q1, "a")
	r.answer(bob, q2, "b")
	r.answer(cat, q1, "b")
	r.answer(cat, q2, "b")
	r.accept(q1, "b")
	r.accept(q2, "b")

	plan := r.preview(r.everything())

	if plan.Losers != 3 || plan.Gainers != 3 {
		t.Fatalf("plan = %+v, want 3 pairs losing and 3 gaining", plan)
	}
	if plan.LosingParticipants != 2 || plan.GainingParticipants != 2 {
		t.Errorf("participants losing %d, gaining %d, want ann and bob losing, bob and cat gaining",
			plan.LosingParticipants, plan.GainingParticipants)
	}
}

// Where the result is decided by when a question was solved, not by points,
// a solve that moves to a later attempt is a loss and needs confirming, and
// one that moves to an earlier attempt is a gain.
func TestRejudgeCountsASolveMovingLaterAsALossWhereTheSolveTimeIsTheScore(t *testing.T) {
	for _, scoring := range []string{contests.ScoringICPC, contests.ScoringWinner} {
		t.Run(scoring, func(t *testing.T) {
			r := newRejudgeRig(t, func(c *contests.Contest) { c.Scoring = scoring })
			q := r.question(contests.Question{Kind: contests.KindFinal, Points: 10}, "late")
			ann := r.participant("ann")
			r.answer(ann, q, "early", "late")

			r.accept(q, "early", "late")
			earlier := r.rejudge(r.everything())
			if earlier.Gainers != 1 || earlier.Losers != 0 || earlier.NetPoints != 0 {
				t.Fatalf("plan moving the solve to the first attempt = %+v, want one gainer and nobody losing", earlier)
			}
			if got := r.grades(ann, q); len(got) != 2 || got[0][:4] != "true" || got[1] != "false/0/true" {
				t.Fatalf("stored attempts = %v, want the first one the solve and the second after it", got)
			}

			r.accept(q, "late")
			later := r.preview(r.everything())
			if later.Losers != 1 || later.Gainers != 0 || later.Reopened != 0 {
				t.Fatalf("plan moving the solve back to the second attempt = %+v, want one loser, still solved", later)
			}
			if _, err := r.apply(r.everything(), later, false); !errors.Is(err, contests.ErrRejudgeLossesUnconfirmed) {
				t.Fatalf("ApplyRejudge() without the confirmation = %v, want ErrRejudgeLossesUnconfirmed", err)
			}
			if _, err := r.apply(r.everything(), later, true); err != nil {
				t.Fatalf("ApplyRejudge() with the confirmation = %v", err)
			}
			if got := r.grades(ann, q); got[0][:5] != "false" || got[1][:4] != "true" {
				t.Errorf("stored attempts = %v, want the second one the solve again", got)
			}
		})
	}
}

// A choice question's stored value is the option chosen, graded against the
// options that are correct now.
func TestRejudgeGradesAStoredChoiceAgainstTheCurrentCorrectOptions(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{
		Kind: contests.KindChoice, Points: 5, MaxAttempts: attempts(2), ChoiceIDs: []string{"one", "two", "three"},
	}, "one")
	ann := r.participant("ann")
	r.answer(ann, q, "two")
	r.accept(q, "two")

	r.rejudge(r.everything())

	r.wantGrades(ann, q, "true/5/false")
}

// A pattern decides a stored answer as it decides one being submitted:
// against the whole answer, its ends trimmed.
func TestRejudgeGradesAStoredAnswerByAPatternAsSubmitDoes(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, q, " the Butler\n")
	r.answer(bob, q, "not the butler")
	if err := r.f.Questions.ReplaceAnswers(t.Context(), q.ID, []contests.Answer{
		{MatchKind: contests.MatchRegex, Value: "(?i)(the )?butler"},
		{MatchKind: contests.MatchExactCI, Value: "A"},
	}); err != nil {
		t.Fatalf("ReplaceAnswers() = %v", err)
	}

	r.rejudge(r.everything())

	r.wantGrades(ann, q, "true/10/false")
	r.wantGrades(bob, q, "false/0/false")
}

// A solved bonus awards nothing itself: what it gives back shows in the
// registration's total, which is what the plan reports.
func TestRejudgeCountsTheBonusCreditInTheTotals(t *testing.T) {
	r := newRejudgeRig(t)
	regular := r.question(contests.Question{Ord: 1, Points: 10, PenaltyPct: 30}, "a")
	bonus := r.question(contests.Question{Ord: 2, Points: 5, IsBonus: true}, "a")
	ann := r.participant("ann")
	r.answer(ann, regular, "x", "a")
	r.answer(ann, bonus, "b")
	r.accept(bonus, "b")

	plan := r.rejudge(r.everything())

	want := contests.RejudgeChange{
		RegistrationID: ann.ID, ParticipantName: "ann", QuestionID: bonus.ID,
		CorrectAfter: true, TotalBefore: 7, TotalAfter: 10,
	}
	if len(plan.Changes) != 1 || plan.Changes[0] != want || plan.Gainers != 1 || plan.NetPoints != 3 {
		t.Errorf("plan = %+v, want the bonus solved for no points of its own and the total up from 7 to 10", plan)
	}
	if got := r.total(ann); got != 10 {
		t.Errorf("total = %d, want 10", got)
	}
}

// Answers graded when they were made by the list still in force are what a
// rejudge decides too, so it finds nothing to change.
func TestRejudgeChangesNothingWhenTheAnswersDidNotChange(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Ord: 1, Points: 10, PenaltyPct: 40, MaxAttempts: attempts(5)}, "a")
	bonus := r.question(contests.Question{Ord: 2, Points: 5, IsBonus: true}, "a")
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, q, "x", "y", "z", "a")
	r.answer(ann, bonus, "a")
	r.answer(bob, q, "x")

	plan := r.rejudge(r.everything())

	if len(plan.Changes) != 0 || plan.PairsExamined != 3 || plan.Gainers+plan.Losers+plan.Reopened+plan.NetPoints != 0 {
		t.Errorf("plan = %+v, want 3 pairs examined and nothing changed", plan)
	}
	entries := r.rejudgeEntries()
	if len(entries) != 1 || entries[0].Payload["pairs_changed"] != 0 {
		t.Errorf("audit entries = %+v, want the rejudge recorded once with nothing changed", entries)
	}
}

// §6.1.1, option A: a question reopened by a rejudge does not lock the later
// ones the participant had reached, and a second rejudge that restores the
// old answers lowers nothing.
func TestRejudgeKeepsOpenWhatAParticipantReachedInASequentialContest(t *testing.T) {
	r := newRejudgeRig(t, func(c *contests.Contest) {
		c.QuestionMode, c.Progression = contests.QuestionModeMulti, contests.ProgressionSequential
	})
	first := r.question(contests.Question{Ord: 1, Points: 10, MaxAttempts: attempts(3)}, "a")
	second := r.question(contests.Question{Ord: 2, Points: 10, MaxAttempts: attempts(3)}, "a")
	third := r.question(contests.Question{Ord: 3, Points: 10, MaxAttempts: attempts(3)}, "a")
	fourth := r.question(contests.Question{Ord: 4, Points: 10, MaxAttempts: attempts(3)}, "a")
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, first, "a")
	r.answer(ann, second, "a")
	r.answer(bob, first, "a")
	through := func(p contests.Participant) int {
		t.Helper()
		open, err := r.f.Sequence.OpenThroughOf(t.Context(), r.c.ID, []uuid.UUID{p.ID})
		if err != nil {
			t.Fatalf("OpenThroughOf() = %v", err)
		}
		return open[p.ID]
	}
	if through(ann) != 3 || through(bob) != 2 {
		t.Fatalf("before the rejudge ann is open through %d and bob through %d, want 3 and 2", through(ann), through(bob))
	}

	r.accept(first, "b")
	if plan := r.rejudge(r.everything()); plan.Reopened != 2 {
		t.Fatalf("Reopened = %d, want both participants' first question", plan.Reopened)
	}

	if through(ann) != 3 || through(bob) != 2 {
		t.Errorf("after the rejudge ann is open through %d and bob through %d, want still 3 and 2", through(ann), through(bob))
	}
	// The third question is still hers to answer, with the first one open again.
	r.answer(ann, third, "a")
	if _, err := r.f.Service.Submit(t.Context(), contests.SubmitCommand{
		Participant: ann, Contest: r.c, QuestionID: fourth.ID, Value: "a",
	}); !errors.Is(err, contests.ErrQuestionNotOpen) {
		t.Errorf("Submit(the fourth question) = %v, want ErrQuestionNotOpen: she never reached it", err)
	}

	// Restoring the old answers closes her first question again; she has
	// since solved the third, so the fourth opens, and what the first
	// rejudge recorded stays as it was.
	r.accept(first, "a")
	r.rejudge(r.everything())
	if through(ann) != 4 || through(bob) != 2 {
		t.Errorf("after restoring the answers ann is open through %d and bob through %d, want 4 and 2", through(ann), through(bob))
	}
	kept, err := r.f.Rejudge.Registrations(t.Context(), r.everything())
	if err != nil {
		t.Fatalf("Registrations() = %v", err)
	}
	for _, reg := range kept {
		want := map[uuid.UUID]int{ann.ID: 3, bob.ID: 2}[reg.ID]
		if reg.SequenceReachedOrd == nil || *reg.SequenceReachedOrd != want {
			t.Errorf("%s's reached position after the second rejudge = %v, want %d kept", reg.FullName, reg.SequenceReachedOrd, want)
		}
	}
}

// Every question closed reads as "open through all of them"; the position a
// rejudge records is the contest's last question, never beyond it.
func TestRejudgeRecordsNoPositionPastTheLastQuestion(t *testing.T) {
	r := newRejudgeRig(t, func(c *contests.Contest) {
		c.QuestionMode, c.Progression = contests.QuestionModeMulti, contests.ProgressionSequential
	})
	first := r.question(contests.Question{Ord: 1, Points: 10, MaxAttempts: attempts(2)}, "a")
	last := r.question(contests.Question{Ord: 2, Points: 10, MaxAttempts: attempts(2)}, "a")
	ann := r.participant("ann")
	r.answer(ann, first, "a")
	r.answer(ann, last, "a")

	r.accept(first, "b")
	r.rejudge(r.everything())

	locked, err := r.f.Rejudge.Registrations(t.Context(), r.everything())
	if err != nil || len(locked) != 1 || locked[0].SequenceReachedOrd == nil || *locked[0].SequenceReachedOrd != 2 {
		t.Fatalf("registrations after the rejudge = %+v, %v, want ann's reached position at 2, the last question", locked, err)
	}
}

func TestRejudgeChangesOnlyThePairsItsScopeNames(t *testing.T) {
	r := newRejudgeRig(t)
	q1 := r.question(contests.Question{Ord: 1, Points: 10}, "a")
	q2 := r.question(contests.Question{Ord: 2, Points: 10}, "a")
	ann, bob := r.participant("ann"), r.participant("bob")
	for _, p := range []contests.Participant{ann, bob} {
		r.answer(p, q1, "b")
		r.answer(p, q2, "b")
	}
	r.accept(q1, "b")
	r.accept(q2, "b")

	one := contests.RejudgeScope{ContestID: r.c.ID, Registrations: []uuid.UUID{ann.ID, ann.ID}, Questions: []uuid.UUID{q2.ID}}
	plan := r.rejudge(one)

	if plan.PairsExamined != 1 || len(plan.Changes) != 1 || plan.Changes[0].RegistrationID != ann.ID || plan.Changes[0].QuestionID != q2.ID {
		t.Errorf("plan = %+v, want ann's second question alone", plan)
	}
	r.wantGrades(ann, q2, "true/10/false")
	r.wantGrades(ann, q1, "false/0/false")
	r.wantGrades(bob, q1, "false/0/false")
	r.wantGrades(bob, q2, "false/0/false")

	// Naming a participant who answered nothing is not a mistake: there is
	// nothing of theirs to regrade.
	idle := r.participant("idle")
	if plan := r.rejudge(contests.RejudgeScope{ContestID: r.c.ID, Registrations: []uuid.UUID{idle.ID}, AllQuestions: true}); plan.PairsExamined != 0 {
		t.Errorf("rejudge of a participant with no answers = %+v, want nothing examined", plan)
	}

	// A list left empty names nothing; it never widens to the whole axis.
	for _, nothing := range []contests.RejudgeScope{
		{ContestID: r.c.ID, AllQuestions: true},
		{ContestID: r.c.ID, AllRegistrations: true},
		{ContestID: r.c.ID, Registrations: []uuid.UUID{}, Questions: []uuid.UUID{}},
	} {
		if plan := r.rejudge(nothing); plan.PairsExamined != 0 || len(plan.Changes) != 0 {
			t.Errorf("rejudge(%+v) = %+v, want nothing examined", nothing, plan)
		}
	}
	r.wantGrades(bob, q1, "false/0/false")
}

func TestRejudgeRefusesAScopeItMayNotTake(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")

	elsewhere := r.f.Contests.Put(contests.Contest{Status: contests.StatusRunning})
	theirQuestion := r.f.Questions.Put(contests.Question{ContestID: elsewhere.ID, Kind: contests.KindText})
	theirParticipant := r.f.Registrations.Put(contests.Participant{ContestID: elsewhere.ID, UserID: r.f.AddUser("guest").ID})

	ids := func(n int) []uuid.UUID {
		out := make([]uuid.UUID, n)
		for i := range out {
			out[i] = uuid.New()
		}
		return out
	}
	for name, tc := range map[string]struct {
		scope contests.RejudgeScope
		want  error
	}{
		"more registrations than one rejudge names": {
			contests.RejudgeScope{ContestID: r.c.ID, Registrations: ids(contests.MaxRejudgeRegistrations + 1), AllQuestions: true},
			contests.ErrRejudgeScopeTooLarge,
		},
		"more questions than one rejudge names": {
			contests.RejudgeScope{ContestID: r.c.ID, AllRegistrations: true, Questions: ids(contests.MaxRejudgeQuestions + 1)},
			contests.ErrRejudgeScopeTooLarge,
		},
		"a registration of another contest": {
			contests.RejudgeScope{ContestID: r.c.ID, Registrations: []uuid.UUID{ann.ID, theirParticipant.ID}, AllQuestions: true},
			contests.ErrParticipantNotFound,
		},
		"a registration that does not exist": {
			contests.RejudgeScope{ContestID: r.c.ID, Registrations: []uuid.UUID{ann.ID, uuid.New()}, AllQuestions: true},
			contests.ErrParticipantNotFound,
		},
		"a question of another contest": {
			contests.RejudgeScope{ContestID: r.c.ID, AllRegistrations: true, Questions: []uuid.UUID{q.ID, theirQuestion.ID}},
			contests.ErrQuestionNotFound,
		},
		"a contest that is not there": {
			contests.RejudgeScope{ContestID: uuid.New(), AllRegistrations: true, AllQuestions: true},
			contests.ErrNotFound,
		},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := contests.RejudgeCommand{ActorID: r.actor, Scope: tc.scope, ConfirmLosses: true}
			if _, err := r.f.Service.PreviewRejudge(t.Context(), cmd); !errors.Is(err, tc.want) {
				t.Errorf("PreviewRejudge() = %v, want %v", err, tc.want)
			}
			if _, err := r.f.Service.ApplyRejudge(t.Context(), cmd); !errors.Is(err, tc.want) {
				t.Errorf("ApplyRejudge() = %v, want %v", err, tc.want)
			}
		})
	}
	r.wantGrades(ann, q, "false/0/false")
	if len(r.rejudgeEntries()) != 0 {
		t.Errorf("a refused rejudge left %d audit entries", len(r.rejudgeEntries()))
	}
}

func TestRejudgeIsAvailableOnlyWhileRunningOrFinished(t *testing.T) {
	for status, available := range map[string]bool{
		contests.StatusDraft: false, contests.StatusPublished: false, contests.StatusRunning: true,
		contests.StatusFinished: true, contests.StatusArchived: false,
	} {
		t.Run(status, func(t *testing.T) {
			r := newRejudgeRig(t)
			q := r.question(contests.Question{Points: 10}, "a")
			ann := r.participant("ann")
			r.answer(ann, q, "b")
			r.accept(q, "b")
			r.c.Status = status
			r.f.Contests.Put(r.c)

			cmd := contests.RejudgeCommand{ActorID: r.actor, Scope: r.everything()}
			plan, err := r.f.Service.PreviewRejudge(t.Context(), cmd)
			if available != (err == nil) || (!available && !errors.Is(err, contests.ErrRejudgeNotAvailable)) {
				t.Fatalf("PreviewRejudge() = %v, want available %v, refused otherwise with ErrRejudgeNotAvailable", err, available)
			}
			cmd.PlanDigest = plan.Digest
			_, err = r.f.Service.ApplyRejudge(t.Context(), cmd)
			if available != (err == nil) || (!available && !errors.Is(err, contests.ErrRejudgeNotAvailable)) {
				t.Fatalf("ApplyRejudge() = %v, want available %v, refused otherwise with ErrRejudgeNotAvailable", err, available)
			}
			if want := map[bool]string{true: "true/10/false", false: "false/0/false"}[available]; r.grades(ann, q)[0] != want {
				t.Errorf("stored attempt = %s, want %s", r.grades(ann, q)[0], want)
			}
		})
	}
}

// many gives each of registrations participants one answer to each of
// questions questions, every one of them wrong until the questions accept
// "late".
func (r rejudgeRig) many(registrations, questions int) ([]contests.Participant, []contests.Question) {
	r.t.Helper()
	qs := make([]contests.Question, questions)
	for i := range qs {
		qs[i] = r.question(contests.Question{Ord: i + 1, Points: 1}, "a")
	}
	ps := make([]contests.Participant, registrations)
	for i := range ps {
		ps[i] = r.participant(fmt.Sprintf("p%04d", i))
		for _, q := range qs {
			r.answer(ps[i], q, "late")
		}
	}
	return ps, qs
}

// One apply holds every registration in scope locked while it rewrites, so
// what it rewrites is bounded, and the preview says so first.
func TestRejudgeRefusesToChangeMoreSubmissionsThanOneApplyMay(t *testing.T) {
	r := newRejudgeRig(t)
	_, qs := r.many(contests.MaxRejudgeChanges/100, 100)
	for _, q := range qs {
		r.accept(q, "late")
	}

	plan := r.preview(r.everything())
	if len(plan.Changes) != contests.MaxRejudgeChanges {
		t.Fatalf("a rejudge at the bound changes %d pairs, want %d", len(plan.Changes), contests.MaxRejudgeChanges)
	}

	// One more answer graded by the old list is one more row to change.
	r.accept(qs[0], "a")
	r.answer(r.participant("one-more"), qs[0], "late")
	r.accept(qs[0], "late")
	cmd := contests.RejudgeCommand{ActorID: r.actor, Scope: r.everything(), ConfirmLosses: true}
	if _, err := r.f.Service.PreviewRejudge(t.Context(), cmd); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("PreviewRejudge() past the bound = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if _, err := r.f.Service.ApplyRejudge(t.Context(), cmd); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("ApplyRejudge() past the bound = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if len(r.rejudgeEntries()) != 0 || slices.Contains(r.f.Rejudge.Calls, "WriteRegrade") {
		t.Error("a rejudge past the bound wrote something")
	}
}

func TestRejudgeRefusesToReadMoreSubmissionsThanItsBound(t *testing.T) {
	r := newRejudgeRig(t)
	side := 317
	if side*side <= contests.MaxRejudgeSubmissions {
		t.Fatalf("the test's %d submissions do not pass the bound of %d", side*side, contests.MaxRejudgeSubmissions)
	}
	r.many(side, side)

	cmd := contests.RejudgeCommand{ActorID: r.actor, Scope: r.everything()}
	if _, err := r.f.Service.PreviewRejudge(t.Context(), cmd); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("PreviewRejudge() = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if _, err := r.f.Service.ApplyRejudge(t.Context(), cmd); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("ApplyRejudge() = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if slices.Contains(r.f.Rejudge.Calls, "EachSubmission") {
		t.Error("a scope past the bound was read, want it refused by its count")
	}
}

// Review focus 3: what the organiser confirmed is what is written, or
// nothing is. An answer that lands between the preview and the apply changes
// the plan, and the apply answers with the plan as it is now.
func TestApplyRejudgeRefusesAPlanThatAnAnswerChangedSinceThePreview(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10, PenaltyPct: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())

	// Her first attempt still reads as wrong, so this one is recorded, and
	// graded right by the corrected list.
	r.answer(ann, q, "b")

	_, err := r.apply(r.everything(), plan, true)
	var changed *contests.RejudgePlanChangedError
	if !errors.Is(err, contests.ErrRejudgePlanChanged) || !errors.As(err, &changed) {
		t.Fatalf("ApplyRejudge() = %v, want ErrRejudgePlanChanged carrying the plan as it is now", err)
	}
	fresh := changed.Plan
	if fresh.Digest == plan.Digest || fresh.Digest == "" || len(fresh.Changes) != 1 || fresh.Changes[0].PointsAfter != 10 || fresh.Changes[0].PointsBefore != 9 {
		t.Errorf("fresh plan = %+v, want a new digest and the pair moving from 9 to 10 points", fresh)
	}
	r.wantGrades(ann, q, "false/0/false", "true/9/false")
	if r.total(ann) != 9 || len(r.rejudgeEntries()) != 0 {
		t.Errorf("the refused apply wrote: total %d, %d audit entries", r.total(ann), len(r.rejudgeEntries()))
	}

	if _, err := r.apply(r.everything(), fresh, false); err != nil {
		t.Fatalf("ApplyRejudge(the fresh plan) = %v", err)
	}
	r.wantGrades(ann, q, "true/10/false", "false/0/true")
	if got := r.total(ann); got != 10 {
		t.Errorf("total = %d, want 10", got)
	}
}

func TestApplyRejudgeRefusesAContestSavedSinceThePreview(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())

	stored, err := r.f.Contests.ByID(t.Context(), r.c.ID)
	if err != nil {
		t.Fatalf("ByID() = %v", err)
	}
	if _, err := r.f.Contests.MarkContentChanged(t.Context(), stored); err != nil {
		t.Fatalf("MarkContentChanged() = %v", err)
	}

	if _, err := r.apply(r.everything(), plan, true); !errors.Is(err, contests.ErrContestChanged) {
		t.Fatalf("ApplyRejudge() at a stale version = %v, want ErrContestChanged", err)
	}
	// Without a version to hold it to, the digest still does: it covers the
	// version the plan was made at.
	_, err = r.f.Service.ApplyRejudge(t.Context(), contests.RejudgeCommand{ActorID: r.actor, Scope: r.everything(), PlanDigest: plan.Digest})
	if !errors.Is(err, contests.ErrRejudgePlanChanged) {
		t.Fatalf("ApplyRejudge() with a digest of another version = %v, want ErrRejudgePlanChanged", err)
	}
	r.wantGrades(ann, q, "false/0/false")
}

// The registrations are locked before anything is read, so no answer lands
// between the read and the write; and what is read and written is exactly
// what was locked, so a registration that appeared while the lock waited is
// left for the next rejudge.
func TestApplyRejudgeReadsAndWritesOnlyTheRegistrationsItLocked(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())

	// Enrolled, and answered while the old list was in force, during the
	// apply's wait for its locks.
	var arrived contests.Participant
	r.f.Rejudge.Calls = nil
	r.f.Rejudge.OnLock = func() {
		arrived = r.participant("arrived")
		if _, err := r.f.Submissions.Insert(t.Context(), contests.SubmissionRequest{
			RegistrationID: arrived.ID, QuestionID: q.ID, Value: "b", Deadline: conteststest.FixtureNow.Add(time.Hour),
		}); err != nil {
			t.Fatalf("Insert() = %v", err)
		}
	}

	if _, err := r.apply(r.everything(), plan, false); err != nil {
		t.Fatalf("ApplyRejudge() = %v", err)
	}

	calls := r.f.Rejudge.Calls
	opened := slices.Index(calls, "Apply")
	if opened < 0 || slices.Contains(calls[:opened], "LockRegistrations") ||
		!slices.Equal(calls[opened:], []string{"Apply", "LockRegistrations", "CountScope", "EachSubmission", "TotalsWith", "WriteRegrade"}) ||
		!slices.Equal(calls[:3], []string{"Snapshot", "CountScope", "Registrations"}) {
		t.Errorf("store calls = %v, want the scope counted before anything else is read, no lock before the transaction, and in it the lock, then the reads, then the write", calls)
	}
	read := r.f.Rejudge.Read[len(r.f.Rejudge.Read)-1]
	if read.AllRegistrations || !slices.Equal(read.Registrations, []uuid.UUID{ann.ID}) {
		t.Errorf("the apply read %+v, want exactly the registration it locked", read)
	}
	r.wantGrades(ann, q, "true/10/false")
	r.wantGrades(arrived, q, "false/0/false")
}

// A refusal by the store may follow part of its write: the apply returns it,
// so the transaction rolls back, and records nothing after it.
func TestApplyRejudgeReturnsTheStoresRefusalAndRecordsNothing(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())
	refused := errors.New("the write was refused")
	r.f.Rejudge.WriteErr = refused

	if _, err := r.apply(r.everything(), plan, false); !errors.Is(err, refused) {
		t.Fatalf("ApplyRejudge() = %v, want the store's refusal", err)
	}
	if r.total(ann) != 0 || len(r.rejudgeEntries()) != 0 {
		t.Errorf("after the refusal: total %d, %d audit entries, want neither written", r.total(ann), len(r.rejudgeEntries()))
	}
}

// ticking is a clock that moves on by step each time it is read, so a test
// can let time pass inside one operation. The tests that use it count on the
// planner reading the clock once to set its deadline and once per answer it
// grades, and nowhere else: another read in that loop makes them fail on
// their time budget, whatever their messages say.
func ticking(step time.Duration) func() time.Time {
	now := conteststest.FixtureNow
	return func() time.Time {
		now = now.Add(step)
		return now
	}
}

// wrongAnswer stores an answer graded wrong when it was made, as one that
// lands while a rejudge is under way.
func (r rejudgeRig) wrongAnswer(p contests.Participant, q contests.Question, value string) {
	r.t.Helper()
	if _, err := r.f.Submissions.Insert(r.t.Context(), contests.SubmissionRequest{
		RegistrationID: p.ID, QuestionID: q.ID, Value: value, Deadline: conteststest.FixtureNow.Add(time.Hour),
	}); err != nil {
		r.t.Fatalf("Insert() = %v", err)
	}
}

// Grading costs what the stored answers and the patterns make it cost, so it
// has a time of its own to fit in: past it the scope is too large, in the
// preview and, before any lock is taken, in the apply.
func TestRejudgeRefusesAScopeItCannotGradeInTime(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "1", "2", "3", "4", "5", "6", "7")
	r.accept(q, "7")
	plan := r.preview(r.everything())

	r.f.WithClock(ticking(time.Second))
	r.f.Rejudge.Calls = nil
	if _, err := r.f.Service.PreviewRejudge(t.Context(), contests.RejudgeCommand{Scope: r.everything()}); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("PreviewRejudge() grading for longer than it may = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if _, err := r.apply(r.everything(), plan, true); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
		t.Errorf("ApplyRejudge() grading for longer than it may = %v, want ErrRejudgeScopeTooLarge", err)
	}
	if slices.Contains(r.f.Rejudge.Calls, "Apply") || len(r.rejudgeEntries()) != 0 {
		t.Errorf("store calls = %v, %d audit entries, want the apply refused before its transaction", r.f.Rejudge.Calls, len(r.rejudgeEntries()))
	}
	if got := r.grades(ann, q); got[6] != "false/0/false" {
		t.Errorf("the seventh attempt is stored %s, want it as it was: nothing was written", got[6])
	}
}

// The apply grades before it takes its locks and, holding them, grades only
// the answers that arrived since: here a clock that lets the unlocked grading
// through leaves the locked one time for three answers, not for the eleven
// in scope.
func TestApplyRejudgeGradesUnderItsLocksOnlyTheAnswersThatArrivedSince(t *testing.T) {
	arrive := func(r rejudgeRig, bob contests.Participant, q contests.Question, n int) {
		r.f.Rejudge.OnLock = func() {
			for i := range n {
				r.wrongAnswer(bob, q, fmt.Sprintf("late %d", i))
			}
		}
	}
	rig := func(t *testing.T) (rejudgeRig, contests.Participant, contests.Question, contests.RejudgePlan) {
		r := newRejudgeRig(t)
		q := r.question(contests.Question{Points: 10}, "a")
		ann, bob := r.participant("ann"), r.participant("bob")
		r.answer(ann, q, "1", "2", "3", "4", "5", "6", "7", "8", "b")
		r.answer(bob, q, "x")
		r.accept(q, "b")
		plan := r.preview(r.everything())
		r.f.WithClock(ticking(300 * time.Millisecond))
		return r, bob, q, plan
	}

	t.Run("two arrive", func(t *testing.T) {
		r, bob, q, plan := rig(t)
		arrive(r, bob, q, 2)
		if _, err := r.apply(r.everything(), plan, false); err != nil {
			t.Fatalf("ApplyRejudge() = %v, want it applied: the two new answers are all it grades under the locks", err)
		}
		if got := len(r.grades(bob, q)); got != 3 || len(r.rejudgeEntries()) != 1 {
			t.Errorf("bob has %d answers and the trail %d entries, want 3 and 1", got, len(r.rejudgeEntries()))
		}
	})

	t.Run("more arrive than the locked grading has time for", func(t *testing.T) {
		r, bob, q, plan := rig(t)
		arrive(r, bob, q, 5)
		if _, err := r.apply(r.everything(), plan, false); !errors.Is(err, contests.ErrRejudgeScopeTooLarge) {
			t.Fatalf("ApplyRejudge() = %v, want ErrRejudgeScopeTooLarge", err)
		}
		if len(r.rejudgeEntries()) != 0 || slices.Contains(r.f.Rejudge.Calls, "WriteRegrade") {
			t.Error("the refused apply wrote something")
		}
	})
}

// Under its locks the apply grades by the lists its first pass compiled, as
// Submit does under its own: a list too heavy for the cache to keep would
// otherwise be compiled again while every registration of the scope waits.
func TestApplyRejudgeCompilesNothingUnderItsLocksWhenTheAnswersAreUnchanged(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	// Stored, not saved: past the instruction bound, so that ten answers weigh
	// more than half the cache.
	var heavy []contests.Answer
	for range 10 {
		heavy = append(heavy, contests.Answer{MatchKind: contests.MatchRegex,
			Value: `\p{Assigned}{1000}|` + uuid.NewString()})
	}
	if err := r.f.Questions.ReplaceAnswers(t.Context(), q.ID, heavy); err != nil {
		t.Fatalf("ReplaceAnswers() = %v", err)
	}
	ann := r.participant("ann")
	r.wrongAnswer(ann, q, "x")
	plan := r.preview(r.everything())
	r.f.Rejudge.OnLock = func() { r.wrongAnswer(ann, q, "y") }

	before := contests.AnswerListsCompiled()
	if _, err := r.apply(r.everything(), plan, false); err != nil {
		t.Fatalf("ApplyRejudge() = %v", err)
	}
	if got := contests.AnswerListsCompiled() - before; got != 1 {
		t.Errorf("the apply compiled %d answer lists, want 1, before its locks", got)
	}
}

// An answer that lands after the apply graded and before it holds its locks
// is graded under them, and a plan it changes is refused there.
func TestApplyRejudgeRefusesAPlanThatChangedWhileItWaitedForItsLocks(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10, PenaltyPct: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())
	r.f.Rejudge.Calls = nil
	r.f.Rejudge.OnLock = func() {
		if _, err := r.f.Submissions.Insert(t.Context(), contests.SubmissionRequest{
			RegistrationID: ann.ID, QuestionID: q.ID, Value: "b", IsCorrect: true, Points: 10, PenaltyPerAttempt: 1,
			Deadline: conteststest.FixtureNow.Add(time.Hour),
		}); err != nil {
			t.Fatalf("Insert() = %v", err)
		}
	}

	_, err := r.apply(r.everything(), plan, true)
	var changed *contests.RejudgePlanChangedError
	if !errors.As(err, &changed) || len(changed.Plan.Changes) != 1 || changed.Plan.Changes[0].PointsBefore != 9 {
		t.Fatalf("ApplyRejudge() = %v, want ErrRejudgePlanChanged with the pair moving from 9 points", err)
	}
	if !slices.Contains(r.f.Rejudge.Calls, "LockRegistrations") || slices.Contains(r.f.Rejudge.Calls, "WriteRegrade") || len(r.rejudgeEntries()) != 0 {
		t.Errorf("store calls = %v, want the refusal under the locks and nothing written", r.f.Rejudge.Calls)
	}
	r.wantGrades(ann, q, "false/0/false", "true/9/false")
}

// What was graded before the locks was graded by the answers of one contest
// version; a contest saved since is not the one that was graded.
func TestApplyRejudgeRefusesAContestSavedWhileItGraded(t *testing.T) {
	r := newRejudgeRig(t)
	q := r.question(contests.Question{Points: 10}, "a")
	ann := r.participant("ann")
	r.answer(ann, q, "b")
	r.accept(q, "b")
	plan := r.preview(r.everything())
	saved := false
	r.f.Contests.OnLock = func() {
		if saved {
			return
		}
		saved = true
		stored, err := r.f.Contests.ByID(t.Context(), r.c.ID)
		if err != nil {
			t.Fatalf("ByID() = %v", err)
		}
		if _, err := r.f.Contests.MarkContentChanged(t.Context(), stored); err != nil {
			t.Fatalf("MarkContentChanged() = %v", err)
		}
	}

	_, err := r.f.Service.ApplyRejudge(t.Context(), contests.RejudgeCommand{ActorID: r.actor, Scope: r.everything(), PlanDigest: plan.Digest})
	if !errors.Is(err, contests.ErrContestChanged) {
		t.Fatalf("ApplyRejudge() of a contest saved while it graded = %v, want ErrContestChanged", err)
	}
	r.wantGrades(ann, q, "false/0/false")
}

func TestApplyRejudgeRecordsOneEntryWithNoAnswerInIt(t *testing.T) {
	r := newRejudgeRig(t)
	const submitted, reference = "the-submitted-value", "the-reference-value"
	q := r.question(contests.Question{Ord: 1, Points: 10, MaxAttempts: attempts(2)}, reference)
	other := r.question(contests.Question{Ord: 2, Points: 3}, reference)
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, q, submitted)
	r.answer(bob, q, reference)
	r.answer(bob, other, reference)
	r.accept(q, submitted)

	scope := contests.RejudgeScope{ContestID: r.c.ID, AllRegistrations: true, Questions: []uuid.UUID{q.ID}}
	r.rejudge(scope)

	entries := r.rejudgeEntries()
	if len(entries) != 1 || len(r.f.Audit.Loose) != 0 {
		t.Fatalf("recorded %d rejudge entries, %d outside the transaction, want one inside it", len(entries), len(r.f.Audit.Loose))
	}
	e := entries[0]
	if e.ActorID == nil || *e.ActorID != r.actor || e.Entity != "contest" || e.EntityID != r.c.ID.String() {
		t.Errorf("entry = %+v, want the organiser's, on the contest", e)
	}
	encoded, err := json.Marshal(e.Payload)
	if err != nil {
		t.Fatalf("the payload does not encode: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("decode the payload: %v", err)
	}
	want := map[string]any{
		"scope":          map[string]any{"registrations": "all", "questions": []any{q.ID.String()}},
		"pairs_examined": 2.0, "pairs_changed": 2.0, "gainers": 1.0, "losers": 1.0, "reopened": 1.0, "net_points": 0.0,
		"pairs": []any{
			map[string]any{
				"registration_id": bob.ID.String(), "question_id": q.ID.String(),
				"points": map[string]any{"from": 10.0, "to": 0.0}, "correct": map[string]any{"from": true, "to": false},
			},
			map[string]any{
				"registration_id": ann.ID.String(), "question_id": q.ID.String(),
				"points": map[string]any{"from": 0.0, "to": 10.0}, "correct": map[string]any{"from": false, "to": true},
			},
		},
	}
	if got, _ := json.Marshal(payload); string(got) != string(mustJSON(t, want)) {
		t.Errorf("payload =\n%s\nwant\n%s", got, mustJSON(t, want))
	}
	if strings.Contains(string(encoded), submitted) || strings.Contains(string(encoded), reference) {
		t.Errorf("the payload carries an answer: %s", encoded)
	}
	if key := findKey(payload, "value"); key != "" {
		t.Errorf("the payload has a value key at %s", key)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return out
}

// findKey returns the path of the first key named name at any depth of a
// decoded JSON value, or "".
func findKey(v any, name string) string {
	switch node := v.(type) {
	case map[string]any:
		for key, child := range node {
			if key == name {
				return key
			}
			if at := findKey(child, name); at != "" {
				return key + "." + at
			}
		}
	case []any:
		for i, child := range node {
			if at := findKey(child, name); at != "" {
				return fmt.Sprintf("[%d].%s", i, at)
			}
		}
	}
	return ""
}

// The entry lists a bounded number of pairs and says when it left some out;
// the counts always cover them all.
func TestApplyRejudgeListsAThousandPairsInItsEntryAndSaysItStopped(t *testing.T) {
	r := newRejudgeRig(t)
	_, qs := r.many(11, 91)
	for _, q := range qs {
		r.accept(q, "late")
	}

	r.rejudge(r.everything())

	entries := r.rejudgeEntries()
	if len(entries) != 1 {
		t.Fatalf("recorded %d rejudge entries, want 1", len(entries))
	}
	var payload map[string]any
	if err := json.Unmarshal(mustJSON(t, entries[0].Payload), &payload); err != nil {
		t.Fatalf("decode the payload: %v", err)
	}
	pairs, _ := payload["pairs"].([]any)
	if len(pairs) != 1000 || payload["truncated"] != true || payload["pairs_changed"] != 1001.0 {
		t.Errorf("entry lists %d pairs, truncated %v, pairs_changed %v, want 1000, true and 1001",
			len(pairs), payload["truncated"], payload["pairs_changed"])
	}
	if key := findKey(payload, "value"); key != "" {
		t.Errorf("the payload has a value key at %s", key)
	}
}
