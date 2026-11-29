package contests

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrRejudgeBusy is a rejudge that waited the whole bounded time for its
// registrations' locks (RejudgeStore.LockRegistrations) because participants
// were answering. Nothing was written; running it again is the remedy.
var ErrRejudgeBusy = errors.New("participants are answering; the rejudge could not start")

// RejudgeScope names the submissions a rejudge regrades: those of ContestID's
// questions, narrowed on two axes. An axis is either all of the contest's
// (AllRegistrations, AllQuestions), which ignores its list, or exactly the
// ones its list names, so a list left empty names none: the widest scope is
// always asked for, never arrived at. No question, registration or submission
// of another contest is ever read, locked or written.
type RejudgeScope struct {
	ContestID        uuid.UUID
	AllRegistrations bool
	Registrations    []uuid.UUID
	AllQuestions     bool
	Questions        []uuid.UUID
}

// RegradeInput is one stored submission as a regrade reads it. Value is the
// participant's answer, read only to be graded again: it goes into no log, no
// audit entry and no response (§9.2).
type RegradeInput struct {
	SubmissionID   uuid.UUID
	RegistrationID uuid.UUID
	QuestionID     uuid.UUID
	AttemptNo      int
	Value          string
	IsCorrect      bool
	PointsAwarded  int
	AfterSolve     bool
}

// RegradedRow is what a regrade decided for one submission. RegistrationID
// and QuestionID are the submission's own, as RegradeInput carried them. A
// list of them names each submission at most once; the store refuses one
// that repeats.
type RegradedRow struct {
	SubmissionID   uuid.UUID
	RegistrationID uuid.UUID
	QuestionID     uuid.UUID
	IsCorrect      bool
	PointsAwarded  int
	AfterSolve     bool
}

// RejudgeRegistration is a registration a rejudge holds locked.
type RejudgeRegistration struct {
	ID         uuid.UUID
	FullName   string
	TotalScore int
	// SequenceReachedOrd is nil until a rejudge records a reached position.
	SequenceReachedOrd *int
}

// RejudgeStore reads the submissions a rejudge regrades and writes what it
// decided. It grades nothing and bounds nothing: the scope's size and the
// reached positions are the caller's to check.
type RejudgeStore interface {
	// CountScope counts the submissions in scope.
	CountScope(ctx context.Context, scope RejudgeScope) (int, error)
	// EachSubmission hands fn the submissions in scope one at a time, ordered
	// by registration, question and attempt number, and stops at fn's first
	// error, which it returns. Inside a transaction fn must not use that
	// transaction at all, neither this store nor any other query on ctx: the
	// read is still open on its connection. A caller loads what fn needs
	// first.
	EachSubmission(ctx context.Context, scope RejudgeScope, fn func(RegradeInput) error) error
	// LockRegistrations takes the row lock RegistrationRepository.Lock takes
	// on every registration of the contest that scope's registration axis
	// names, whatever its questions, in identifier order, and returns them in that
	// order. Inside a transaction only. The wait for each registration's
	// lock is bounded: past it, ErrRejudgeBusy.
	LockRegistrations(ctx context.Context, scope RejudgeScope) ([]RejudgeRegistration, error)
	// TotalsWith returns, for every registration of the contest that changes
	// names, the points total RegistrationRepository.RefreshScores would write
	// were changes applied. It writes nothing.
	TotalsWith(ctx context.Context, contestID uuid.UUID, changes []RegradedRow) (map[uuid.UUID]int, error)
	// WriteRegrade stores changes and brings the answer counters of the
	// registrations they name in step. reached maps a registration to a
	// sequential position to keep open; a stored position only ever rises.
	// A row or a position of a registration or question outside the contest
	// is refused. A refusal can come after part of the write: the caller
	// returns it, so the transaction rolls back, and never commits after it.
	// Inside a transaction only, with the registrations locked.
	// It leaves total_score to RegistrationRepository.RefreshScores.
	WriteRegrade(ctx context.Context, contestID uuid.UUID, changes []RegradedRow, reached map[uuid.UUID]int) error
}
