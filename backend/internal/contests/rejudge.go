package contests

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/google/uuid"
)

// Errors about rejudging a contest's stored answers.
var (
	// ErrRejudgeBusy is a rejudge the database could not carry out just now:
	// it waited the whole bounded time for its registrations' locks
	// (RejudgeStore.LockRegistrations) because participants were answering,
	// or a statement of it was cancelled or lost a deadlock
	// (RejudgeStore.Apply, RejudgeStore.Snapshot). The HTTP layer answers a
	// rejudge with it too when another holds the slot it needs. Nothing was
	// written; running it again is the remedy.
	ErrRejudgeBusy = errors.New("the rejudge could not be carried out just now")
	// ErrRejudgeScopeTooLarge is a rejudge naming more registrations than
	// MaxRejudgeRegistrations or more questions than MaxRejudgeQuestions,
	// reading more submissions than MaxRejudgeSubmissions, changing more
	// than MaxRejudgeChanges, or taking longer to grade than a rejudge may.
	// A narrower scope is the remedy.
	ErrRejudgeScopeTooLarge = errors.New("the rejudge covers too much at once")
	// ErrRejudgeLossesUnconfirmed is an apply with a loser in its plan
	// (RejudgePlan.Losers) and without ConfirmLosses.
	ErrRejudgeLossesUnconfirmed = errors.New("the rejudge takes points away and that was not confirmed")
	// ErrRejudgeNotAvailable is a rejudge of a contest that is not running
	// or finished: nothing is answered before the start, and an archived
	// contest is a record.
	ErrRejudgeNotAvailable = errors.New("a contest is rejudged only while it runs or once it has finished")
	// ErrRejudgePlanChanged is an apply whose plan, rebuilt under the locks,
	// is not the one the preview showed. It arrives as a
	// *RejudgePlanChangedError carrying the plan as it is now.
	ErrRejudgePlanChanged = errors.New("the rejudge would no longer do what its preview showed")
)

// Bounds on one rejudge (CLAUDE.md rule 2).
const (
	// MaxRejudgeRegistrations and MaxRejudgeQuestions bound the lists a
	// scope names; a whole axis is asked for with its All flag instead.
	MaxRejudgeRegistrations = maxRosterEntries
	MaxRejudgeQuestions     = MaxPackageQuestions
	// MaxRejudgeSubmissions bounds the submissions a rejudge reads.
	MaxRejudgeSubmissions = 100_000
	// MaxRejudgeChanges bounds the submissions one rejudge rewrites, which
	// it does holding every registration it touches locked, while an answer
	// waits three seconds for that lock. It bounds the rewrite, not the whole
	// hold: the totals and the answer counters are recounted over everything
	// the touched registrations ever submitted, in scope or not. Measured
	// with a thousand registrations, the hold was about one second at this
	// bound in a contest of 100 000 submissions, and 1.5 to 1.7 seconds for
	// a thousand changed rows in one of 500 000.
	MaxRejudgeChanges = 20_000
	// maxRejudgeAuditPairs bounds the changed pairs one audit entry lists.
	maxRejudgeAuditPairs = 1000
)

// How long one rejudge may grade. The cost of grading is set by the stored
// answers and the patterns they are matched with (answerMatcher), not by
// their number, so it is bounded by time: past it the scope is refused as too
// large. The time runs from just before the submissions are streamed and is
// checked before each answer graded, so it includes the reading in between,
// and one answer being matched is not interrupted: the bound is passed by at
// most the cost of that one. Under the locks only the answers that arrived
// since the unlocked pass are graded, in a fraction of what an answer waits
// for its registration's lock.
const (
	RejudgeGradingTime       = 5 * time.Second
	rejudgeLockedGradingTime = time.Second
)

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

