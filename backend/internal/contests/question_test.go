package contests_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/google/uuid"
)

func TestTextQuestionIsValid(t *testing.T) {
	q := contests.Question{Kind: contests.KindText, Points: 3}

	if err := q.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestQuestionRejectsAnUnknownKind(t *testing.T) {
	q := contests.Question{Kind: "essay"}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

func TestQuestionRejectsNegativePoints(t *testing.T) {
	q := contests.Question{Kind: contests.KindText, Points: -1}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

// Scoring multiplies the penalty in int4; an unbounded value makes a wrong
// attempt fail with "integer out of range".
func TestQuestionRejectsAnOverlargePointsValue(t *testing.T) {
	q := contests.Question{Kind: contests.KindText, Points: 10_000_001}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

func TestQuestionAcceptsPointsAtTheCeiling(t *testing.T) {
	q := contests.Question{Kind: contests.KindText, Points: 10_000_000}

	if err := q.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestQuestionRejectsAnAttemptLimitOfZero(t *testing.T) {
	// "Unlimited" is expressed by leaving it unset.
	zero := 0
	q := contests.Question{Kind: contests.KindText, MaxAttempts: &zero}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

func TestChoiceQuestionNeedsAtLeastTwoOptions(t *testing.T) {
	q := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a"}}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

func TestChoiceQuestionRejectsDuplicateOptionIdentifiers(t *testing.T) {
	// Duplicates make a submission ambiguous and the label map lossy.
	q := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", "a"}}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

func TestNonChoiceQuestionMustNotCarryOptions(t *testing.T) {
	q := contests.Question{Kind: contests.KindText, ChoiceIDs: []string{"a", "b"}}

	if err := q.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
	}
}

// A participant submits the identifier as an answer, which carries the same bound.
func TestChoiceQuestionBoundsItsOptionIdentifiers(t *testing.T) {
	atBound := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", strings.Repeat("b", 1000)}}
	if err := atBound.Validate(); err != nil {
		t.Errorf("Validate() at the bound = %v, want nil", err)
	}

	past := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", strings.Repeat("b", 1001)}}
	if err := past.Validate(); !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("Validate() past the bound = %v, want contests.ErrInvalidQuestion", err)
	}
}

func labels(n int) map[string]string {
	out := make(map[string]string, n)
	for i := range n {
		out[fmt.Sprint(i)] = "suspect"
	}
	return out
}

// CLAUDE.md rule 2, counted in characters so every language gets the same room.
func TestQuestionTextIsBounded(t *testing.T) {
	cases := []struct {
		name string
		text contests.QuestionText
		ok   bool
	}{
		{"body at the bound", contests.QuestionText{BodyMD: strings.Repeat("ж", 20_000)}, true},
		{"body past the bound", contests.QuestionText{BodyMD: strings.Repeat("ж", 20_001)}, false},
		{"label at the bound", contests.QuestionText{Choices: map[string]string{"a": strings.Repeat("ж", 1000)}}, true},
		{"label past the bound", contests.QuestionText{Choices: map[string]string{"a": strings.Repeat("ж", 1001)}}, false},
		{"label key at the bound", contests.QuestionText{Choices: map[string]string{strings.Repeat("ж", 1000): "suspect"}}, true},
		{"label key past the bound", contests.QuestionText{Choices: map[string]string{strings.Repeat("ж", 1001): "suspect"}}, false},
		{"as many labels as options", contests.QuestionText{Choices: labels(50)}, true},
		{"more labels than options", contests.QuestionText{Choices: labels(51)}, false},
		{"no title", contests.QuestionText{BodyMD: "Who did it?"}, true},
		{"title at the bound", contests.QuestionText{Title: strings.Repeat("ж", 200)}, true},
		{"title past the bound", contests.QuestionText{Title: strings.Repeat("ж", 201)}, false},
		{"title on two lines", contests.QuestionText{Title: "The weapon\nand the room"}, false},
		{"title with a carriage return", contests.QuestionText{Title: "The weapon\r"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.text.Validate()
			if tc.ok && err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
			if !tc.ok && !errors.Is(err, contests.ErrInvalidQuestion) {
				t.Errorf("Validate() = %v, want contests.ErrInvalidQuestion", err)
			}
		})
	}
}

func TestEveryPathThatWritesQuestionTextChecksItsBound(t *testing.T) {
	overlong := map[string]contests.QuestionText{"en": {BodyMD: strings.Repeat("a", 20_001)}}
	paths := map[string]func(*conteststest.Fixture, uuid.UUID, uuid.UUID) error{
		"AddQuestion": func(f *conteststest.Fixture, contestID, _ uuid.UUID) error {
			cmd := questionCmd(contestID)
			cmd.Texts = overlong
			_, err := f.Service.AddQuestion(context.Background(), cmd)
			return err
		},
		"SaveQuestion": func(f *conteststest.Fixture, contestID, questionID uuid.UUID) error {
			_, err := f.Service.SaveQuestion(context.Background(), contests.SaveQuestionCommand{
				ActorID: uuid.New(), ContestID: contestID, QuestionID: questionID,
				Kind: contests.KindText, Points: 5, Texts: overlong,
			})
			return err
		},
	}
	for name, write := range paths {
		t.Run(name, func(t *testing.T) {
			f := conteststest.NewFixture()
			c := f.SeedContest(contests.StatusDraft)
			q, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
			if err != nil {
				t.Fatalf("AddQuestion() = %v", err)
			}

			if err := write(f, c.ID, q.ID); !errors.Is(err, contests.ErrInvalidQuestion) {
				t.Errorf("%s() = %v, want ErrInvalidQuestion", name, err)
			}
		})
	}
}

func TestChoiceQuestionKnowsItsOwnOptions(t *testing.T) {
	q := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", "b"}}

	if !q.HasChoice("b") {
		t.Error("HasChoice(b) = false for a declared option, want true")
	}
	if q.HasChoice("c") {
		t.Error("HasChoice(c) = true for an undeclared option, want false")
	}
}

// Options are counted by the matcher grading uses.
func TestCorrectChoicesCountsEachAcceptedOptionOnce(t *testing.T) {
	q := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", "B", "c", "d"}, Answers: []contests.Answer{
		{MatchKind: contests.MatchExact, Value: "a"},
		{MatchKind: contests.MatchExact, Value: "a"},
		{MatchKind: contests.MatchExactCI, Value: "b"},
	}}

	if got := q.CorrectChoices(); got != 2 {
		t.Errorf("CorrectChoices() = %d, want 2", got)
	}
}

// Grading matches the whole answer, so "b" does not accept "abc".
func TestCorrectChoicesMatchesARegexAgainstTheWholeOption(t *testing.T) {
	q := contests.Question{Kind: contests.KindChoice, ChoiceIDs: []string{"a", "b", "abc"}, Answers: []contests.Answer{
		{MatchKind: contests.MatchRegex, Value: "b"},
	}}

	if got := q.CorrectChoices(); got != 1 {
		t.Errorf("CorrectChoices() = %d, want 1", got)
	}
}

// The publish gate and the choice-cap warning count correct options under
// the contest's row lock, and in the scheduler's tick: the answers are
// compiled once, as one list, not once per option.
func TestCorrectChoicesCompilesTheAnswersOnce(t *testing.T) {
	q := contests.Question{Kind: contests.KindChoice}
	for i := range 20 {
		q.ChoiceIDs = append(q.ChoiceIDs, fmt.Sprintf("option-%d", i))
		q.Answers = append(q.Answers, contests.Answer{MatchKind: contests.MatchRegex,
			Value: fmt.Sprintf("(?i)none-%d-%s[a-z]+", i, uuid.NewString())})
	}
	before := contests.AnswerListsCompiled()

	q.CorrectChoices()

	if got := contests.AnswerListsCompiled() - before; got != 1 {
		t.Errorf("CorrectChoices() compiled %d answer lists for 20 options, want 1", got)
	}
}

func TestAnswerRejectsAnEmptyValue(t *testing.T) {
	a := contests.Answer{MatchKind: contests.MatchExactCI, Value: "  "}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

func TestAnswerRejectsAnUnknownMatchKind(t *testing.T) {
	a := contests.Answer{MatchKind: "fuzzy", Value: "the butler"}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

func TestAnswerRejectsARegularExpressionThatDoesNotCompile(t *testing.T) {
	// A broken pattern found mid-contest would break grading for everybody.
	a := contests.Answer{MatchKind: contests.MatchRegex, Value: "the (butler"}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

// A pattern is wrapped as a whole-answer group; text that balances only once
// wrapped would close the group early and leave part unanchored.
func TestAnswerRejectsAPatternThatOnlyCompilesOnceWrapped(t *testing.T) {
	a := contests.Answer{MatchKind: contests.MatchRegex, Value: "butler)|(?:gardener"}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

func TestAnswerAcceptsAWorkingRegularExpression(t *testing.T) {
	a := contests.Answer{MatchKind: contests.MatchRegex, Value: "^(the )?butler$"}

	if err := a.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

// CLAUDE.md rule 2. The bound matches maxAnswerRunes: a reference answer is
// never longer than what it matches.
func TestAnswerRejectsAnOverlongValue(t *testing.T) {
	a := contests.Answer{MatchKind: contests.MatchExact, Value: strings.Repeat("a", 1001)}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

func TestAnswerRejectsAnOverlongRegularExpression(t *testing.T) {
	a := contests.Answer{MatchKind: contests.MatchRegex, Value: strings.Repeat("a", 1001)}

	if err := a.Validate(); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("Validate() = %v, want contests.ErrInvalidAnswer", err)
	}
}

func TestAContestHoldsAtMostAPackagesWorthOfQuestions(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	for range contests.MaxPackageQuestions {
		if _, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID)); err != nil {
			t.Fatalf("AddQuestion() below the bound = %v", err)
		}
	}

	_, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	if !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("AddQuestion() past the bound = %v, want ErrInvalidQuestion", err)
	}
}

func TestQuestionsAreAppendedInOrder(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)

	first, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}
	second, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	if first.Ord != 1 || second.Ord != 2 {
		t.Errorf("positions = %d, %d; want 1, 2", first.Ord, second.Ord)
	}
}

func TestANewQuestionIsVisibleUnlessHidingIsAskedFor(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)

	created, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	if !created.IsVisible {
		t.Error("IsVisible = false for a new question, want true")
	}
}

func TestAQuestionCanBeHiddenDeliberately(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	hidden := false

	cmd := questionCmd(c.ID)
	cmd.IsVisible = &hidden
	created, err := f.Service.AddQuestion(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	if created.IsVisible {
		t.Error("IsVisible = true for a question created hidden, want false")
	}
}

func TestQuestionsCannotBeAddedOnceTheContestIsRunning(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusRunning)

	_, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	if !errors.Is(err, contests.ErrNotEditable) {
		t.Errorf("AddQuestion() = %v, want ErrNotEditable", err)
	}
}

func TestAQuestionOfAnotherContestCannotBeReached(t *testing.T) {
	// Permission is per contest, so a guessed id from another contest must
	// not reach its question.
	f := conteststest.NewFixture()
	mine := f.SeedContest(contests.StatusDraft)
	theirs := f.SeedContest(contests.StatusDraft)

	victim, err := f.Service.AddQuestion(context.Background(), questionCmd(theirs.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	err = f.Service.DeleteQuestion(context.Background(), uuid.New(), mine.ID, nil, victim.ID)

	if !errors.Is(err, contests.ErrQuestionNotFound) {
		t.Errorf("DeleteQuestion() across contests = %v, want ErrQuestionNotFound", err)
	}
}

func TestDeletingAQuestionClosesTheGapInTheOrder(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	first, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	_, _ = f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	if err := f.Service.DeleteQuestion(context.Background(), uuid.New(), c.ID, nil, first.ID); err != nil {
		t.Fatalf("DeleteQuestion() = %v", err)
	}

	remaining, _ := f.Service.Questions(context.Background(), c.ID)
	if len(remaining) != 1 || remaining[0].Ord != 1 {
		t.Errorf("remaining = %+v, want one question at position 1", remaining)
	}
}

func TestReorderMustNameEveryQuestion(t *testing.T) {
	// A partial list would leave positions duplicated or missing.
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	first, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	_, _ = f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	err := f.Service.ReorderQuestions(context.Background(), uuid.New(), c.ID, nil, []uuid.UUID{first.ID})

	if !errors.Is(err, contests.ErrInvalidQuestion) {
		t.Errorf("ReorderQuestions() with a partial list = %v, want ErrInvalidQuestion", err)
	}
}

func TestReorderPutsTheQuestionsInTheGivenOrder(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	first, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	second, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	if err := f.Service.ReorderQuestions(context.Background(), uuid.New(), c.ID, nil,
		[]uuid.UUID{second.ID, first.ID}); err != nil {
		t.Fatalf("ReorderQuestions() = %v", err)
	}

	ordered, _ := f.Service.Questions(context.Background(), c.ID)
	if ordered[0].ID != second.ID {
		t.Errorf("first question = %v, want %v", ordered[0].ID, second.ID)
	}
}

func TestChoiceAnswerMustNameOneOfTheQuestionsOptions(t *testing.T) {
	// Anything else is an answer nobody can submit.
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	cmd := questionCmd(c.ID)
	cmd.Kind = contests.KindChoice
	cmd.ChoiceIDs = []string{"a", "b"}
	q, err := f.Service.AddQuestion(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	save := saveCmd(c.ID, q.ID)
	save.Kind, save.ChoiceIDs = contests.KindChoice, []string{"a", "b"}
	save.Answers = []contests.Answer{{MatchKind: contests.MatchExact, Value: "c"}}
	_, err = f.Service.SaveQuestion(context.Background(), save)

	if !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("SaveQuestion() = %v, want ErrInvalidAnswer", err)
	}
}

func TestChoiceAnswerNamingAnOptionIsAccepted(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	cmd := questionCmd(c.ID)
	cmd.Kind = contests.KindChoice
	cmd.ChoiceIDs = []string{"a", "b"}
	q, _ := f.Service.AddQuestion(context.Background(), cmd)

	save := saveCmd(c.ID, q.ID)
	save.Kind, save.ChoiceIDs = contests.KindChoice, []string{"a", "b"}
	save.Answers = []contests.Answer{{MatchKind: contests.MatchExact, Value: "b"}}
	_, err := f.Service.SaveQuestion(context.Background(), save)

	if err != nil {
		t.Errorf("SaveQuestion() = %v, want nil", err)
	}
}

func TestAQuestionHoldsAtMostFiftyAnswers(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}
	answers := make([]contests.Answer, 50)
	for i := range answers {
		answers[i] = contests.Answer{MatchKind: contests.MatchExact, Value: fmt.Sprint("the butler ", i)}
	}

	save := saveCmd(c.ID, q.ID)
	save.Answers = answers
	if _, err := f.Service.SaveQuestion(context.Background(), save); err != nil {
		t.Errorf("SaveQuestion() at the bound = %v, want nil", err)
	}
	save.Answers = append(answers, contests.Answer{MatchKind: contests.MatchExact, Value: "the gardener"})
	if _, err := f.Service.SaveQuestion(context.Background(), save); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("SaveQuestion() past the bound = %v, want ErrInvalidAnswer", err)
	}
}

func TestAnswersRefuseAPatternThatDoesNotCompile(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	save := saveCmd(c.ID, q.ID)
	save.Answers = []contests.Answer{{MatchKind: contests.MatchRegex, Value: "the (butler"}}
	_, err := f.Service.SaveQuestion(context.Background(), save)

	if !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("SaveQuestion() = %v, want ErrInvalidAnswer", err)
	}
}

func TestQuestionTextRefusesALanguageTheInstallationDoesNotOffer(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	save := saveCmd(c.ID, q.ID)
	save.Texts = map[string]contests.QuestionText{"rus": {BodyMD: "Кто это сделал?"}}
	_, err := f.Service.SaveQuestion(context.Background(), save)

	if !errors.Is(err, contests.ErrUnknownLanguage) {
		t.Errorf("SaveQuestion() = %v, want ErrUnknownLanguage", err)
	}
}

func saveCmd(contestID, questionID uuid.UUID) contests.SaveQuestionCommand {
	return contests.SaveQuestionCommand{
		ActorID:    uuid.New(),
		ContestID:  contestID,
		QuestionID: questionID,
		Kind:       contests.KindText,
		Points:     5,
	}
}

func questionCmd(contestID uuid.UUID) contests.QuestionCommand {
	return contests.QuestionCommand{
		ActorID:   uuid.New(),
		ContestID: contestID,
		Kind:      contests.KindText,
		Points:    5,
	}
}

func TestChangingAQuestionRecordsWhichFieldMoved(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	created, err := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	hidden := false
	save := saveCmd(c.ID, created.ID)
	save.Points, save.IsVisible = 20, &hidden
	if _, err := f.Service.SaveQuestion(context.Background(), save); err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	var payload map[string]any
	for i := len(f.Audit.Entries) - 1; i >= 0; i-- {
		if f.Audit.Entries[i].Action == audit.ActionQuestionUpdate {
			payload = f.Audit.Entries[i].Payload
			break
		}
	}
	changes, ok := payload["changes"].(map[string]any)
	if !ok {
		t.Fatalf("payload = %v, want a changes map", payload)
	}
	points, ok := changes["points"].(map[string]any)
	if !ok || points["from"] != 5 || points["to"] != 20 {
		t.Errorf("points = %v, want 5 → 20", changes["points"])
	}
	if _, present := changes["is_visible"]; !present {
		t.Errorf("changes = %v, want the hidden flag recorded", changes)
	}
	if payload["question_id"] != created.ID.String() {
		t.Errorf("payload = %v, want it to still name the question", payload)
	}
}

func TestSaveQuestionCanChangeThePenalty(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	penalty := 40
	cmd := questionCmd(c.ID)
	cmd.PenaltyPct = &penalty
	created, err := f.Service.AddQuestion(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	zero := 0
	save := saveCmd(c.ID, created.ID)
	save.PenaltyPct = &zero
	updated, err := f.Service.SaveQuestion(context.Background(), save)
	if err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}
	if updated.PenaltyPct != 0 {
		t.Errorf("PenaltyPct = %d, want 0 (explicitly set)", updated.PenaltyPct)
	}
}

// A nil PenaltyPct leaves the stored value alone, as nil IsVisible does.
func TestSaveQuestionPreservesAnUnmentionedPenalty(t *testing.T) {
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	penalty := 30
	cmd := questionCmd(c.ID)
	cmd.PenaltyPct = &penalty
	created, err := f.Service.AddQuestion(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AddQuestion() = %v", err)
	}

	saved, err := f.Service.SaveQuestion(context.Background(), contests.SaveQuestionCommand{
		ActorID: uuid.New(), ContestID: c.ID, QuestionID: created.ID,
		Kind: contests.KindText, Points: 8,
	})
	if err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}
	if saved.PenaltyPct != 30 {
		t.Errorf("PenaltyPct = %d, want 30 (unchanged by a save that never mentioned it)", saved.PenaltyPct)
	}
}

func TestSettingTheAnswersStillRecordsOnlyHowMany(t *testing.T) {
	// Organizers read the trail; it must not reveal the answers.
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	created, _ := f.Service.AddQuestion(context.Background(), questionCmd(c.ID))

	save := saveCmd(c.ID, created.ID)
	save.Answers = []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}}
	if _, err := f.Service.SaveQuestion(context.Background(), save); err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	for _, entry := range f.Audit.Entries {
		if entry.Action != audit.ActionAnswersChange {
			continue
		}
		encoded := fmt.Sprint(entry.Payload)
		if strings.Contains(encoded, "butler") {
			t.Fatalf("payload = %v, want no answer value in it", entry.Payload)
		}
		if entry.Payload["count"] != 1 {
			t.Errorf("payload = %v, want the count", entry.Payload)
		}
		return
	}
	t.Fatalf("no %s entry", audit.ActionAnswersChange)
}

