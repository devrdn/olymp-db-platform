package contests

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/google/uuid"
)

// Errors about submitting an answer (docs/ARCHITECTURE.md §6, §8).
var (
	// ErrAnswerTooLong is a value beyond maxAnswerRunes.
	ErrAnswerTooLong = errors.New("the answer is too long")
	// ErrQuestionClosed is a question this registration may no longer answer:
	// already answered correctly, or every attempt spent. It applies to hidden
	// questions too; "not shown" and "not answerable" are separate decisions
	// (§6.1). A late answer gets ErrDeadlinePassed (standing.go) instead.
	ErrQuestionClosed = errors.New("this question is closed")
	// ErrAttemptConflict is an attempt number another write took first,
	// refused by UNIQUE (registration_id, question_id, attempt_no). Submit
	// writes under the registration's lock, which leaves no such race; the
	// constraint stays as the defence of the numbering, and a conflict is an
	// invariant broken, answered as an internal error.
	ErrAttemptConflict = errors.New("lost the race for this attempt number")
	// ErrRegistrationBusy is a registration whose lock another writer held for
	// the whole bounded wait (RegistrationRepository.Lock). Nothing was
	// recorded; sending the answer again is the remedy.
	ErrRegistrationBusy = errors.New("the registration is busy")
	// ErrQuestionNotOpen is a question not reachable yet: progression is
	// sequential (§6.1.1), an earlier question is not closed and the
	// participant never reached this one. The server enforces this; hiding
	// the question in the UI does not stop a direct request.
	ErrQuestionNotOpen = errors.New("this question has not opened yet")
	// ErrNotAChoice is a value for a choice question that is not exactly one
	// of its option identifiers. Grading free text would let a string matching
	// several options (an unanchored pattern) solve the question without
	// choosing. Refused before grading and any write, so it costs no attempt.
	ErrNotAChoice = errors.New("the answer is not one of the question's options")
)

// maxAnswerRunes bounds a submitted answer (CLAUDE.md rule 2). Reference
// answers are a phrase at most, and the value is stored unbounded in
// submissions.value on every attempt.
const maxAnswerRunes = 1000

// Submission is one participant's answer, as recorded.
type Submission struct {
	ID             uuid.UUID
	RegistrationID uuid.UUID
	QuestionID     uuid.UUID
	AttemptNo      int
	Value          string
	IsCorrect      bool
	PointsAwarded  int
	SubmittedAt    time.Time
	// AfterSolve marks an attempt a rejudge found to follow the one that
	// solved the question: it is neither correct nor wrong. Insert never
	// sets it.
	AfterSolve bool
}

// SubmissionRequest is what Insert needs to write one row. MaxAttempts is the
// question's current setting, read so the write can enforce it atomically; it
// is not on Submission because a submission must not remember a limit that can
// change later.
type SubmissionRequest struct {
	RegistrationID uuid.UUID
	QuestionID     uuid.UUID
	Value          string
	IsCorrect      bool
	// Points is the question's face value. Insert computes points_awarded
	// from it (minus PenaltyPerAttempt per committed attempt, floored at zero,
	// §6.1.1) from the same count that assigns the attempt number, so the two
	// cannot disagree.
	Points int
	// PenaltyPerAttempt is the points each committed wrong attempt costs,
	// computed by submitOnce from the question it reads under the lock (zero
	// when the scoring mode ignores it).
	PenaltyPerAttempt int
	// Deadline is the participant's deadline plus grace (Gate.closesAt).
	// Insert refuses at or after it, checked against its own clock in the
	// statement that writes submitted_at, so clock, deadline and row cannot
	// disagree (§8).
	Deadline time.Time
	// MaxAttempts is nil for a question with no cap.
	MaxAttempts *int
}

// SubmissionRepository records participants' answers. It has one operation on
// purpose: a count-then-insert or a separate clock read would reopen the race
// and the staleness Insert's single statement closes.
type SubmissionRepository interface {
	// Insert writes one submission, computing its attempt number from the
	// committed history and checking req.Deadline against its own clock, in
	// the same statement. If the question is already answered correctly, every
	// attempt is spent against req.MaxAttempts, or the clock has reached
	// req.Deadline, nothing is inserted and ErrQuestionClosed or
	// ErrDeadlinePassed is returned (deadline first when both apply).
	//
	// The caller holds the registration's lock (RegistrationRepository.Lock),
	// so no other call computes the same attempt number; one that did would
	// get ErrAttemptConflict. When req.IsCorrect, points_awarded is req.Points
	// minus req.PenaltyPerAttempt per committed attempt, floored at zero, from
	// the same snapshot as the attempt number (§6.1.1).
	Insert(ctx context.Context, req SubmissionRequest) (Submission, error)
}