// RejudgeRegistration is a registration in a rejudge's scope, as a preview
// reads it and an apply holds it locked.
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
	// Registrations returns the registrations of the contest that scope's
	// registration axis names, in identifier order, and locks nothing: every
	// one of a list, and under AllRegistrations those with a submission in
	// scope, so its size follows the list's bound or the submissions', which
	// the caller counts first.
	Registrations(ctx context.Context, scope RejudgeScope) ([]RejudgeRegistration, error)
	// LockRegistrations takes the row lock RegistrationRepository.Lock takes
	// on the registrations of the contest that scope's registration axis
	// names and that have a submission in scope, in identifier order, and
	// returns them in that order. One with none has nothing to regrade, and
	// its first answer in scope, given meanwhile, is neither waited for nor
	// regraded: it is graded by the answers its own transaction read, which
	// are the ones in force unless SaveAnswers committed after that read and
	// before this lock; a second rejudge regrades it then. Inside a
	// transaction only. The wait for each registration's lock is bounded:
	// past it, ErrRejudgeBusy.
	LockRegistrations(ctx context.Context, scope RejudgeScope) ([]RejudgeRegistration, error)
	// Snapshot runs read with every statement of it seeing the database as
	// of one instant and nothing locked, and returns its error. A statement
	// the database cancelled is answered ErrRejudgeBusy.
	Snapshot(ctx context.Context, read func(ctx context.Context) error) error
	// Apply runs write in one transaction, as storage.UnitOfWork.Do does, and
	// returns its error. When the database ended a statement of it, by the
	// statement timeout or as a deadlock's victim, the answer is
	// ErrRejudgeBusy and nothing is written.
	Apply(ctx context.Context, write func(ctx context.Context) error) error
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

// RejudgeCommand asks for a rejudge of Scope. PreviewRejudge reads Scope
// only; ApplyRejudge records ActorID and holds the organiser to the rest.
type RejudgeCommand struct {
	ActorID uuid.UUID
	Scope   RejudgeScope
	// ExpectedVersion is the contest version the preview answered; nil
	// expects nothing.
	ExpectedVersion *int64
	// PlanDigest is the Digest of the plan the organiser confirmed.
	PlanDigest string
	// ConfirmLosses accepts that somebody loses by the plan.
	ConfirmLosses bool
}

// RejudgePlan is what a rejudge changes: what PreviewRejudge shows and
// ApplyRejudge writes. It carries no submitted value and no reference answer.
type RejudgePlan struct {
	ContestVersion int64
	// PairsExamined counts the (registration, question) pairs with a
	// submission in scope; Changes lists those the rejudge changes.
	PairsExamined int
	// Gainers and Losers count the changed pairs that gain or lose: points
	// or the solve, and where the contest does not score points, the solve
	// moving to an earlier or a later attempt. Reopened counts the pairs
	// that lost their solve and have attempts left to spend.
	Gainers, Losers, Reopened int
	// GainingParticipants and LosingParticipants count the registrations
	// with a gaining or a losing pair; one with both is in both.
	GainingParticipants, LosingParticipants int
	// NetPoints is the sum of the changes to the registrations' totals.
	NetPoints int
	// Changes has the losers first, the largest loss first, then the gainers.
	Changes []RejudgeChange
	// Digest identifies the rows the plan writes, for ApplyRejudge to
	// compare with what it finds under the locks.
	Digest string
}

// FirstChanges is at most n of the plan's changes, in its order, and whether
// it left some out.
func (p RejudgePlan) FirstChanges(n int) ([]RejudgeChange, bool) {
	listed := p.Changes[:min(len(p.Changes), n)]
	return listed, len(listed) < len(p.Changes)
}

// RejudgeChange is one changed (registration, question) pair. The points are
// the pair's own; the totals are the registration's, bonus credit included.
type RejudgeChange struct {
	RegistrationID              uuid.UUID
	ParticipantName             string
	QuestionID                  uuid.UUID
	CorrectBefore, CorrectAfter bool
	PointsBefore, PointsAfter   int
	TotalBefore, TotalAfter     int
}