func TestSavingAQuestionWholeWritesEveryPart(t *testing.T) {
	// One request, so a question is never left half saved.
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Texts:   map[string]contests.QuestionText{"en": {BodyMD: "Old wording"}},
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	saved, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID:    uuid.New(),
		ContestID:  c.ID,
		QuestionID: q.ID,
		Kind:       contests.KindText,
		Points:     9,
		Texts:      map[string]contests.QuestionText{"en": {BodyMD: "New wording"}},
		Answers:    []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the gardener"}},
	})
	if err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	if saved.Points != 9 {
		t.Errorf("points = %d, want 9", saved.Points)
	}
	stored, err := f.Service.Question(ctx, c.ID, q.ID)
	if err != nil {
		t.Fatalf("Question() = %v", err)
	}
	if stored.Texts["en"].BodyMD != "New wording" {
		t.Errorf("text = %q, want the new wording", stored.Texts["en"].BodyMD)
	}
	if len(stored.Answers) != 1 || stored.Answers[0].Value != "the gardener" {
		t.Errorf("answers = %+v, want the one that was saved", stored.Answers)
	}
}

func TestAQuestionMayChangeItsKindAndItsAnswersTogether(t *testing.T) {
	// Saved separately, each half would be checked against the other's old
	// state and refused.
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	saved, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID:    uuid.New(),
		ContestID:  c.ID,
		QuestionID: q.ID,
		Kind:       contests.KindChoice,
		Points:     5,
		ChoiceIDs:  []string{"a", "b"},
		Texts: map[string]contests.QuestionText{
			"en": {BodyMD: "Who?", Choices: map[string]string{"a": "The butler", "b": "The gardener"}},
		},
		Answers: []contests.Answer{{MatchKind: contests.MatchExact, Value: "b"}},
	})
	if err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	if saved.Kind != contests.KindChoice {
		t.Errorf("kind = %q, want choice", saved.Kind)
	}
}

