package contests

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/google/uuid"
)

// Question kinds.
const (
	// KindText expects free text typed by the participant.
	KindText = "text"
	// KindChoice expects one of the question's own choice identifiers.
	KindChoice = "choice"
	// KindFinal is the verdict: who did it.
	KindFinal = "final"
)

// How a submitted answer is compared with a reference one.
const (
	MatchExact   = "exact"
	MatchExactCI = "exact_ci"
	MatchRegex   = "regex"
)

// maxChoices bounds a choice question's options (CLAUDE.md rule 2).
const maxChoices = 50

// maxAnswers bounds a question's reference answers, which are spelling
// variants: grading and the publish gate compare with every one of them.
const maxAnswers = 50

// Bounds on a question's authored text (CLAUDE.md rule 2), in characters.
const (
	MaxQuestionTitleRunes = 200
	maxQuestionBodyRunes  = 20_000
	maxChoiceLabelRunes   = 1_000
)

// MaxPenaltyPct bounds questions.penalty_pct, a percentage (CLAUDE.md rule 2).
const MaxPenaltyPct = 100

// maxPoints bounds questions.points, an int4 column. It keeps points_awarded
// inside int4, but not penalty times attempts, which postgres.Submissions
// computes in bigint for that reason.
const maxPoints = 10_000_000

// Errors about questions and their answers.
var (
	ErrQuestionNotFound = errors.New("question not found")
	ErrInvalidQuestion  = errors.New("question is not valid")
	ErrInvalidAnswer    = errors.New("reference answer is not valid")
	// ErrAnswerPatternTooComplex refuses a pattern whose compiled program is
	// longer than maxAnswerPatternInsts or which takes longer than
	// maxAnswerPatternCompile to compile.
	ErrAnswerPatternTooComplex = errors.New("reference answer pattern is too complex")
	// ErrNoReferenceAnswer refuses to leave a question with no reference
	// answer once its contest has started, when no gate would catch it.
	ErrNoReferenceAnswer = fmt.Errorf("%w: a started contest's question keeps at least one", ErrInvalidAnswer)
)

// Question is one thing a contest asks.
type Question struct {
	ID        uuid.UUID
	ContestID uuid.UUID
	// Ord is the display position within the contest.
	Ord    int
	Kind   string
	Points int
	// MaxAttempts is nil when the participant may keep trying.
	MaxAttempts *int
	// PenaltyPct is the percent of Points a wrong attempt costs (§6.1.1),
	// 0..100. It is applied when answering and never recomputed.
	PenaltyPct int
	// IsVisible decides whether a participant is given the question at all.
	// A hidden question keeps its points and reference answers and staff see
	// it, but the participant's list leaves it out, identifier included
	// (Reader, §6.1).
	IsVisible bool
	// IsBonus makes Points a bonus (§6.1.1); points scoring only.
	IsBonus bool
	// ChoiceIDs are the language-independent option identifiers a
	// submission carries, never a label.
	ChoiceIDs []string
	// Texts hold the authored question per language code.
	Texts map[string]QuestionText
	// Answers are the reference answers. They never reach a participant.
	Answers []Answer
}

// QuestionText is a question as authored in one language.
type QuestionText struct {
	// Title is one line of plain text; empty when the question has none, and
	// then the body is what a participant reads first.
	Title  string
	BodyMD string
	// Choices maps a choice identifier to its label in this language.
	Choices map[string]string
}

// Answer is one accepted response to a question. Several per question is how
// spelling variants are handled, such as a name transliterated in a
// translated story.
type Answer struct {
	ID         uuid.UUID
	QuestionID uuid.UUID
	MatchKind  string
	Value      string
}

// Validate checks a question's own fields.
func (q Question) Validate() error {
	if !slices.Contains([]string{KindText, KindChoice, KindFinal}, q.Kind) {
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidQuestion, q.Kind)
	}
	if q.Points < 0 || q.Points > maxPoints {
		return fmt.Errorf("%w: points must be between 0 and %d", ErrInvalidQuestion, maxPoints)
	}
	// "Unlimited" is nil; zero would be a question nobody can answer.
	if q.MaxAttempts != nil && *q.MaxAttempts <= 0 {
		return fmt.Errorf("%w: the attempt limit must be positive", ErrInvalidQuestion)
	}
	if q.PenaltyPct < 0 || q.PenaltyPct > MaxPenaltyPct {
		return fmt.Errorf("%w: penalty_pct must be between 0 and %d", ErrInvalidQuestion, MaxPenaltyPct)
	}
	return q.validateChoices()
}