// RejudgePlanChangedError is ErrRejudgePlanChanged with the plan as it is now,
// for the organiser to confirm instead of the one they saw.
type RejudgePlanChangedError struct {
	Plan RejudgePlan
}

func (e *RejudgePlanChangedError) Error() string { return ErrRejudgePlanChanged.Error() }

// Is makes errors.Is(err, ErrRejudgePlanChanged) hold.
func (e *RejudgePlanChangedError) Is(target error) bool { return target == ErrRejudgePlanChanged }

// PreviewRejudge reports what regrading cmd.Scope by the current reference
// answers would change. It takes no lock and writes nothing; every read of it
// sees one instant, so its totals agree with its rows.
func (s *Service) PreviewRejudge(ctx context.Context, cmd RejudgeCommand) (RejudgePlan, error) {
	if err := cmd.Scope.checkLists(); err != nil {
		return RejudgePlan{}, err
	}
	var plan RejudgePlan
	err := s.rejudge.Snapshot(ctx, func(ctx context.Context) error {
		c, err := s.contests.ByID(ctx, cmd.Scope.ContestID)
		if err != nil {
			return err
		}
		r, err := s.planRejudge(ctx, c, cmd.Scope, false, verdicts{}, lists{}, RejudgeGradingTime)
		plan = r.plan
		return err
	})
	if err != nil {
		return RejudgePlan{}, err
	}
	return plan, nil
}

// ApplyRejudge regrades cmd.Scope and writes the result: the submissions,
// the answer counters, the reached positions, the totals and one audit entry,
// in one transaction. It writes only the plan cmd.PlanDigest names, and a
// plan that changes nothing is applied too, leaving only the entry.
//
// It works the plan out twice. First with nothing locked, as a preview does:
// whatever it would refuse (the scope, a plan other than the confirmed one,
// an unconfirmed loss) is refused here, before anybody waits. Then in the
// transaction, holding the contest's row and, from before it reads, the
// registrations RejudgeStore.LockRegistrations locks, whose contract says
// which answers that keeps out. The answers the first pass graded are not
// graded again there, only those that arrived since, by the answer lists the
// first pass compiled: grading is the one step whose cost the stored answers
// set, and it stays out of the time the locks are held.
// The first pass's verdicts stand because the reference answers are those of
// one contest version, which the second pass finds unchanged or refuses.
//
// The contest is locked before the registrations, an order no other writer
// inverts: an answer takes its registration alone, a content edit the
// contest alone.
func (s *Service) ApplyRejudge(ctx context.Context, cmd RejudgeCommand) (RejudgePlan, error) {
	if err := cmd.Scope.checkLists(); err != nil {
		return RejudgePlan{}, err
	}
	graded, compiled := verdicts{}, lists{}
	var gradedAt int64
	err := s.rejudge.Snapshot(ctx, func(ctx context.Context) error {
		c, err := s.contests.ByID(ctx, cmd.Scope.ContestID)
		if err != nil {
			return err
		}
		gradedAt = c.Version
		_, err = s.confirmedPlan(ctx, c, cmd, false, graded, compiled, RejudgeGradingTime)
		return err
	})
	if err != nil {
		return RejudgePlan{}, err
	}

	var applied RejudgePlan
	err = s.rejudge.Apply(ctx, func(ctx context.Context) error {
		if err := s.contests.LockContest(ctx, cmd.Scope.ContestID); err != nil {
			return err
		}
		c, err := s.contests.ByID(ctx, cmd.Scope.ContestID)
		if err != nil {
			return err
		}
		if c.Version != gradedAt {
			return fmt.Errorf("%w: it was at version %d when its answers were graded and is now at %d",
				ErrContestChanged, gradedAt, c.Version)
		}
		r, err := s.confirmedPlan(ctx, c, cmd, true, graded, compiled, rejudgeLockedGradingTime)
		if err != nil {
			return err
		}
		reached, err := s.reachedBefore(ctx, c, r)
		if err != nil {
			return err
		}
		if err := s.rejudge.WriteRegrade(ctx, c.ID, r.rows, reached); err != nil {
			return err
		}
		if err := s.registrations.RefreshScores(ctx, r.touched); err != nil {
			return err
		}
		applied = r.plan
		return s.record(ctx, cmd.ActorID, audit.ActionContestRejudge, c.ID, r.auditPayload())
	})
	if err != nil {
		return RejudgePlan{}, err
	}
	return applied, nil
}