func TestARefusedSaveLeavesTheQuestionExactlyAsItWas(t *testing.T) {
	// Everything is checked before anything is written.
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindChoice, Points: 5, IsVisible: true,
		ChoiceIDs: []string{"a", "b"},
		Answers:   []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})

	_, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID:    uuid.New(),
		ContestID:  c.ID,
		QuestionID: q.ID,
		Kind:       contests.KindChoice,
		Points:     99,
		ChoiceIDs:  []string{"a", "b"},
		Answers:    []contests.Answer{{MatchKind: contests.MatchExact, Value: "z"}},
	})

	if !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Fatalf("SaveQuestion() = %v, want it refused for an answer with no such option", err)
	}
	stored, _ := f.Service.Question(ctx, c.ID, q.ID)
	if stored.Points != 5 {
		t.Errorf("points = %d, want 5: a refused save must change nothing", stored.Points)
	}
}

func TestSavingAQuestionStillNamesTheAnswerChangeOnItsOwn(t *testing.T) {
	// The trail filters answer changes by action (§9), so they keep their own
	// entry, in the same transaction.
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	if _, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID: uuid.New(), ContestID: c.ID, QuestionID: q.ID,
		Kind: contests.KindText, Points: 5,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the gardener"}},
	}); err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	if !f.Audit.Recorded(audit.ActionAnswersChange) {
		t.Errorf("actions = %v, want the answer change named on its own", f.Audit.Actions())
	}
	if !f.Audit.Recorded(audit.ActionQuestionUpdate) {
		t.Errorf("actions = %v, want the question's own change recorded too", f.Audit.Actions())
	}
}