// validateChoices enforces what a set of options must satisfy to be gradable.
func (q Question) validateChoices() error {
	if q.Kind != KindChoice {
		if len(q.ChoiceIDs) > 0 {
			return fmt.Errorf("%w: only a choice question has options", ErrInvalidQuestion)
		}
		return nil
	}

	if len(q.ChoiceIDs) < 2 {
		return fmt.Errorf("%w: a choice question needs at least two options", ErrInvalidQuestion)
	}
	if len(q.ChoiceIDs) > maxChoices {
		return fmt.Errorf("%w: at most %d options", ErrInvalidQuestion, maxChoices)
	}

	seen := make(map[string]struct{}, len(q.ChoiceIDs))
	for _, id := range q.ChoiceIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%w: an option identifier must not be empty", ErrInvalidQuestion)
		}
		// A participant submits the identifier as their answer.
		if utf8.RuneCountInString(id) > maxAnswerRunes {
			return fmt.Errorf("%w: an option identifier is at most %d characters", ErrInvalidQuestion, maxAnswerRunes)
		}
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("%w: option %q listed twice", ErrInvalidQuestion, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// Validate checks the bounds on a question's wording in one language.
func (t QuestionText) Validate() error {
	if utf8.RuneCountInString(t.Title) > MaxQuestionTitleRunes {
		return fmt.Errorf("%w: a question title is at most %d characters", ErrInvalidQuestion, MaxQuestionTitleRunes)
	}
	if strings.ContainsAny(t.Title, "\r\n") {
		return fmt.Errorf("%w: a question title is one line", ErrInvalidQuestion)
	}
	if utf8.RuneCountInString(t.BodyMD) > maxQuestionBodyRunes {
		return fmt.Errorf("%w: a question is at most %d characters", ErrInvalidQuestion, maxQuestionBodyRunes)
	}
	if len(t.Choices) > maxChoices {
		return fmt.Errorf("%w: at most %d option labels", ErrInvalidQuestion, maxChoices)
	}
	for id, label := range t.Choices {
		if utf8.RuneCountInString(id) > maxAnswerRunes {
			return fmt.Errorf("%w: an option identifier is at most %d characters", ErrInvalidQuestion, maxAnswerRunes)
		}
		if utf8.RuneCountInString(label) > maxChoiceLabelRunes {
			return fmt.Errorf("%w: an option label is at most %d characters", ErrInvalidQuestion, maxChoiceLabelRunes)
		}
	}
	return nil
}

// HasChoice reports whether id is one of the question's options.
func (q Question) HasChoice(id string) bool {
	return slices.Contains(q.ChoiceIDs, id)
}

// CorrectChoices counts the options that grade as correct, each at most once,
// using the same test Submit grades with.
func (q Question) CorrectChoices() int {
	matches := q.compiled(nil).test
	n := 0
	for _, id := range q.ChoiceIDs {
		if matches(id) {
			n++
		}
	}
	return n
}

// Validate checks a reference answer. A pattern is compiled here, at
// authoring time, so it cannot break grading during a running contest, and
// what it costs to compile and to match is bounded (checkAnswerPatternCost).
func (a Answer) Validate() error {
	if strings.TrimSpace(a.Value) == "" {
		return fmt.Errorf("%w: the value must not be empty", ErrInvalidAnswer)
	}
	// The same bound a submitted answer carries (CLAUDE.md rule 2).
	if utf8.RuneCountInString(a.Value) > maxAnswerRunes {
		return fmt.Errorf("%w: at most %d characters", ErrInvalidAnswer, maxAnswerRunes)
	}
	if !slices.Contains([]string{MatchExact, MatchExactCI, MatchRegex}, a.MatchKind) {
		return fmt.Errorf("%w: unknown match kind %q", ErrInvalidAnswer, a.MatchKind)
	}
	if a.MatchKind == MatchRegex {
		return checkAnswerPatternCost(a.Value, time.Now)
	}
	return nil
}

// validateAnswers checks what a set of reference answers must satisfy
// whatever question it belongs to: the count and each answer on its own.
// checkAnswersNameOptions holds them to the question.
func validateAnswers(answers []Answer) error {
	if len(answers) > maxAnswers {
		return fmt.Errorf("%w: at most %d answers", ErrInvalidAnswer, maxAnswers)
	}
	for _, a := range answers {
		if err := a.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// checkAnswersNameOptions refuses an answer to a choice question that is not
// one of its options, which nobody could submit.
func checkAnswersNameOptions(q Question, answers []Answer) error {
	if q.Kind != KindChoice {
		return nil
	}
	for _, a := range answers {
		if !q.HasChoice(a.Value) {
			return fmt.Errorf("%w: %q is not one of the question's options", ErrInvalidAnswer, a.Value)
		}
	}
	return nil
}

// QuestionRepository stores questions, their authored text and their reference
// answers. Every read is a staff read carrying the answers; participants go
// through VisibleQuestionRepository, a separate query that never selects them.
type QuestionRepository interface {
	// List returns the contest's questions in display order, with their text
	// and reference answers.
	List(ctx context.Context, contestID uuid.UUID) ([]Question, error)
	// ByID returns one question, or ErrQuestionNotFound.
	ByID(ctx context.Context, questionID uuid.UUID) (Question, error)
	// Create appends a question, assigning it the next free position.
	Create(ctx context.Context, q Question) (Question, error)
	// Update saves a question's own fields.
	Update(ctx context.Context, q Question) error
	// Delete removes a question and closes the gap in the ordering.
	Delete(ctx context.Context, questionID uuid.UUID) error
	// Reorder sets the display order to exactly this sequence, which must name
	// every question of the contest.
	Reorder(ctx context.Context, contestID uuid.UUID, ordered []uuid.UUID) error
	// ReplaceTexts sets the question's authored text to exactly these
	// languages.
	ReplaceTexts(ctx context.Context, questionID uuid.UUID, texts map[string]QuestionText) error
	// ReplaceAnswers sets the reference answers to exactly these.
	ReplaceAnswers(ctx context.Context, questionID uuid.UUID, answers []Answer) error
}

// QuestionCommand describes a question to create.
type QuestionCommand struct {
	ActorID     uuid.UUID
	ContestID   uuid.UUID
	Kind        string
	Points      int
	MaxAttempts *int
	// PenaltyPct is nil for no penalty; zero means the same.
	PenaltyPct *int
	// IsVisible is nil for visible: hiding a question must be stated.
	IsVisible *bool
	// IsBonus is nil for not a bonus.
	IsBonus   *bool
	ChoiceIDs []string
	// Texts, when given, are the question's authored text.
	Texts map[string]QuestionText
	// Guard is BeginContentEdit's: nil expects nothing.
	Guard *VersionGuard
}

// Questions returns the contest's questions in display order.
func (s *Service) Questions(ctx context.Context, contestID uuid.UUID) ([]Question, error) {
	return s.questions.List(ctx, contestID)
}

// Question returns one question of a contest.
func (s *Service) Question(ctx context.Context, contestID, questionID uuid.UUID) (Question, error) {
	return s.questionOf(ctx, contestID, questionID)
}

// questionOf loads a question and proves it belongs to the contest, since
// permission is granted per contest. Another contest's question is "not
// found", not "forbidden", so its existence is not disclosed.
func (s *Service) questionOf(ctx context.Context, contestID, questionID uuid.UUID) (Question, error) {
	q, err := s.questions.ByID(ctx, questionID)
	if err != nil {
		return Question{}, err
	}
	if q.ContestID != contestID {
		return Question{}, ErrQuestionNotFound
	}
	return q, nil
}

// AddQuestion appends a question to a contest.
func (s *Service) AddQuestion(ctx context.Context, cmd QuestionCommand) (Question, error) {
	var created Question
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		c, err := BeginContentEdit(ctx, s.contests, cmd.ContestID, cmd.Guard)
		if err != nil {
			return err
		}

		q := Question{
			ContestID:   c.ID,
			Kind:        orDefault(cmd.Kind, KindText),
			Points:      cmd.Points,
			MaxAttempts: cmd.MaxAttempts,
			IsVisible:   cmd.IsVisible == nil || *cmd.IsVisible,
			ChoiceIDs:   cmd.ChoiceIDs,
		}
		if cmd.PenaltyPct != nil {
			q.PenaltyPct = *cmd.PenaltyPct
		}
		if cmd.IsBonus != nil {
			q.IsBonus = *cmd.IsBonus
		}
		if err := q.Validate(); err != nil {
			return err
		}
		if err := checkBonus(c, q); err != nil {
			return err
		}
		if err := s.checkTexts(ctx, cmd.Texts); err != nil {
			return err
		}
		existing, err := s.questions.List(ctx, c.ID)
		if err != nil {
			return err
		}
		if len(existing) >= MaxPackageQuestions {
			return fmt.Errorf("%w: at most %d questions", ErrInvalidQuestion, MaxPackageQuestions)
		}

		if created, err = s.questions.Create(ctx, q); err != nil {
			return err
		}
		if len(cmd.Texts) > 0 {
			if err := s.questions.ReplaceTexts(ctx, created.ID, cmd.Texts); err != nil {
				return err
			}
			created.Texts = cmd.Texts
		}
		return s.record(ctx, cmd.ActorID, audit.ActionQuestionCreate, c.ID, map[string]any{
			"question_id": created.ID.String(),
			"kind":        created.Kind,
		})
	})
	if err != nil {
		return Question{}, err
	}
	return created, nil
}

// SaveQuestionCommand is a question as its author edits it: its own fields,
// its wording in every language and its reference answers, together.
type SaveQuestionCommand struct {
	ActorID     uuid.UUID
	ContestID   uuid.UUID
	QuestionID  uuid.UUID
	Kind        string
	Points      int
	MaxAttempts *int
	// PenaltyPct is nil to leave the stored penalty alone, as IsBonus is
	// for the bonus flag.
	PenaltyPct *int
	IsVisible  *bool
	IsBonus    *bool
	ChoiceIDs  []string
	Texts      map[string]QuestionText
	Answers    []Answer
	// Guard is BeginContentEdit's: nil expects nothing.
	Guard *VersionGuard
}

// SaveQuestion replaces a question whole: fields, texts and answers are
// validated together and written in one transaction. Only this way can a
// change that touches both, such as turning a text question into a choice
// one, check the new answers against the new question.
func (s *Service) SaveQuestion(ctx context.Context, cmd SaveQuestionCommand) (Question, error) {
	// Before the lock, as in SaveAnswers.
	if err := validateAnswers(cmd.Answers); err != nil {
		return Question{}, err
	}
	var updated Question
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		c, err := BeginContentEdit(ctx, s.contests, cmd.ContestID, cmd.Guard)
		if err != nil {
			return err
		}
		current, err := s.questionOf(ctx, cmd.ContestID, cmd.QuestionID)
		if err != nil {
			return err
		}

		updated = current
		updated.Kind = orDefault(cmd.Kind, current.Kind)
		updated.Points = cmd.Points
		updated.MaxAttempts = cmd.MaxAttempts
		if cmd.PenaltyPct != nil {
			updated.PenaltyPct = *cmd.PenaltyPct
		}
		updated.ChoiceIDs = cmd.ChoiceIDs
		if cmd.IsVisible != nil {
			updated.IsVisible = *cmd.IsVisible
		}
		if cmd.IsBonus != nil {
			updated.IsBonus = *cmd.IsBonus
		}

		if err := updated.Validate(); err != nil {
			return err
		}
		if err := checkBonus(c, updated); err != nil {
			return err
		}
		if err := checkAnswersNameOptions(updated, cmd.Answers); err != nil {
			return err
		}
		if err := s.checkTexts(ctx, cmd.Texts); err != nil {
			return err
		}

		payload := audit.Between(current.auditFields(), updated.auditFields()).Payload()
		payload["question_id"] = updated.ID.String()
		if len(cmd.Texts) > 0 {
			payload["languages"] = textLanguages(cmd.Texts)
		}
		answersMoved := !sameAnswers(current.Answers, cmd.Answers)

		if err := s.questions.Update(ctx, updated); err != nil {
			return err
		}
		if cmd.Texts != nil {
			if err := s.questions.ReplaceTexts(ctx, updated.ID, cmd.Texts); err != nil {
				return err
			}
		}
		if answersMoved {
			if err := s.questions.ReplaceAnswers(ctx, updated.ID, cmd.Answers); err != nil {
				return err
			}
		}
		// Read back, as SaveAnswers does, so the answer is what the next read
		// returns: the answers in stored order, with their identifiers.
		if updated, err = s.questions.ByID(ctx, updated.ID); err != nil {
			return err
		}

		if err := s.record(ctx, cmd.ActorID, audit.ActionQuestionUpdate, cmd.ContestID, payload); err != nil {
			return err
		}
		if !answersMoved {
			return nil
		}
		return s.recordAnswersChange(ctx, cmd.ActorID, updated)
	})
	if err != nil {
		return Question{}, err
	}
	return updated, nil
}