// confirmedPlan works out the rejudge cmd asks for on contest c and refuses
// it unless it is the one the organiser confirmed: made at the version they
// saw, with the digest they sent, its losses accepted. The other arguments
// are planRejudge's.
func (s *Service) confirmedPlan(ctx context.Context, c Contest, cmd RejudgeCommand, hold bool,
	graded verdicts, compiled lists, within time.Duration) (regrade, error) {
	if err := Expect(cmd.ExpectedVersion).check(c); err != nil {
		return regrade{}, err
	}
	r, err := s.planRejudge(ctx, c, cmd.Scope, hold, graded, compiled, within)
	if err != nil {
		return regrade{}, err
	}
	if r.plan.Digest != cmd.PlanDigest {
		return regrade{}, &RejudgePlanChangedError{Plan: r.plan}
	}
	if r.plan.Losers > 0 && !cmd.ConfirmLosses {
		return regrade{}, fmt.Errorf("%w: %d of them lose", ErrRejudgeLossesUnconfirmed, r.plan.Losers)
	}
	return r, nil
}

// checkLists bounds the lists a scope carries, before anything is read.
func (scope RejudgeScope) checkLists() error {
	if len(scope.Registrations) > MaxRejudgeRegistrations {
		return fmt.Errorf("%w: it names %d participants, at most %d",
			ErrRejudgeScopeTooLarge, len(scope.Registrations), MaxRejudgeRegistrations)
	}
	if len(scope.Questions) > MaxRejudgeQuestions {
		return fmt.Errorf("%w: it names %d questions, at most %d",
			ErrRejudgeScopeTooLarge, len(scope.Questions), MaxRejudgeQuestions)
	}
	return nil
}

// verdicts is whether each submission graded so far, by its identifier,
// satisfies its question's reference answers. It holds no value.
type verdicts map[uuid.UUID]bool

// lists are the reference answers each question was graded by so far,
// compiled, by the question's identifier.
type lists map[uuid.UUID]*compiledAnswers

// regrade is a rejudge worked out: the plan, and what applying it writes.
type regrade struct {
	plan RejudgePlan
	// asked is the scope as the command named it, each list without repeats.
	asked RejudgeScope
	// pairs are the changed pairs, each with how it ranks; plan.Changes is
	// made of them once they are all known.
	pairs []rankedChange
	// rows are the submissions whose grade changes.
	rows []RegradedRow
	// touched are the registrations rows name, each once; reopened those
	// among them with a pair open again.
	touched, reopened []uuid.UUID
	registrations     map[uuid.UUID]RejudgeRegistration
	// lastOrd is the position of the contest's last question.
	lastOrd int
}