func TestSavingAQuestionWithoutTouchingTheAnswersSaysNothingAboutThem(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	answers := []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}}
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: answers,
	})

	if _, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID: uuid.New(), ContestID: c.ID, QuestionID: q.ID,
		Kind: contests.KindText, Points: 6, Answers: answers,
	}); err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	if f.Audit.Recorded(audit.ActionAnswersChange) {
		t.Errorf("actions = %v, want no answer change recorded", f.Audit.Actions())
	}
}

// answersCmd corrects q's reference answers to one exact value.
func answersCmd(q contests.Question, value string) contests.SaveAnswersCommand {
	return contests.SaveAnswersCommand{
		ActorID:    uuid.New(),
		ContestID:  q.ContestID,
		QuestionID: q.ID,
		Answers:    []contests.Answer{{MatchKind: contests.MatchExactCI, Value: value}},
	}
}

// textQuestion stores a text question accepting "the butler" in a contest in
// status.
func textQuestion(f *conteststest.Fixture, status string) contests.Question {
	c := f.SeedContest(status)
	return f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})
}

func TestAnswersAreCorrectedWhileTheContestRunsAndOnceItHasFinished(t *testing.T) {
	ctx := context.Background()
	for _, status := range []string{contests.StatusRunning, contests.StatusFinished} {
		t.Run(status, func(t *testing.T) {
			f := conteststest.NewFixture()
			q := textQuestion(f, status)
			before, _ := f.Contests.ByID(ctx, q.ContestID)
			cmd := answersCmd(q, "the gardener")
			cmd.Guard = contests.Expect(&before.Version)

			saved, err := f.Service.SaveAnswers(ctx, cmd)
			if err != nil {
				t.Fatalf("SaveAnswers() = %v", err)
			}

			stored, _ := f.Service.Question(ctx, q.ContestID, q.ID)
			if len(stored.Answers) != 1 || stored.Answers[0].Value != "the gardener" {
				t.Errorf("stored answers = %+v, want the corrected one", stored.Answers)
			}
			if len(saved.Question.Answers) != 1 || saved.Question.Answers[0].Value != "the gardener" {
				t.Errorf("returned answers = %+v, want the corrected one", saved.Question.Answers)
			}
			// A rejudge previewed before the correction is refused at its apply.
			after, _ := f.Contests.ByID(ctx, q.ContestID)
			if after.Version == before.Version || cmd.Guard.Stored != after.Version {
				t.Errorf("version %d → %d, guard stored %d, want it moved and reported", before.Version, after.Version, cmd.Guard.Stored)
			}
			if after.Status != status {
				t.Errorf("status = %s, want %s left alone", after.Status, status)
			}
		})
	}
}

