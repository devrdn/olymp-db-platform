package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/devrdn/olymp-db-platform/backend/internal/api"
	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/google/uuid"
)

func TestTheStorySurvivesARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	saved := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/story", `{
		"translations": {"en": "A body in the stacks.", "ro": "Un cadavru între rafturi."}
	}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("PUT story status = %d, want 200 (%s)", saved.Code, saved.Body.String())
	}

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/story", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET story status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	translations, _ := decode(t, rec)["translations"].(map[string]any)
	if translations["ro"] != "Un cadavru între rafturi." {
		t.Errorf("Romanian story = %v, want it read back", translations["ro"])
	}
}

func TestAContestWithNoStoryAnswersNotFound(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/story", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "story_not_found" {
		t.Errorf("error code = %q, want story_not_found", code)
	}
}

func TestTheSchemaNotesSurviveARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	saved := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/schema-notes", `{
		"translations": {"en": "## suspects\nOne row per person.", "ro": "## suspects\nCâte un rând.", "ru": "  "}
	}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("PUT schema-notes status = %d, want 200 (%s)", saved.Code, saved.Body.String())
	}

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/schema-notes", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET schema-notes status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	translations, _ := body["translations"].(map[string]any)
	if translations["ro"] != "## suspects\nCâte un rând." || len(translations) != 2 {
		t.Errorf("translations = %v, want English and Romanian, the blank Russian dropped", translations)
	}
	if body["updated_at"] == nil || body["updated_at"] == "" {
		t.Errorf("updated_at = %v, want the save's time", body["updated_at"])
	}
	if !f.stores.Audit.Recorded(audit.ActionContestSchemaNotesChange) {
		t.Errorf("audit entries = %v, want a %s", f.stores.Audit.Actions(), audit.ActionContestSchemaNotesChange)
	}
}

// Optional content: an editor opens on an empty document, not a 404.
func TestAContestWithNoSchemaNotesAnswersWithNone(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/schema-notes", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if translations, ok := body["translations"].(map[string]any); !ok || len(translations) != 0 {
		t.Errorf("translations = %v, want an empty object, never null", body["translations"])
	}
	if _, present := body["updated_at"]; present {
		t.Errorf("updated_at = %v, want it absent when nothing was written", body["updated_at"])
	}
}

func TestSchemaNotesRefusals(t *testing.T) {
	cases := []struct {
		name   string
		status string
		body   string
		want   int
		code   string
	}{
		{"frozen once running", contests.StatusRunning, `{"translations": {"en": "Too late."}}`,
			http.StatusConflict, "not_editable"},
		{"past the bound", contests.StatusDraft, `{"translations": {"en": "` + strings.Repeat("a", 100_001) + `"}}`,
			http.StatusBadRequest, "invalid_request"},
		{"a language the installation does not offer", contests.StatusDraft, `{"translations": {"xx": "Tables."}}`,
			http.StatusBadRequest, "invalid_request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newContestFixture(t)
			c := f.ownedContest(t, tc.status)

			rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/schema-notes", tc.body)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
			if code := errorCode(t, rec); code != tc.code {
				t.Errorf("code = %q, want %q", code, tc.code)
			}
		})
	}
}

func TestSchemaNotesOfAContestThatIsNotThereAreNotFound(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)

	rec := f.do(http.MethodGet, "/contests/"+uuid.New().String()+"/schema-notes", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
}

func TestWritingTheSchemaNotesNeedsThePermissionToEdit(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedContest(contests.StatusDraft)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/schema-notes", `{"translations": {"en": "Tables."}}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestANewQuestionIsVisibleByDefault(t *testing.T) {
	// Leaving the flag out must not hide the question.
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions",
		`{"kind": "final", "points": 10}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["is_visible"] != true {
		t.Errorf("is_visible = %v, want true", body["is_visible"])
	}
	if body["ord"] != float64(1) {
		t.Errorf("ord = %v, want 1", body["ord"])
	}
}

func TestAQuestionCanBeCreatedHidden(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions",
		`{"kind": "final", "points": 10, "is_visible": false}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if decode(t, rec)["is_visible"] != false {
		t.Error("is_visible = true, want the question hidden as asked")
	}
}

func TestAQuestionsPenaltySurvivesARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions",
		`{"kind": "text", "points": 10, "penalty_pct": 25}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["penalty_pct"]; got != float64(25) {
		t.Errorf("penalty_pct = %v, want 25", got)
	}
}

func TestSavingAQuestionWholeCanChangeThePenalty(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 10, PenaltyPct: 40, IsVisible: true,
	})

	rec := f.do(http.MethodPut, questionPath(c.ID, q.ID.String()), `{
		"kind": "text",
		"points": 10,
		"penalty_pct": 0
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec); body["penalty_pct"] != float64(0) {
		t.Errorf("penalty_pct = %v, want 0 (explicitly set)", body["penalty_pct"])
	}
}

func TestAQuestionIsABonusOnlyWhenMarked(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	plain := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions", `{"kind": "text", "points": 4}`)
	bonus := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions", `{"kind": "text", "points": 4, "is_bonus": true}`)

	if plain.Code != http.StatusCreated || bonus.Code != http.StatusCreated {
		t.Fatalf("status = %d, %d, want 201 (%s %s)", plain.Code, bonus.Code, plain.Body.String(), bonus.Body.String())
	}
	if got := decode(t, plain)["is_bonus"]; got != false {
		t.Errorf("is_bonus = %v for an unmarked question, want false", got)
	}
	if got := decode(t, bonus)["is_bonus"]; got != true {
		t.Errorf("is_bonus = %v, want true", got)
	}
}

func TestSavingAQuestionWholeSetsAndKeepsTheBonusFlag(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})
	save := func(flag string) map[string]any {
		t.Helper()
		rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(), `{
			"kind": "text", "points": 5`+flag+`,
			"texts": {"en": {"body_md": "Who did it?"}},
			"answers": [{"match_kind": "exact_ci", "value": "the butler"}]
		}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		return decode(t, rec)
	}

	if got := save(`, "is_bonus": true`)["is_bonus"]; got != true {
		t.Errorf("is_bonus = %v, want true", got)
	}
	if got := save(``)["is_bonus"]; got != true {
		t.Errorf("is_bonus = %v after a save that never mentioned it, want true", got)
	}
}

func TestABonusQuestionInAWinnerContestIsA409(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	c.Scoring = contests.ScoringWinner
	f.stores.Contests.Put(c)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/questions", `{"kind": "text", "points": 4, "is_bonus": true}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "bonus_needs_points" {
		t.Errorf("code = %q, want bonus_needs_points", code)
	}
}

func TestLeavingPointsScoringWithABonusQuestionIsA409(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 4, IsBonus: true, IsVisible: true,
	})

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"scoring": "icpc"}`)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "bonus_needs_points" {
		t.Errorf("code = %q, want bonus_needs_points", code)
	}
}

func TestStaffSeeTheReferenceAnswers(t *testing.T) {
	// They are the authors; the participant view is a separate projection.
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	question := f.addQuestion(t, c.ID)

	saved := f.do(http.MethodPut, questionPath(c.ID, question),
		`{"kind": "text", "points": 5, "answers": [{"match_kind": "exact_ci", "value": "the butler"}]}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("PUT question status = %d, want 200 (%s)", saved.Code, saved.Body.String())
	}

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/questions", "")

	items, _ := decode(t, rec)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("questions listed = %d, want 1 (%s)", len(items), rec.Body.String())
	}
	answers, _ := items[0].(map[string]any)["answers"].([]any)
	if len(answers) != 1 {
		t.Errorf("answers = %v, want the reference answer", answers)
	}
}