// planRejudge works out the rejudge of asked on contest c. It writes nothing;
// with hold it locks the registrations it reads, inside the caller's
// transaction. A submission graded holds a verdict it takes instead of
// grading again; the others it grades, for no longer than within, and adds.
// It grades a question by its list in compiled when that is the answers it
// reads, and adds the list it compiled otherwise, so a pass after another
// compiles nothing for answers that did not change.
func (s *Service) planRejudge(ctx context.Context, c Contest, asked RejudgeScope, hold bool,
	graded verdicts, compiled lists, within time.Duration) (regrade, error) {
	if !c.Rejudgeable() {
		return regrade{}, fmt.Errorf("%w: it is %s", ErrRejudgeNotAvailable, c.Status)
	}
	listed, err := s.questions.List(ctx, c.ID)
	if err != nil {
		return regrade{}, err
	}
	r := regrade{registrations: map[uuid.UUID]RejudgeRegistration{}}
	questions := make(map[uuid.UUID]Question, len(listed))
	for _, q := range listed {
		questions[q.ID] = q
		r.lastOrd = max(r.lastOrd, q.Ord)
	}

	if r.asked, err = askedScope(asked, questions); err != nil {
		return regrade{}, err
	}
	// The bound comes before the registrations are read, which are as many
	// as answered in scope. Holding the locks it is taken again over exactly
	// what is locked, the pass before having bounded what is.
	if !hold {
		if err := s.checkScopeSize(ctx, r.asked); err != nil {
			return regrade{}, err
		}
	}
	held, registrations, err := s.heldScope(ctx, r.asked, hold)
	if err != nil {
		return regrade{}, err
	}
	for _, reg := range registrations {
		r.registrations[reg.ID] = reg
	}
	if hold {
		if err := s.checkScopeSize(ctx, held); err != nil {
			return regrade{}, err
		}
	}

	// The submissions arrive pair after pair, so one pair's attempts are all
	// that is held besides the verdicts and what changes.
	var pair []RegradeInput
	graders := lists{}
	deadline := s.now().Add(within)
	decide := func() error {
		if len(pair) == 0 {
			return nil
		}
		q, ok := questions[pair[0].QuestionID]
		if !ok {
			return fmt.Errorf("%w: %s, which an answer in scope is to", ErrQuestionNotFound, pair[0].QuestionID)
		}
		// A choice's stored value is the option chosen (Submit takes nothing
		// else), so the grader compares it with the options correct now.
		accepts := func(attempt RegradeInput) (bool, error) {
			if verdict, known := graded[attempt.SubmissionID]; known {
				return verdict, nil
			}
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if s.now().After(deadline) {
				return false, fmt.Errorf("%w: grading its answers took longer than %s", ErrRejudgeScopeTooLarge, within)
			}
			grader, ok := graders[q.ID]
			if !ok {
				grader = s.grader(ctx, q, compiled[q.ID])
				graders[q.ID], compiled[q.ID] = grader, grader
			}
			graded[attempt.SubmissionID] = grader.test(attempt.Value)
			return graded[attempt.SubmissionID], nil
		}
		decided, err := regradePair(pair, accepts, awardablePoints(q, c), penaltyAmount(q, c))
		if err != nil {
			return err
		}
		r.decide(pair, q, decided, c.ScoresPoints())
		pair = pair[:0]
		if len(r.rows) > MaxRejudgeChanges {
			return fmt.Errorf("%w: it changes more than %d answers", ErrRejudgeScopeTooLarge, MaxRejudgeChanges)
		}
		return nil
	}
	err = s.rejudge.EachSubmission(ctx, held, func(in RegradeInput) error {
		if len(pair) > 0 && (pair[0].RegistrationID != in.RegistrationID || pair[0].QuestionID != in.QuestionID) {
			if err := decide(); err != nil {
				return err
			}
		}
		pair = append(pair, in)
		return nil
	})
	if err == nil {
		err = decide()
	}
	if err != nil {
		return regrade{}, err
	}

	totals, err := s.rejudge.TotalsWith(ctx, c.ID, r.rows)
	if err != nil {
		return regrade{}, err
	}
	r.total(c.Version, totals)
	return r, nil
}

// checkScopeSize refuses a scope holding more submissions than a rejudge
// reads.
func (s *Service) checkScopeSize(ctx context.Context, scope RejudgeScope) error {
	count, err := s.rejudge.CountScope(ctx, scope)
	if err != nil {
		return err
	}
	if count > MaxRejudgeSubmissions {
		return fmt.Errorf("%w: it covers %d answers, at most %d", ErrRejudgeScopeTooLarge, count, MaxRejudgeSubmissions)
	}
	return nil
}