func TestTheAnswersOfAnArchivedContestCannotBeCorrected(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusArchived)

	_, err := f.Service.SaveAnswers(ctx, answersCmd(q, "the gardener"))

	if !errors.Is(err, contests.ErrNotEditable) {
		t.Fatalf("SaveAnswers() = %v, want ErrNotEditable", err)
	}
	if stored, _ := f.Service.Question(ctx, q.ContestID, q.ID); stored.Answers[0].Value != "the butler" {
		t.Errorf("answers = %+v, want them left alone", stored.Answers)
	}
}

func TestACorrectionDecidedAgainstAnOlderVersionIsRefused(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	c, _ := f.Contests.ByID(ctx, q.ContestID)
	stale := c.Version - 1
	cmd := answersCmd(q, "the gardener")
	cmd.Guard = contests.Expect(&stale)

	_, err := f.Service.SaveAnswers(ctx, cmd)

	if !errors.Is(err, contests.ErrContestChanged) {
		t.Fatalf("SaveAnswers() = %v, want ErrContestChanged", err)
	}
	if f.Audit.Recorded(audit.ActionAnswersChange) {
		t.Errorf("actions = %v, want nothing recorded", f.Audit.Actions())
	}
}

func TestCorrectingTheAnswersRecordsWhichQuestionAndHowMany(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	cmd := answersCmd(q, "the gardener")
	cmd.Answers = append(cmd.Answers, contests.Answer{MatchKind: contests.MatchRegex, Value: "(the )?cook"})

	if _, err := f.Service.SaveAnswers(ctx, cmd); err != nil {
		t.Fatalf("SaveAnswers() = %v", err)
	}

	var changes []audit.Entry
	for _, e := range f.Audit.Entries {
		if e.Action == audit.ActionAnswersChange {
			changes = append(changes, e)
		}
	}
	if len(changes) != 1 {
		t.Fatalf("%d %s entries, want 1: %v", len(changes), audit.ActionAnswersChange, f.Audit.Actions())
	}
	payload := changes[0].Payload
	if payload["question_id"] != q.ID.String() || payload["count"] != 2 {
		t.Errorf("payload = %v, want the question and the count", payload)
	}
	// The trail never holds a reference answer (§9.2).
	if encoded := fmt.Sprint(payload); strings.Contains(encoded, "gardener") || strings.Contains(encoded, "cook") {
		t.Errorf("payload = %v, want no answer value in it", payload)
	}
	if len(f.Audit.Entries) != 1 {
		t.Errorf("actions = %v, want the answer change alone: nothing else moved", f.Audit.Actions())
	}
}