// recordAnswersChange records that q's reference answers became q.Answers: a
// separate entry so answer changes can be filtered by action (§9), carrying
// only their count, never the values (§9.2).
func (s *Service) recordAnswersChange(ctx context.Context, actorID uuid.UUID, q Question) error {
	return s.record(ctx, actorID, audit.ActionAnswersChange, q.ContestID, map[string]any{
		"question_id": q.ID.String(),
		"count":       len(q.Answers),
	})
}

// SaveAnswersCommand corrects a question's reference answers and nothing else.
type SaveAnswersCommand struct {
	ActorID    uuid.UUID
	ContestID  uuid.UUID
	QuestionID uuid.UUID
	Answers    []Answer
	// Guard is BeginContentEdit's: nil expects nothing.
	Guard *VersionGuard
}

// SavedAnswers is the question SaveAnswers left.
type SavedAnswers struct {
	Question Question
	// ChoiceCapExceeded reports a choice question whose attempt limit, under
	// the answers as saved, no longer stops a participant trying every option
	// (ProblemChoiceNeedsAttemptLimit). It is a warning, not a refusal: the
	// limit is locked from the start, so refusing would refuse the very
	// correction.
	ChoiceCapExceeded bool
}

// SaveAnswers replaces a question's reference answers, which stay correctable
// while the contest runs and once it has finished (Contest.AnswersEditable),
// so that a rejudge can regrade what was answered under the wrong ones. The
// rest of the question stays locked with the content from the start: its kind
// and options among it, so an answer still names one of the options and the
// grader needs no not-an-option guard of its own. Options made editable after
// the start would move that guard into the grader.
//
// It is BeginContentEdit under the wider predicate: it takes the contest row
// lock and moves the version, so a rejudge previewed before it is refused at
// its apply, and every verdict an apply trusts is of one answer list. Answers
// equal to those stored, in any order, write and record nothing, the version
// included. Once the contest has started the list may not be empty
// (ErrNoReferenceAnswer).
//
// An answer whose transaction read the question before the save committed is
// graded by the list it read, and a rejudge applied after the save regrades
// it, with one exception: its registration's first answer in the rejudge's
// scope, committed after the rejudge locked the registrations it found
// (RejudgeStore.LockRegistrations). A second rejudge regrades that one.
func (s *Service) SaveAnswers(ctx context.Context, cmd SaveAnswersCommand) (SavedAnswers, error) {
	// Before the lock: a pattern's check is the costly step, and it needs no
	// row.
	if err := validateAnswers(cmd.Answers); err != nil {
		return SavedAnswers{}, err
	}
	var (
		locked   Contest
		question Question
	)
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		c, err := lockForEdit(ctx, s.contests, cmd.ContestID, cmd.Guard, Contest.AnswersEditable)
		if err != nil {
			return err
		}
		q, err := s.questionOf(ctx, cmd.ContestID, cmd.QuestionID)
		if err != nil {
			return err
		}
		// Before the start the publish gate refuses a question with none.
		if len(cmd.Answers) == 0 && !c.ContentEditable() {
			return ErrNoReferenceAnswer
		}
		if err := checkAnswersNameOptions(q, cmd.Answers); err != nil {
			return err
		}

		locked = c
		if sameAnswers(q.Answers, cmd.Answers) {
			cmd.Guard.stored(c)
			question = q
			return nil
		}
		if _, err := markContentChanged(ctx, s.contests, c, cmd.Guard); err != nil {
			return err
		}
		if err := s.questions.ReplaceAnswers(ctx, q.ID, cmd.Answers); err != nil {
			return err
		}
		// Read back, so the answer is what the next read returns: the answers
		// in stored order, with their identifiers.
		if question, err = s.questions.ByID(ctx, q.ID); err != nil {
			return err
		}
		return s.recordAnswersChange(ctx, cmd.ActorID, question)
	})
	if err != nil {
		return SavedAnswers{}, err
	}
	// After the commit: counting the options the answers accept grades every
	// option against every answer, which nothing need wait for.
	return SavedAnswers{Question: question, ChoiceCapExceeded: choiceCapExceeded(locked, question)}, nil
}