// askedScope is the scope a command carries as a rejudge takes it: each list
// without repeats, no list beside an All flag, a list left empty naming
// nothing, and every question named proven the contest's. With heldScope it
// makes every scope a rejudge hands to its store.
func askedScope(command RejudgeScope, questions map[uuid.UUID]Question) (RejudgeScope, error) {
	asked := RejudgeScope{ContestID: command.ContestID, AllRegistrations: command.AllRegistrations, AllQuestions: command.AllQuestions}
	if !asked.AllRegistrations {
		asked.Registrations = distinctIDs(command.Registrations)
	}
	if !asked.AllQuestions {
		asked.Questions = distinctIDs(command.Questions)
		for _, id := range asked.Questions {
			if _, ok := questions[id]; !ok {
				return RejudgeScope{}, fmt.Errorf("%w: %s", ErrQuestionNotFound, id)
			}
		}
	}
	return asked, nil
}

// heldScope reads the registrations asked is about, locking them with hold,
// and returns asked naming them one by one, exactly those read or locked,
// never the whole axis: a registration that appears after an apply took its
// locks is then in neither the read nor the write. A registration named that
// is not the contest's is not found; that is checked on the read that locks
// nothing, which returns every one a list names, where the lock leaves out
// those with no answer in scope.
func (s *Service) heldScope(ctx context.Context, asked RejudgeScope, hold bool) (RejudgeScope, []RejudgeRegistration, error) {
	var (
		registrations []RejudgeRegistration
		err           error
	)
	if hold {
		registrations, err = s.rejudge.LockRegistrations(ctx, asked)
	} else {
		registrations, err = s.rejudge.Registrations(ctx, asked)
	}
	if err != nil {
		return RejudgeScope{}, nil, err
	}
	if !hold && !asked.AllRegistrations && len(registrations) != len(asked.Registrations) {
		return RejudgeScope{}, nil, fmt.Errorf("%w: %d of the %d named take part in this contest",
			ErrParticipantNotFound, len(registrations), len(asked.Registrations))
	}
	held := asked
	held.AllRegistrations, held.Registrations = false, make([]uuid.UUID, len(registrations))
	for i, reg := range registrations {
		held.Registrations[i] = reg.ID
	}
	return held, registrations, nil
}

// distinctIDs is ids in identifier order, each once; never nil.
func distinctIDs(ids []uuid.UUID) []uuid.UUID {
	sorted := append([]uuid.UUID{}, ids...)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(sorted)
}

// regradePair decides every attempt of one (registration, question) pair
// again, in attempt order. The first attempt accepts takes is the only
// correct one, worth what an answer at that attempt is awarded when it is
// made (AwardedPoints). The attempts after it are marked as following the
// solve, neither right nor wrong, and are not put to accepts; the ones before
// it are wrong. It stops at accepts' first error.
func regradePair(attempts []RegradeInput, accepts func(RegradeInput) (bool, error), face, penalty int) ([]RegradedRow, error) {
	rows := make([]RegradedRow, len(attempts))
	solved := false
	for i, a := range attempts {
		rows[i] = RegradedRow{SubmissionID: a.SubmissionID, RegistrationID: a.RegistrationID, QuestionID: a.QuestionID}
		if solved {
			rows[i].AfterSolve = true
			continue
		}
		accepted, err := accepts(a)
		if err != nil {
			return nil, err
		}
		if accepted {
			solved = true
			rows[i].IsCorrect = true
			rows[i].PointsAwarded = AwardedPoints(face, penalty, a.AttemptNo-1)
		}
	}
	return rows, nil
}

// rankedChange is a changed pair with how it ranks among the others.
type rankedChange struct {
	RejudgeChange
	// outcome is negative for a pair that loses, positive for one that gains
	// and zero for one that does neither.
	outcome int
}