// Nothing a rejudge reads changed, so nothing is written, the version
// included, and a preview made before it stays valid.
func TestSavingTheAnswersUnchangedWritesAndRecordsNothing(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	before, _ := f.Contests.ByID(ctx, q.ContestID)
	cmd := answersCmd(q, "the butler")
	cmd.Guard = contests.Expect(&before.Version)

	if _, err := f.Service.SaveAnswers(ctx, cmd); err != nil {
		t.Fatalf("SaveAnswers() = %v", err)
	}

	if len(f.Audit.Entries) != 0 {
		t.Errorf("actions = %v, want none", f.Audit.Actions())
	}
	if after, _ := f.Contests.ByID(ctx, q.ContestID); after.Version != before.Version {
		t.Errorf("version %d → %d, want it left alone", before.Version, after.Version)
	}
	if cmd.Guard.Stored != before.Version {
		t.Errorf("guard stored %d, want the current %d", cmd.Guard.Stored, before.Version)
	}
}

// The options are locked with the rest of the question, so an answer must
// still name one of them.
func TestACorrectedChoiceAnswerMustStillNameAnOption(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusRunning)
	two := 2
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindChoice, Points: 5, IsVisible: true, MaxAttempts: &two,
		ChoiceIDs: []string{"a", "b", "c"},
		Answers:   []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})
	cmd := answersCmd(q, "z")
	cmd.Answers[0].MatchKind = contests.MatchExact

	if _, err := f.Service.SaveAnswers(ctx, cmd); !errors.Is(err, contests.ErrInvalidAnswer) {
		t.Errorf("SaveAnswers() = %v, want ErrInvalidAnswer", err)
	}
}