// sameAnswers reports whether two sets of reference answers hold the same
// answers, in any order: they are stored without one (a read lists them by
// value, in the database's collation), so a set saved back in another order
// changes nothing.
func sameAnswers(before, after []Answer) bool {
	if len(before) != len(after) {
		return false
	}
	byValue := func(a, b Answer) int {
		return cmp.Or(strings.Compare(a.Value, b.Value), strings.Compare(a.MatchKind, b.MatchKind))
	}
	before, after = slices.Clone(before), slices.Clone(after)
	slices.SortFunc(before, byValue)
	slices.SortFunc(after, byValue)
	for i := range before {
		if byValue(before[i], after[i]) != 0 {
			return false
		}
	}
	return true
}

// DeleteQuestion removes a question from a contest.
func (s *Service) DeleteQuestion(ctx context.Context, actorID, contestID uuid.UUID, guard *VersionGuard, questionID uuid.UUID) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if _, err := BeginContentEdit(ctx, s.contests, contestID, guard); err != nil {
			return err
		}
		if _, err := s.questionOf(ctx, contestID, questionID); err != nil {
			return err
		}
		if err := s.questions.Delete(ctx, questionID); err != nil {
			return err
		}
		return s.record(ctx, actorID, audit.ActionQuestionDelete, contestID, map[string]any{
			"question_id": questionID.String(),
		})
	})
}