func TestAReferenceAnswerWithABrokenPatternIsRejected(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	question := f.addQuestion(t, c.ID)

	rec := f.do(http.MethodPut, questionPath(c.ID, question),
		`{"kind": "text", "points": 5, "answers": [{"match_kind": "regex", "value": "the (butler"}]}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestReorderingMustNameEveryQuestion(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	first := f.addQuestion(t, c.ID)
	f.addQuestion(t, c.ID)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/order",
		`{"order": ["`+first+`"]}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestReorderingPutsTheQuestionsInTheGivenOrder(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	first := f.addQuestion(t, c.ID)
	second := f.addQuestion(t, c.ID)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/order",
		`{"order": ["`+second+`", "`+first+`"]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (%s)", rec.Code, rec.Body.String())
	}

	listed := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/questions", "")
	items, _ := decode(t, listed)["items"].([]any)
	if items[0].(map[string]any)["id"] != second {
		t.Errorf("first question = %v, want %v", items[0].(map[string]any)["id"], second)
	}
}

func TestAQuestionOfAnotherContestIsNotFound(t *testing.T) {
	// The permission was granted for this contest; a question belonging to
	// another must not be reachable through it.
	f := newContestFixture(t)
	mine := f.ownedContest(t, contests.StatusDraft)
	theirs := f.ownedContest(t, contests.StatusDraft)
	victim := f.addQuestion(t, theirs.ID)

	rec := f.do(http.MethodDelete, questionPath(mine.ID, victim), "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
}

func TestQuestionTextRefusesALanguageTheInstallationDoesNotOffer(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	question := f.addQuestion(t, c.ID)

	rec := f.do(http.MethodPut, questionPath(c.ID, question),
		`{"kind": "text", "points": 5, "texts": {"rus": {"body_md": "Кто это сделал?"}}}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func (f *contestFixture) addQuestion(t *testing.T, contestID uuid.UUID) string {
	t.Helper()
	return f.addQuestionWorth(t, contestID, 5)
}

func (f *contestFixture) addQuestionWorth(t *testing.T, contestID uuid.UUID, points int) string {
	t.Helper()

	rec := f.do(http.MethodPost, "/contests/"+contestID.String()+"/questions",
		fmt.Sprintf(`{"kind": "text", "points": %d}`, points))
	if rec.Code != http.StatusCreated {
		t.Fatalf("could not add a question: %d %s", rec.Code, rec.Body.String())
	}
	id, _ := decode(t, rec)["id"].(string)
	return id
}

func questionPath(contestID uuid.UUID, questionID string) string {
	return "/contests/" + contestID.String() + "/questions/" + questionID
}

func TestSavingAQuestionWholeAnswersWithIt(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(), `{
		"kind": "text",
		"points": 8,
		"texts": {"en": {"body_md": "Who did it?"}},
		"answers": [{"match_kind": "exact_ci", "value": "the gardener"}]
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["points"] != float64(8) {
		t.Errorf("points = %v, want 8", body["points"])
	}
}

func TestAQuestionTitleRoundTripsThroughTheEditor(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})
	path := "/contests/" + c.ID.String() + "/questions/" + q.ID.String()

	rec := f.do(http.MethodPut, path, `{
		"kind": "text",
		"points": 5,
		"texts": {"en": {"title": "The culprit", "body_md": "Who did it?"}, "ro": {"body_md": "Cine?"}}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	rec = f.do(http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var got struct {
		Texts map[string]map[string]any `json:"texts"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Texts["en"]["title"] != "The culprit" || got.Texts["en"]["body_md"] != "Who did it?" {
		t.Errorf("en = %v, want its title and body", got.Texts["en"])
	}
	// Always present, so the editor need not tell absent from empty.
	if title, present := got.Texts["ro"]["title"]; !present || title != "" {
		t.Errorf("ro title = %v (present %v), want an empty title", title, present)
	}
}

func TestAnOverlongQuestionTitleIsRefused(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(), `{
		"kind": "text",
		"points": 5,
		"texts": {"en": {"title": "`+strings.Repeat("a", 201)+`", "body_md": "Who did it?"}}
	}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "invalid_request" {
		t.Errorf("code = %q, want invalid_request", code)
	}
}

// TestSavingAQuestionWholePreservesAnUnmentionedPenalty: a save that never
// mentions penalty_pct must not reset it to zero.
func TestSavingAQuestionWholePreservesAnUnmentionedPenalty(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, PenaltyPct: 30, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(), `{
		"kind": "text",
		"points": 8,
		"texts": {"en": {"body_md": "Who did it?"}},
		"answers": [{"match_kind": "exact_ci", "value": "the gardener"}]
	}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec); body["penalty_pct"] != float64(30) {
		t.Errorf("penalty_pct = %v, want 30 (unchanged by a save that never mentioned it)", body["penalty_pct"])
	}
}

func TestSavingAQuestionRefusesAnAnswerTheOptionsDoNotHave(t *testing.T) {
	// Only a whole-question save can compare the answers against the question
	// as it will be.
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(), `{
		"kind": "choice",
		"points": 5,
		"choice_ids": ["a", "b"],
		"answers": [{"match_kind": "exact", "value": "z"}]
	}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestSavingAQuestionNeedsThePermissionToEdit(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedContest(contests.StatusDraft)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/questions/"+q.ID.String(),
		`{"kind": "text", "points": 5}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestTheSupersededQuestionRoutesAreGone(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	q := f.addQuestion(t, c.ID)
	for _, call := range []struct {
		method, path string
		want         int
	}{
		{http.MethodPatch, questionPath(c.ID, q), http.StatusMethodNotAllowed},
		{http.MethodPut, questionPath(c.ID, q) + "/texts", http.StatusNotFound},
	} {
		if rec := f.do(call.method, call.path, `{}`); rec.Code != call.want {
			t.Errorf("%s %s = %d, want %d", call.method, call.path, rec.Code, call.want)
		}
	}
}

// A query string can name a parameter twice, which a body field cannot; the
// delete refuses to pick one rather than guess which version was meant.
func TestAQuestionDeleteNamingTheVersionTwiceIsRefused(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	question := f.addQuestion(t, c.ID)
	stored, _ := f.stores.Contests.ByID(t.Context(), c.ID)
	current := fmt.Sprint(stored.Version)

	rec := f.do(http.MethodDelete, questionPath(c.ID, question)+"?expected_version="+current+"&expected_version="+current, "")

	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Fatalf("status = %d (%s), want 400 invalid_request", rec.Code, rec.Body.String())
	}
	if questions, _ := f.stores.Questions.List(t.Context(), c.ID); len(questions) != 1 {
		t.Error("the refused delete removed the question")
	}
}

// answersPath is the route that corrects a question's reference answers.
func answersPath(q contests.Question) string {
	return questionPath(q.ContestID, q.ID.String()) + "/answers"
}

// choiceQuestionInto stores, in a contest in status, a choice question of
// three options, "a" correct, with two attempts: the publish gate's cap.
func (f *contestFixture) choiceQuestionInto(t *testing.T, status string) contests.Question {
	t.Helper()
	c := f.ownedContest(t, status)
	two := 2
	return f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindChoice, Points: 5, IsVisible: true, MaxAttempts: &two,
		ChoiceIDs: []string{"a", "b", "c"},
		Answers:   []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})
}

func TestCorrectingTheAnswersOfARunningContestAnswersTheQuestion(t *testing.T) {
	f := newContestFixture(t)
	q := f.choiceQuestionInto(t, contests.StatusRunning)

	rec := f.do(http.MethodPut, answersPath(q), `{"answers": [{"match_kind": "exact", "value": "b"}]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var got struct {
		ID                string           `json:"id"`
		Answers           []map[string]any `json:"answers"`
		ChoiceCapExceeded *bool            `json:"choice_cap_exceeded"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != q.ID.String() || len(got.Answers) != 1 || got.Answers[0]["value"] != "b" {
		t.Errorf("body = %+v, want the question with its corrected answer", got)
	}
	if got.ChoiceCapExceeded == nil || *got.ChoiceCapExceeded {
		t.Errorf("choice_cap_exceeded = %v, want false, and always present", got.ChoiceCapExceeded)
	}
	if rec.Header().Get(api.ContestVersionHeader) == "" {
		t.Error("no Contest-Version on the answer, want the version the correction left")
	}
}

// The attempt limit is locked once the contest runs, so a cap the correction
// breaks is the editor's warning, not a refusal.
func TestACorrectionThatBreaksTheChoiceCapSaysSo(t *testing.T) {
	f := newContestFixture(t)
	q := f.choiceQuestionInto(t, contests.StatusFinished)

	rec := f.do(http.MethodPut, answersPath(q),
		`{"answers": [{"match_kind": "exact", "value": "a"}, {"match_kind": "exact", "value": "b"}]}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec); body["choice_cap_exceeded"] != true {
		t.Errorf("choice_cap_exceeded = %v, want true", body["choice_cap_exceeded"])
	}
}

func TestTheAnswersOfAnArchivedContestAreNotEditable(t *testing.T) {
	f := newContestFixture(t)
	q := f.choiceQuestionInto(t, contests.StatusArchived)

	rec := f.do(http.MethodPut, answersPath(q), `{"answers": [{"match_kind": "exact", "value": "b"}]}`)

	if rec.Code != http.StatusConflict || errorCode(t, rec) != "not_editable" {
		t.Errorf("status = %d (%s), want 409 not_editable", rec.Code, rec.Body.String())
	}
}

func TestACorrectedPatternTooComplexToGradeIsUnprocessable(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
	})

	rec := f.do(http.MethodPut, answersPath(q), `{"answers": [{"match_kind": "regex", "value": "(a{0,30}){0,30}b"}]}`)

	if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "answer_pattern_too_complex" {
		t.Errorf("status = %d (%s), want 422 answer_pattern_too_complex", rec.Code, rec.Body.String())
	}
}

// Saving answers compiles text the caller chose, so both routes that do it
// spend one budget of the account, before the body is read and whatever the
// save answers (CLAUDE.md rule 13).
func TestSavingAnswersIsBudgetedPerAccount(t *testing.T) {
	f := newContestFixture(t)
	q := f.choiceQuestionInto(t, contests.StatusRunning)

	var last *httptest.ResponseRecorder
	for range 61 {
		// Each of these is refused, as malformed, and counts all the same.
		last = f.do(http.MethodPut, answersPath(q), `{"answers": `)
	}

	if last.Code != http.StatusTooManyRequests || errorCode(t, last) != "answers_saved_too_often" ||
		last.Header().Get("Retry-After") == "" {
		t.Fatalf("the 61st save: %d %s, want 429 answers_saved_too_often with Retry-After", last.Code, last.Body.String())
	}
	whole := f.do(http.MethodPut, questionPath(q.ContestID, q.ID.String()), `{}`)
	if whole.Code != http.StatusTooManyRequests {
		t.Errorf("saving the whole question after the budget is spent: %d, want 429", whole.Code)
	}
	if rec := f.do(http.MethodGet, questionPath(q.ContestID, q.ID.String()), ""); rec.Code != http.StatusOK {
		t.Errorf("reading the question after the budget is spent: %d, want 200", rec.Code)
	}
}

// An account that may not edit the contest spends nothing: it is refused
// before the budget, and makes no counter.
func TestSavingAnswersWithoutThePermissionSpendsNoBudget(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedContest(contests.StatusRunning)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})

	var last *httptest.ResponseRecorder
	for range 61 {
		last = f.do(http.MethodPut, answersPath(q), `{"answers": [{"match_kind": "exact", "value": "b"}]}`)
	}

	if last.Code != http.StatusForbidden {
		t.Errorf("the 61st save without the permission: %d, want 403", last.Code)
	}
}

func TestCorrectingTheAnswersNeedsThePermissionToEdit(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedContest(contests.StatusRunning)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
	})

	rec := f.do(http.MethodPut, answersPath(q), `{"answers": [{"match_kind": "exact", "value": "b"}]}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

// A body that names no answers would empty the answer key of a question being
// answered; it is refused, with or without a version.
func TestACorrectionWithNoAnswersIsRefusedOnceTheContestRuns(t *testing.T) {
	for name, body := range map[string]func(version string) string{
		"empty body":   func(string) string { return `{}` },
		"version only": func(version string) string { return `{"expected_version": ` + version + `}` },
	} {
		t.Run(name, func(t *testing.T) {
			f := newContestFixture(t)
			q := f.choiceQuestionInto(t, contests.StatusRunning)
			version := f.loadedVersion(t, storedContest(t, f, contests.Contest{ID: q.ContestID}))

			rec := f.do(http.MethodPut, answersPath(q), body(version))

			if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "no_reference_answer" {
				t.Errorf("status = %d (%s), want 422 no_reference_answer", rec.Code, rec.Body.String())
			}
		})
	}
}