// SubmitCommand is a participant answering one question.
//
// Participant and Contest are already resolved by the caller (the answer route
// admits them through Gate.StandingOf). Submit asks the same gate again from
// Address because it is the method that writes and may be reached without the
// route's admission.
//
// Submit adds what the gate cannot answer: whether the question belongs to
// this contest, whether this registration may still answer it, and whether the
// deadline has passed by the database's clock at the moment of the write (§8).
type SubmitCommand struct {
	Participant Participant
	Contest     Contest
	QuestionID  uuid.UUID
	Value       string
	// Address is where the answer came from. The zero value is refused by a
	// restricted contest (Contest.AllowsAddress).
	Address netip.Addr
}

// SubmitOutcome is what Submit hands back; never a reference answer.
// AttemptsRemaining and Closed use the same functions as the read side
// (participant_view.go), so both describe "closed" identically.
type SubmitOutcome struct {
	Correct           bool
	PointsAwarded     int
	AttemptsRemaining *int
	Closed            bool
}

// Submit records one participant's answer to one question, grades it and, if
// it is worth anything, updates their score.
//
// The refusals that cost no attempt (unknown question, not open, not a
// choice) are decided from a first read of the question. The grading is not:
// submitOnce locks the registration, reads the question again and grades by
// the answers it finds then, so a rejudge that committed while this answer
// waited is the list it is graded by. The points a correct answer earns
// depend on how many wrong attempts already landed (§6.1.1), so Insert
// computes them atomically along with the attempt number.
func (s *Service) Submit(ctx context.Context, cmd SubmitCommand) (SubmitOutcome, error) {
	// Gate first: a refused participant learns nothing about which questions
	// exist, and nothing is started.
	if err := s.gate.StandingOf(cmd.Contest, cmd.Participant, s.now(), cmd.Address).Refusal(); err != nil {
		return SubmitOutcome{}, err
	}
	if utf8.RuneCountInString(cmd.Value) > maxAnswerRunes {
		return SubmitOutcome{}, fmt.Errorf("%w: at most %d characters", ErrAnswerTooLong, maxAnswerRunes)
	}

	q, err := s.questionOf(ctx, cmd.Contest.ID, cmd.QuestionID)
	if err != nil {
		return SubmitOutcome{}, err
	}
	// A hidden question is graded like a visible one: ByID never filters on
	// IsVisible, and "not shown" is not "not answerable" (§6.1).

	// §6.1.1: in a sequential contest, the question must be open to the participant.
	if cmd.Contest.SequentialActive() {
		open, err := questionOpen(ctx, s.sequence, cmd.Contest.ID, cmd.Participant.ID, q.Ord)
		if err != nil {
			return SubmitOutcome{}, fmt.Errorf("check whether question %s has opened: %w", q.ID, err)
		}
		if !open {
			return SubmitOutcome{}, ErrQuestionNotOpen
		}
	}

	// Refused before the clock starts and before any write, so it costs no
	// attempt; the rate budget was already spent (CLAUDE.md rule 13).
	if q.Kind == KindChoice && !q.HasChoice(cmd.Value) {
		return SubmitOutcome{}, ErrNotAChoice
	}

	participant, err := s.recordStart(ctx, cmd.Contest, cmd.Participant, cmd.Address)
	if err != nil {
		return SubmitOutcome{}, err
	}

	// The write refuses at the same instant as the gate (Gate.closesAt).
	//
	// A Start that reported success but left the clock pending has no
	// deadline; fail closed rather than let them start forever.
	deadline, ok := Deadline(cmd.Contest, participant)
	if !ok {
		return SubmitOutcome{}, ErrContestNotRunning
	}
	writeDeadline := s.gate.closesAt(deadline)

	result, q, err := s.submitOnce(ctx, cmd, participant.ID, writeDeadline)
	if err != nil {
		return SubmitOutcome{}, err
	}

	return SubmitOutcome{
		Correct:           result.IsCorrect,
		PointsAwarded:     result.PointsAwarded,
		AttemptsRemaining: attemptsRemaining(q.MaxAttempts, result.AttemptNo),
		Closed:            isClosed(q.MaxAttempts, AttemptStats{Attempts: result.AttemptNo, Correct: result.IsCorrect}),
	}, nil
}

