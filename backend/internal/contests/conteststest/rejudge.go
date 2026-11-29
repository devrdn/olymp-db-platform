package conteststest

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/google/uuid"
)

// Rejudge is an in-memory contests.RejudgeStore over the fixture's question,
// submission and registration stores and its sequential gate, so what it
// writes is what they read.
//
// It keeps no answer counters and no blind mark: the fakes have no query
// journal to derive them from. Those, and the wait for the locks, are tested
// in internal/postgres/rejudge_test.go.
type Rejudge struct {
	questions     *Questions
	submissions   *Submissions
	registrations *Registrations
	sequence      *SequentialProgress
}

var _ contests.RejudgeStore = (*Rejudge)(nil)

func NewRejudge(questions *Questions, submissions *Submissions, registrations *Registrations, sequence *SequentialProgress) *Rejudge {
	return &Rejudge{questions: questions, submissions: submissions, registrations: registrations, sequence: sequence}
}

// named reports whether a scope's axis names id: all of it, or its list.
func named(all bool, list []uuid.UUID, id uuid.UUID) bool {
	return all || slices.Contains(list, id)
}

func (r *Rejudge) inScope(scope contests.RejudgeScope) []contests.RegradeInput {
	var in []contests.RegradeInput
	for key, recorded := range r.submissions.byKey {
		if r.questions.byID[key.questionID].ContestID != scope.ContestID ||
			r.registrations.byID[key.registrationID].ContestID != scope.ContestID ||
			!named(scope.AllRegistrations, scope.Registrations, key.registrationID) ||
			!named(scope.AllQuestions, scope.Questions, key.questionID) {
			continue
		}
		for _, s := range recorded {
			in = append(in, regradeInput(s))
		}
	}
	slices.SortFunc(in, regradeOrder)
	return in
}

// regradeInput is a stored submission as a regrade reads it.
func regradeInput(s contests.Submission) contests.RegradeInput {
	return contests.RegradeInput{
		SubmissionID: s.ID, RegistrationID: s.RegistrationID, QuestionID: s.QuestionID,
		AttemptNo: s.AttemptNo, Value: s.Value, IsCorrect: s.IsCorrect,
		PointsAwarded: s.PointsAwarded, AfterSolve: s.AfterSolve,
	}
}

// regradeOrder is the order EachSubmission promises: registration, question,
// attempt, identifiers compared as the database compares them.
func regradeOrder(a, b contests.RegradeInput) int {
	return cmp.Or(
		bytes.Compare(a.RegistrationID[:], b.RegistrationID[:]),
		bytes.Compare(a.QuestionID[:], b.QuestionID[:]),
		a.AttemptNo-b.AttemptNo)
}

func (r *Rejudge) CountScope(_ context.Context, scope contests.RejudgeScope) (int, error) {
	return len(r.inScope(scope)), nil
}

func (r *Rejudge) EachSubmission(_ context.Context, scope contests.RejudgeScope, fn func(contests.RegradeInput) error) error {
	for _, in := range r.inScope(scope) {
		if err := fn(in); err != nil {
			return err
		}
	}
	return nil
}

// LockRegistrations only refuses to run outside a unit of work, as the real
// one does: the fake runs one caller at a time, so there is nothing to hold.
func (r *Rejudge) LockRegistrations(ctx context.Context, scope contests.RejudgeScope) ([]contests.RejudgeRegistration, error) {
	if !inTx(ctx) {
		return nil, errors.New("locking a registration must run inside a transaction")
	}
	var locked []contests.RejudgeRegistration
	for id, p := range r.registrations.byID {
		if p.ContestID != scope.ContestID || !named(scope.AllRegistrations, scope.Registrations, id) {
			continue
		}
		reg := contests.RejudgeRegistration{ID: id, FullName: p.FullName, TotalScore: p.TotalScore}
		if ord, ok := r.sequence.reached[id]; ok {
			reg.SequenceReachedOrd = &ord
		}
		locked = append(locked, reg)
	}
	slices.SortFunc(locked, func(a, b contests.RejudgeRegistration) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return locked, nil
}

func (r *Rejudge) TotalsWith(_ context.Context, contestID uuid.UUID, changes []contests.RegradedRow) (map[uuid.UUID]int, error) {
	regraded, err := regradedByID(changes)
	if err != nil {
		return nil, err
	}
	scores := NewScores(r.questions, r.submissions)
	totals := map[uuid.UUID]int{}
	for _, c := range changes {
		if r.registrations.byID[c.RegistrationID].ContestID != contestID {
			continue
		}
		if _, done := totals[c.RegistrationID]; !done {
			totals[c.RegistrationID] = scores.totalWith(c.RegistrationID, regraded)
		}
	}
	return totals, nil
}

// regradedByID indexes changes by submission and refuses one named twice, as
// the real store does.
func regradedByID(changes []contests.RegradedRow) (map[uuid.UUID]contests.RegradedRow, error) {
	regraded := make(map[uuid.UUID]contests.RegradedRow, len(changes))
	for _, c := range changes {
		if _, twice := regraded[c.SubmissionID]; twice {
			return nil, fmt.Errorf("submission %s is regraded twice", c.SubmissionID)
		}
		regraded[c.SubmissionID] = c
	}
	return regraded, nil
}

// WriteRegrade writes nothing when a change names no stored submission of
// its registration and question, or anything outside the contest, as the real
// one's transaction rolls back.
func (r *Rejudge) WriteRegrade(ctx context.Context, contestID uuid.UUID, changes []contests.RegradedRow, reached map[uuid.UUID]int) error {
	if !inTx(ctx) {
		return errors.New("writing a regrade must run inside a transaction")
	}
	if _, err := regradedByID(changes); err != nil {
		return err
	}
	for id := range reached {
		if p, ok := r.registrations.byID[id]; !ok || p.ContestID != contestID {
			return fmt.Errorf("registration %s is not the contest's", id)
		}
	}
	stored := make([]*contests.Submission, len(changes))
	for i, c := range changes {
		if r.registrations.byID[c.RegistrationID].ContestID != contestID || r.questions.byID[c.QuestionID].ContestID != contestID {
			return fmt.Errorf("submission %s is not the contest's", c.SubmissionID)
		}
		recorded := r.submissions.byKey[submissionKey{c.RegistrationID, c.QuestionID}]
		at := slices.IndexFunc(recorded, func(s contests.Submission) bool { return s.ID == c.SubmissionID })
		if at < 0 {
			return fmt.Errorf("submission %s is not one of registration %s for question %s", c.SubmissionID, c.RegistrationID, c.QuestionID)
		}
		stored[i] = &recorded[at]
	}
	for i, c := range changes {
		stored[i].IsCorrect, stored[i].PointsAwarded, stored[i].AfterSolve = c.IsCorrect, c.PointsAwarded, c.AfterSolve
	}
	for id, ord := range reached {
		if ord > r.sequence.reached[id] {
			r.sequence.reached[id] = ord
		}
	}
	return nil
}