// outcomeOf ranks a pair by what its participant is scored on. Points, where
// the contest scores them: fewer is a loss, more a gain, and so is the solve
// itself, which a bonus is worth nothing without. Elsewhere the solve and
// when it came: under ICPC and in winner mode an attempt later is a worse
// result for the same points. solvedBefore and solvedAfter are the solving
// attempt's number, zero for none.
func outcomeOf(c RejudgeChange, solvedBefore, solvedAfter int, scoresPoints bool) int {
	switch {
	case c.PointsAfter < c.PointsBefore, c.CorrectBefore && !c.CorrectAfter:
		return -1
	case c.PointsAfter > c.PointsBefore, !c.CorrectBefore && c.CorrectAfter:
		return 1
	case scoresPoints:
		return 0
	default:
		return cmp.Compare(solvedBefore, solvedAfter)
	}
}

// decide adds one pair to the regrade: stored is the pair's attempts as they
// are, decided what regradePair made of them.
func (r *regrade) decide(stored []RegradeInput, q Question, decided []RegradedRow, scoresPoints bool) {
	r.plan.PairsExamined++
	change := RejudgeChange{RegistrationID: stored[0].RegistrationID, QuestionID: q.ID}
	changed := false
	solvedBefore, solvedAfter := 0, 0
	for i, was := range stored {
		now := decided[i]
		if was.IsCorrect {
			change.CorrectBefore, solvedBefore = true, was.AttemptNo
		}
		if now.IsCorrect {
			change.CorrectAfter, solvedAfter = true, was.AttemptNo
		}
		change.PointsBefore += was.PointsAwarded
		change.PointsAfter += now.PointsAwarded
		if was.IsCorrect != now.IsCorrect || was.PointsAwarded != now.PointsAwarded || was.AfterSolve != now.AfterSolve {
			r.rows = append(r.rows, now)
			changed = true
		}
	}
	if !changed {
		return
	}
	r.pairs = append(r.pairs, rankedChange{RejudgeChange: change, outcome: outcomeOf(change, solvedBefore, solvedAfter, scoresPoints)})
	// Pairs arrive grouped by registration, so a repeat is the last one.
	if len(r.touched) == 0 || r.touched[len(r.touched)-1] != change.RegistrationID {
		r.touched = append(r.touched, change.RegistrationID)
	}
	if !change.CorrectBefore || change.CorrectAfter || isClosed(q.MaxAttempts, AttemptStats{Attempts: len(stored)}) {
		return
	}
	r.plan.Reopened++
	if len(r.reopened) == 0 || r.reopened[len(r.reopened)-1] != change.RegistrationID {
		r.reopened = append(r.reopened, change.RegistrationID)
	}
}

// total finishes the plan once every pair is decided: the names, the
// registrations' totals before and after (totals is RejudgeStore.TotalsWith
// of the changed rows), the counts, the order and the digest. It leaves the
// changed rows in submission order, the order the digest reads them in.
func (r *regrade) total(version int64, totals map[uuid.UUID]int) {
	r.plan.ContestVersion = version
	for _, id := range r.touched {
		r.plan.NetPoints += totals[id] - r.registrations[id].TotalScore
	}
	losing, gaining := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for i := range r.pairs {
		c := &r.pairs[i]
		registration := r.registrations[c.RegistrationID]
		c.ParticipantName = registration.FullName
		c.TotalBefore, c.TotalAfter = registration.TotalScore, totals[c.RegistrationID]
		switch {
		case c.outcome < 0:
			r.plan.Losers++
			losing[c.RegistrationID] = true
		case c.outcome > 0:
			r.plan.Gainers++
			gaining[c.RegistrationID] = true
		}
	}
	r.plan.LosingParticipants, r.plan.GainingParticipants = len(losing), len(gaining)
	// Losers, then gainers, then the rest; the larger move of points first.
	place := func(c rankedChange) int {
		switch {
		case c.outcome < 0:
			return 0
		case c.outcome > 0:
			return 1
		default:
			return 2
		}
	}
	moved := func(c rankedChange) int { return max(c.PointsAfter-c.PointsBefore, c.PointsBefore-c.PointsAfter) }
	slices.SortStableFunc(r.pairs, func(a, b rankedChange) int {
		return cmp.Or(place(a)-place(b), moved(b)-moved(a), strings.Compare(a.ParticipantName, b.ParticipantName))
	})
	r.plan.Changes = make([]RejudgeChange, len(r.pairs))
	for i, c := range r.pairs {
		r.plan.Changes[i] = c.RejudgeChange
	}

	slices.SortFunc(r.rows, func(a, b RegradedRow) int { return bytes.Compare(a.SubmissionID[:], b.SubmissionID[:]) })
	r.plan.Digest = rejudgeDigest(version, r.rows)
}