// recordStart records a participant's start on their first answer, under
// either timing, through the registration's Start, which sets started_at and
// active only once (§8); under individual timing that starts their clock. It
// then asks the gate again about the participant Start returned: another
// request may have started them first and their time may be up, or they may
// have been disqualified since. Anyone already started is returned unchanged.
func (s *Service) recordStart(ctx context.Context, c Contest, p Participant, addr netip.Addr) (Participant, error) {
	if !p.AwaitsStart() {
		return p, nil
	}
	started, err := StartParticipant(ctx, s.uow, s.audit, s.registrations, p.ID, s.now())
	if err != nil {
		return Participant{}, fmt.Errorf("record the participant's start: %w", err)
	}
	if err := s.gate.StandingOf(c, started, s.now(), addr).Refusal(); err != nil {
		return Participant{}, err
	}
	return started, nil
}

// Starter records a participant's start, as RegistrationRepository.Start
// does.
type Starter interface {
	Start(ctx context.Context, registrationID uuid.UUID, now time.Time) (p Participant, recorded bool, err error)
}

// StartParticipant records the registration's start at now and, only when
// this call is the one that recorded it, the participant's participant.start
// entry, in one unit of work (CLAUDE.md rule 6). Every path that starts a
// participant goes through it, so each participant gets exactly one entry.
func StartParticipant(ctx context.Context, uow storage.UnitOfWork, recorder *audit.Recorder, store Starter,
	registrationID uuid.UUID, now time.Time) (Participant, error) {
	var started Participant
	err := uow.Do(ctx, func(ctx context.Context) error {
		var recorded bool
		var err error
		if started, recorded, err = store.Start(ctx, registrationID, now); err != nil || !recorded {
			return err
		}
		actor := started.UserID
		return recorder.Record(ctx, audit.Entry{
			ActorID:  &actor,
			Action:   audit.ActionParticipantStart,
			Entity:   "contest",
			EntityID: started.ContestID.String(),
		})
	})
	return started, err
}

// penaltyAmount is the points one wrong attempt costs (§6.1.1): q.PenaltyPct
// of q.Points, floored, or zero when the result is not points or q is a bonus.
// The organiser's percentage is kept, unapplied, in case either changes back.
func penaltyAmount(q Question, c Contest) int {
	if c.Scoring == ScoringWinner || c.Scoring == ScoringICPC || q.IsBonus {
		return 0
	}
	return q.Points * q.PenaltyPct / 100
}

// awardablePoints is the face value Insert computes points_awarded from:
// q.Points, except under ICPC, where questions carry no points and every
// submission writes zero, and for a bonus, whose points are what it can take
// off the penalty and are counted where the total is (RefreshScores). The
// configured points are kept, unapplied, in case the scoring mode changes back.
func awardablePoints(q Question, c Contest) int {
	if c.Scoring == ScoringICPC || q.IsBonus {
		return 0
	}
	return q.Points
}

// AwardedPoints is what a correct answer is worth after earlier attempts
// already made: face less penalty for each of them, never less than nothing
// (§6.1.1). SubmissionRepository.Insert computes the same in its statement
// when the answer is made; a rejudge computes it here.
func AwardedPoints(face, penalty, earlier int) int {
	return max(0, face-penalty*earlier)
}

// bonusCredit is how many penalty points a correct answer to q may remove:
// its points if it is a bonus in a points contest, else none.
func bonusCredit(q Question, c Contest) int {
	if !q.IsBonus || !c.ScoresPoints() {
		return 0
	}
	return q.Points
}