func TestCorrectedAnswersAreValidatedAsEveryAnswerIs(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		answers []contests.Answer
		want    error
	}{
		"a pattern that does not compile": {[]contests.Answer{{MatchKind: contests.MatchRegex, Value: "the (butler"}}, contests.ErrInvalidAnswer},
		"a pattern too complex":           {[]contests.Answer{{MatchKind: contests.MatchRegex, Value: "(a{0,30}){0,30}b"}}, contests.ErrAnswerPatternTooComplex},
		"too many answers": {func() []contests.Answer {
			answers := make([]contests.Answer, 51)
			for i := range answers {
				answers[i] = contests.Answer{MatchKind: contests.MatchExact, Value: fmt.Sprint(i)}
			}
			return answers
		}(), contests.ErrInvalidAnswer},
	} {
		t.Run(name, func(t *testing.T) {
			f := conteststest.NewFixture()
			q := textQuestion(f, contests.StatusRunning)
			cmd := answersCmd(q, "")
			cmd.Answers = tc.answers

			if _, err := f.Service.SaveAnswers(ctx, cmd); !errors.Is(err, tc.want) {
				t.Errorf("SaveAnswers() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAnAnswersCorrectionCannotReachAnotherContestsQuestion(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	other := f.SeedContest(contests.StatusRunning)
	cmd := answersCmd(q, "the gardener")
	cmd.ContestID = other.ID

	if _, err := f.Service.SaveAnswers(ctx, cmd); !errors.Is(err, contests.ErrQuestionNotFound) {
		t.Errorf("SaveAnswers() = %v, want ErrQuestionNotFound", err)
	}
}

// After the start the attempt limit is locked, so the publish gate's rule
// that it stop a participant trying every option is reported, not enforced:
// enforcing it would refuse the correction.
func TestACorrectionThatBreaksTheChoiceCapIsSavedAndReported(t *testing.T) {
	ctx := context.Background()
	two := 2
	for name, tc := range map[string]struct {
		scoring string
		answers []string
		want    bool
	}{
		// Three options, two correct: one wrong option, two attempts.
		"broken by a second correct option": {contests.ScoringPoints, []string{"a", "b"}, true},
		"still held":                        {contests.ScoringPoints, []string{"b"}, false},
		"under ICPC, which skips the rule":  {contests.ScoringICPC, []string{"a", "b"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := conteststest.NewFixture()
			c := f.SeedContest(contests.StatusRunning)
			c.Scoring = tc.scoring
			f.Contests.Put(c)
			q := f.Questions.Put(contests.Question{
				ContestID: c.ID, Ord: 1, Kind: contests.KindChoice, Points: 5, IsVisible: true, MaxAttempts: &two,
				ChoiceIDs: []string{"a", "b", "c"},
				Answers:   []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
			})
			cmd := answersCmd(q, "")
			cmd.Answers = nil
			for _, v := range tc.answers {
				cmd.Answers = append(cmd.Answers, contests.Answer{MatchKind: contests.MatchExact, Value: v})
			}

			saved, err := f.Service.SaveAnswers(ctx, cmd)
			if err != nil {
				t.Fatalf("SaveAnswers() = %v", err)
			}
			if saved.ChoiceCapExceeded != tc.want {
				t.Errorf("ChoiceCapExceeded = %v, want %v", saved.ChoiceCapExceeded, tc.want)
			}
		})
	}
}

// The rest of the question stays frozen at the start.
func TestSavingAWholeQuestionIsStillRefusedOnceTheContestRuns(t *testing.T) {
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)

	save := saveCmd(q.ContestID, q.ID)
	save.Answers = []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the gardener"}}
	if _, err := f.Service.SaveQuestion(context.Background(), save); !errors.Is(err, contests.ErrNotEditable) {
		t.Errorf("SaveQuestion() = %v, want ErrNotEditable", err)
	}
}

// No correction needs zero answers, and after the start no gate would catch
// a question left with none: every answer to it would grade wrong.
func TestACorrectionAfterTheStartKeepsAtLeastOneAnswer(t *testing.T) {
	ctx := context.Background()
	for _, status := range []string{contests.StatusRunning, contests.StatusFinished} {
		t.Run(status, func(t *testing.T) {
			f := conteststest.NewFixture()
			q := textQuestion(f, status)
			cmd := answersCmd(q, "")
			cmd.Answers = nil

			_, err := f.Service.SaveAnswers(ctx, cmd)

			if !errors.Is(err, contests.ErrNoReferenceAnswer) || !errors.Is(err, contests.ErrInvalidAnswer) {
				t.Fatalf("SaveAnswers() = %v, want ErrNoReferenceAnswer, an ErrInvalidAnswer", err)
			}
			if stored, _ := f.Service.Question(ctx, q.ContestID, q.ID); len(stored.Answers) != 1 {
				t.Errorf("answers = %+v, want them left alone", stored.Answers)
			}
		})
	}
}

// Before the start the publish gate refuses a question with no answer.
func TestAnAnswerListMayBeEmptiedBeforeTheStart(t *testing.T) {
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusDraft)
	cmd := answersCmd(q, "")
	cmd.Answers = nil

	if _, err := f.Service.SaveAnswers(context.Background(), cmd); err != nil {
		t.Errorf("SaveAnswers() = %v, want nil", err)
	}
}

// Answers are stored without an order, so the same set in another order is no
// change: nothing written, the version left, a previewed rejudge still valid.
func TestTheStoredAnswersInAnotherOrderAreNoChange(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusRunning)
	stored := []contests.Answer{
		{MatchKind: contests.MatchExactCI, Value: "the butler"},
		{MatchKind: contests.MatchExact, Value: "the gardener"},
	}
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true, Answers: stored,
	})
	before, _ := f.Contests.ByID(ctx, c.ID)
	cmd := answersCmd(q, "")
	cmd.Answers = []contests.Answer{stored[1], stored[0]}

	if _, err := f.Service.SaveAnswers(ctx, cmd); err != nil {
		t.Fatalf("SaveAnswers() = %v", err)
	}

	if after, _ := f.Contests.ByID(ctx, c.ID); after.Version != before.Version || len(f.Audit.Entries) != 0 {
		t.Errorf("version %d → %d, actions %v; want nothing written", before.Version, after.Version, f.Audit.Actions())
	}
}