// ReorderQuestions sets the display order. The list must name every question
// exactly once, or positions would be duplicated or missing.
func (s *Service) ReorderQuestions(ctx context.Context, actorID, contestID uuid.UUID, guard *VersionGuard, ordered []uuid.UUID) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if _, err := BeginContentEdit(ctx, s.contests, contestID, guard); err != nil {
			return err
		}
		existing, err := s.questions.List(ctx, contestID)
		if err != nil {
			return err
		}
		if err := checkCompleteOrder(existing, ordered); err != nil {
			return err
		}
		if err := s.questions.Reorder(ctx, contestID, ordered); err != nil {
			return err
		}
		return s.record(ctx, actorID, audit.ActionQuestionReorder, contestID, nil)
	})
}

// checkCompleteOrder reports an ordering that is not a permutation of the
// contest's questions.
func checkCompleteOrder(existing []Question, ordered []uuid.UUID) error {
	if len(ordered) != len(existing) {
		return fmt.Errorf("%w: the order must name all %d questions, got %d",
			ErrInvalidQuestion, len(existing), len(ordered))
	}

	known := make(map[uuid.UUID]struct{}, len(existing))
	for _, q := range existing {
		known[q.ID] = struct{}{}
	}
	seen := make(map[uuid.UUID]struct{}, len(ordered))
	for _, id := range ordered {
		if _, ok := known[id]; !ok {
			return fmt.Errorf("%w: %s does not belong to this contest", ErrQuestionNotFound, id)
		}
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("%w: %s listed twice", ErrInvalidQuestion, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// checkTexts checks every language's wording, then that each language is
// offered.
func (s *Service) checkTexts(ctx context.Context, texts map[string]QuestionText) error {
	for _, t := range texts {
		if err := t.Validate(); err != nil {
			return err
		}
	}
	return s.checkLanguageCodes(ctx, textLanguages(texts))
}

// textLanguages lists the language codes a text map carries.
func textLanguages(texts map[string]QuestionText) []string {
	codes := make([]string, 0, len(texts))
	for code := range texts {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}

// auditFields is the part of a question that may be written to the audit
// trail: neither the wording nor the reference answers (§9.2).
func (q Question) auditFields() map[string]any {
	return map[string]any{
		"kind":         q.Kind,
		"points":       q.Points,
		"max_attempts": q.MaxAttempts,
		"penalty_pct":  q.PenaltyPct,
		"is_visible":   q.IsVisible,
		"is_bonus":     q.IsBonus,
		"choice_ids":   q.ChoiceIDs,
	}
}