// submitOnce grades and writes one attempt in one transaction: it locks the
// registration, reads the question again, grades by the answers that read
// holds, inserts the row and, for an answer that scores, recounts the total.
// Insert's single statement does the deadline check, attempt number and
// penalty (§8, §6.1.1). It returns the question as read under the lock, for
// the outcome's attempt limits.
//
// The lock is what a rejudge takes on every registration with an answer in
// its scope, so an answer of such a registration is written either before the
// rejudge, and the rejudge regrades it, or after, and it is graded by the new
// answers. A registration's first answer in scope is not waited for: it keeps
// the grade of the answers read here, which are the new ones unless they were
// edited after this read and the rejudge locked before this commit.
func (s *Service) submitOnce(ctx context.Context, cmd SubmitCommand, registrationID uuid.UUID, deadline time.Time) (Submission, Question, error) {
	var (
		result Submission
		q      Question
	)
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.registrations.Lock(ctx, registrationID); err != nil {
			return err
		}
		var err error
		if q, err = s.questionOf(ctx, cmd.Contest.ID, cmd.QuestionID); err != nil {
			return err
		}
		correct := s.grader(ctx, q)(cmd.Value)
		points := awardablePoints(q, cmd.Contest)
		result, err = s.submissions.Insert(ctx, SubmissionRequest{
			RegistrationID:    registrationID,
			QuestionID:        q.ID,
			Value:             cmd.Value,
			IsCorrect:         correct,
			Points:            points,
			PenaltyPerAttempt: penaltyAmount(q, cmd.Contest),
			Deadline:          deadline,
			MaxAttempts:       q.MaxAttempts,
		})
		if err != nil {
			return err
		}
		if !correct || (points == 0 && bonusCredit(q, cmd.Contest) == 0) {
			return nil
		}
		// Refreshed even when the penalty consumed the face value: the penalty
		// points it adds may be what a solved bonus was waiting to remove.
		return s.registrations.RefreshScores(ctx, []uuid.UUID{registrationID})
	})
	return result, q, err
}

// answerMatcher is one reference answer as a test of a value, by its
// match_kind (§6), with its pattern compiled once.
//
// A pattern is anchored to the whole answer (compileAnswerPattern), so it is
// matched against the value with only the ends trimmed; otherwise a stray
// space or pasted newline would decide right and wrong. Go's regexp is RE2,
// linear in the value, which maxAnswerRunes bounds, but by a factor the
// pattern sets, which maxAnswerPatternInsts bounds when a pattern is saved:
// one stored before that bound can cost milliseconds a value. One answer
// being submitted pays that once, under its rate limit; a rejudge, which
// matches every stored answer, bounds its grading by time.
func answerMatcher(a Answer) (func(value string) bool, error) {
	switch a.MatchKind {
	case MatchExact:
		return func(value string) bool { return value == a.Value }, nil
	case MatchExactCI:
		return func(value string) bool { return strings.EqualFold(value, a.Value) }, nil
	case MatchRegex:
		re, _, err := compileAnswerPattern(a.Value, 0)
		if err != nil {
			return nil, err
		}
		return func(value string) bool { return re.MatchString(strings.TrimSpace(value)) }, nil
	default:
		// Answer.Validate refuses any other kind; treating an unknown one as
		// a match would score a row nobody validated.
		return func(string) bool { return false }, nil
	}
}

// grader is q's reference answers as one test of a value: whether it matches
// any of them; several rows per question cover spelling variants. An answer
// graded when it is made and a stored one a rejudge regrades both go through
// it. The patterns are compiled here, once for as many values as the caller
// has, and a caller keeps the grader no longer than one operation: the
// reference answers can change between two operations. An answer pays the
// compile each time, which maxAnswerPatternCompile bounds for each pattern
// saved since that bound.
//
// A pattern that fails to compile (Validate already rejects these) counts as
// no match rather than a 500 for everyone reaching the question. It is logged
// by identifier only, never the pattern, so a reference answer never reaches
// a log.
func (s *Service) grader(ctx context.Context, q Question) func(value string) bool {
	return q.answerTest(func(a Answer) {
		if s.log != nil {
			s.log.ErrorContext(ctx, "a reference answer's pattern does not compile",
				"question_id", q.ID, "answer_id", a.ID)
		}
	})
}

// answerTest is q's reference answers as one test of a value, each answer's
// matcher built once for every value tested. broken, when not nil, is told of
// an answer whose pattern does not compile, which then matches nothing.
func (q Question) answerTest(broken func(Answer)) func(value string) bool {
	matchers := make([]func(string) bool, 0, len(q.Answers))
	for _, a := range q.Answers {
		matches, err := answerMatcher(a)
		if err != nil {
			if broken != nil {
				broken(a)
			}
			continue
		}
		matchers = append(matchers, matches)
	}
	return func(value string) bool {
		for _, matches := range matchers {
			if matches(value) {
				return true
			}
		}
		return false
	}
}