func TestSavingAQuestionWithItsAnswersInAnotherOrderSaysNothingAboutThem(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	c := f.SeedContest(contests.StatusDraft)
	stored := []contests.Answer{
		{MatchKind: contests.MatchExactCI, Value: "the butler"},
		{MatchKind: contests.MatchExact, Value: "the gardener"},
	}
	q := f.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true, Answers: stored,
	})

	if _, err := f.Service.SaveQuestion(ctx, contests.SaveQuestionCommand{
		ActorID: uuid.New(), ContestID: c.ID, QuestionID: q.ID,
		Kind: contests.KindText, Points: 6, Answers: []contests.Answer{stored[1], stored[0]},
	}); err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	if f.Audit.Recorded(audit.ActionAnswersChange) {
		t.Errorf("actions = %v, want no answer change recorded", f.Audit.Actions())
	}
}

// What can be checked without the contest is checked before its row is
// locked, so a refused pattern holds up nobody: on an archived contest it is
// the pattern that is refused, before the status is read.
func TestACorrectionsAnswersAreCheckedBeforeTheContestIsLocked(t *testing.T) {
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusArchived)
	cmd := answersCmd(q, "")
	cmd.Answers = []contests.Answer{{MatchKind: contests.MatchRegex, Value: "(a{0,30}){0,30}b"}}

	if _, err := f.Service.SaveAnswers(context.Background(), cmd); !errors.Is(err, contests.ErrAnswerPatternTooComplex) {
		t.Errorf("SaveAnswers() = %v, want ErrAnswerPatternTooComplex", err)
	}
}

// The answer is the question as the next read returns it: the answers in
// stored order, with their identifiers.
func TestACorrectionAnswersTheQuestionAsStored(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	cmd := answersCmd(q, "")
	cmd.Answers = []contests.Answer{
		{MatchKind: contests.MatchExactCI, Value: "the gardener"},
		{MatchKind: contests.MatchExact, Value: "the cook"},
	}

	saved, err := f.Service.SaveAnswers(ctx, cmd)
	if err != nil {
		t.Fatalf("SaveAnswers() = %v", err)
	}

	stored, _ := f.Service.Question(ctx, q.ContestID, q.ID)
	if len(saved.Question.Answers) != len(stored.Answers) {
		t.Fatalf("answered %+v, stored %+v", saved.Question.Answers, stored.Answers)
	}
	for i, a := range saved.Question.Answers {
		if a != stored.Answers[i] || a.ID == uuid.Nil {
			t.Errorf("answer %d = %+v, want %+v as stored, with its identifier", i, a, stored.Answers[i])
		}
	}
}

// As on a correction, a whole question's answers are checked before the
// contest is locked: on a running contest it is the pattern that is refused.
func TestAWholeQuestionsAnswersAreCheckedBeforeTheContestIsLocked(t *testing.T) {
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusRunning)
	save := saveCmd(q.ContestID, q.ID)
	save.Answers = []contests.Answer{{MatchKind: contests.MatchRegex, Value: "(a{0,30}){0,30}b"}}

	if _, err := f.Service.SaveQuestion(context.Background(), save); !errors.Is(err, contests.ErrAnswerPatternTooComplex) {
		t.Errorf("SaveQuestion() = %v, want ErrAnswerPatternTooComplex", err)
	}
}

// As a correction does, a whole-question save answers the question as the
// next read returns it.
func TestSavingAQuestionAnswersItAsStored(t *testing.T) {
	ctx := context.Background()
	f := conteststest.NewFixture()
	q := textQuestion(f, contests.StatusDraft)
	save := saveCmd(q.ContestID, q.ID)
	save.Texts = map[string]contests.QuestionText{"en": {BodyMD: "Who did it?"}}
	save.Answers = []contests.Answer{
		{MatchKind: contests.MatchExactCI, Value: "the gardener"},
		{MatchKind: contests.MatchExact, Value: "the cook"},
	}

	saved, err := f.Service.SaveQuestion(ctx, save)
	if err != nil {
		t.Fatalf("SaveQuestion() = %v", err)
	}

	stored, _ := f.Service.Question(ctx, q.ContestID, q.ID)
	if len(saved.Answers) != len(stored.Answers) {
		t.Fatalf("answered %+v, stored %+v", saved.Answers, stored.Answers)
	}
	for i, a := range saved.Answers {
		if a != stored.Answers[i] || a.ID == uuid.Nil {
			t.Errorf("answer %d = %+v, want %+v as stored, with its identifier", i, a, stored.Answers[i])
		}
	}
	if saved.Points != stored.Points || saved.Texts["en"].BodyMD != stored.Texts["en"].BodyMD {
		t.Errorf("answered %+v, want the question as stored, %+v", saved, stored)
	}
}