// RejudgeDigestChars is the length of a RejudgePlan.Digest: the hex of a
// SHA-256.
const RejudgeDigestChars = 2 * sha256.Size

// rejudgeDigest identifies what a plan writes: the contest version it was
// made at and every changed row's new grade, rows being in submission order.
// Nothing else is in it: the totals also follow from answers outside the
// scope, which may arrive between the preview and the apply, so the totals and
// the participants reopened that a preview shows may move while the rows to
// write may not. The apply answers the values it wrote.
func rejudgeDigest(version int64, rows []RegradedRow) string {
	digest := sha256.New()
	fmt.Fprintf(digest, "%d\n", version)
	for _, row := range rows {
		fmt.Fprintf(digest, "%s %t %d %t\n", row.SubmissionID, row.IsCorrect, row.PointsAwarded, row.AfterSolve)
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// reachedBefore is, for each registration the regrade reopens a question
// for in a sequential contest, the position to keep open (§6.1.1): the
// highest open to it now, before the write, when that is beyond what an
// earlier rejudge recorded. Every question closed counts as the last one,
// so a position is never below the first question or past the last.
func (s *Service) reachedBefore(ctx context.Context, c Contest, r regrade) (map[uuid.UUID]int, error) {
	if !c.SequentialActive() {
		return nil, nil
	}
	reached := make(map[uuid.UUID]int, len(r.reopened))
	open, err := s.sequence.OpenThroughOf(ctx, c.ID, r.reopened)
	if err != nil {
		return nil, fmt.Errorf("read how far the reopened registrations had reached: %w", err)
	}
	for _, id := range r.reopened {
		through := min(open[id], r.lastOrd)
		if recorded := r.registrations[id].SequenceReachedOrd; through < 1 || (recorded != nil && *recorded >= through) {
			continue
		}
		reached[id] = through
	}
	return reached, nil
}

// auditPayload is the rejudge as the trail keeps it: its scope, its counts
// and at most maxRejudgeAuditPairs changed pairs, with "truncated" when
// there are more. Identifiers, points and correctness only (§9.2).
func (r regrade) auditPayload() map[string]any {
	axis := func(all bool, ids []uuid.UUID) any {
		if all {
			return "all"
		}
		named := make([]string, len(ids))
		for i, id := range ids {
			named[i] = id.String()
		}
		return named
	}
	listed, truncated := r.plan.FirstChanges(maxRejudgeAuditPairs)
	pairs := make([]map[string]any, len(listed))
	for i, c := range listed {
		pairs[i] = map[string]any{
			"registration_id": c.RegistrationID.String(),
			"question_id":     c.QuestionID.String(),
			"points":          map[string]any{"from": c.PointsBefore, "to": c.PointsAfter},
			"correct":         map[string]any{"from": c.CorrectBefore, "to": c.CorrectAfter},
		}
	}
	payload := map[string]any{
		"scope": map[string]any{
			"registrations": axis(r.asked.AllRegistrations, r.asked.Registrations),
			"questions":     axis(r.asked.AllQuestions, r.asked.Questions),
		},
		"pairs_examined": r.plan.PairsExamined,
		"pairs_changed":  len(r.plan.Changes),
		"gainers":        r.plan.Gainers,
		"losers":         r.plan.Losers,
		"reopened":       r.plan.Reopened,
		"net_points":     r.plan.NetPoints,
		"pairs":          pairs,
	}
	if truncated {
		payload["truncated"] = true
	}
	return payload
}
