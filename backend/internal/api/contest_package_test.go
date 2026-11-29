package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/api"
	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/participation/participationtest"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/cache"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/logging"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// seedPackagedContest stores a contest with the two things that make the
// package sensitive and the one thing that makes it whole: reference answers,
// a hidden question, and a game script.
func seedPackagedContest(t *testing.T, f *contestFixture) contests.Contest {
	t.Helper()

	c := f.stores.SeedContest(contests.StatusFinished)
	if _, err := f.stores.Stories.Save(t.Context(), c.ID, map[string]string{
		"en": "A body in the stacks.",
	}); err != nil {
		t.Fatalf("seed story: %v", err)
	}
	f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindChoice, Points: 5, IsVisible: true,
		ChoiceIDs: []string{"a", "b"},
		Texts: map[string]contests.QuestionText{
			"en": {Title: "The visitor", BodyMD: "Who came in?", Choices: map[string]string{"a": "The butler", "b": "The gardener"}},
		},
		Answers: []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})
	f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 2, Kind: contests.KindFinal, Points: 10, IsVisible: false,
		Texts:   map[string]contests.QuestionText{"en": {BodyMD: "Who did it?"}},
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "Reginald the butler"}},
	})
	f.stores.Games.Put(c.ID, "CREATE TABLE suspects (id int);")
	return c
}

func TestTheContestPackageCarriesEverythingNeededToAuthorItAgain(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q", got)
	}
	// A download, not a page: nosniff and an attachment disposition, like every
	// other download here.
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "attachment") {
		t.Errorf("Content-Disposition = %q, want an attachment", got)
	}

	body := decode(t, rec)
	if body["format"] != "dbcontest.contest-package" {
		t.Errorf("format = %v", body["format"])
	}
	if body["version"] != float64(1) {
		t.Errorf("version = %v, want 1", body["version"])
	}

	contest, ok := body["contest"].(map[string]any)
	if !ok {
		t.Fatalf("the package carries no contest: %s", rec.Body.String())
	}
	if contest["default_language"] != "en" {
		t.Errorf("default_language = %v", contest["default_language"])
	}
	if langs, _ := contest["languages"].([]any); len(langs) != 1 || langs[0] != "en" {
		t.Errorf("languages = %v", contest["languages"])
	}
	translations, _ := contest["translations"].(map[string]any)
	english, _ := translations["en"].(map[string]any)
	if english["title"] != "The Library Murder" {
		t.Errorf("english title = %v", english["title"])
	}
	if contest["question_mode"] != contests.QuestionModeMulti || contest["timing"] != contests.TimingFixed {
		t.Errorf("contest configuration = %v", contest)
	}

	story, _ := body["story"].(map[string]any)
	if story["en"] != "A body in the stacks." {
		t.Errorf("story = %v", body["story"])
	}

	questions, _ := body["questions"].([]any)
	if len(questions) != 2 {
		t.Fatalf("the package carries %d questions, want 2", len(questions))
	}
	first, _ := questions[0].(map[string]any)
	if first["kind"] != contests.KindChoice {
		t.Errorf("the first question is %v, want the choice one first", first["kind"])
	}
	texts, _ := first["texts"].(map[string]any)
	englishText, _ := texts["en"].(map[string]any)
	if englishText["title"] != "The visitor" || englishText["body_md"] != "Who came in?" {
		t.Errorf("the wording came back as %v, want its title and body", englishText)
	}
	choices, _ := englishText["choices"].(map[string]any)
	if choices["a"] != "The butler" {
		t.Errorf("the choice labels came back as %v", choices)
	}
	answers, _ := first["answers"].([]any)
	if len(answers) != 1 {
		t.Fatalf("the first question carries %d reference answers, want 1", len(answers))
	}
	answer, _ := answers[0].(map[string]any)
	if answer["match_kind"] != contests.MatchExact || answer["value"] != "a" {
		t.Errorf("the reference answer came back as %v", answer)
	}
	// The hidden question is part of the contest, and this file is for the
	// people who wrote it.
	second, _ := questions[1].(map[string]any)
	if second["is_visible"] != false {
		t.Errorf("the hidden question exported as visible: %v", second)
	}
	// An untitled question writes no title key, so the package reads as it did
	// before titles existed.
	secondTexts, _ := second["texts"].(map[string]any)
	secondEnglish, _ := secondTexts["en"].(map[string]any)
	if _, has := secondEnglish["title"]; has || secondEnglish["body_md"] != "Who did it?" {
		t.Errorf("the untitled question's wording came back as %v, want its body and no title key", secondEnglish)
	}

	policy, _ := body["sql_policy"].(map[string]any)
	if policy["mode"] != contests.ModeReadOnly || policy["disk_quota_ratio"] != float64(5) {
		t.Errorf("sql policy = %v", policy)
	}

	game, _ := body["game"].(map[string]any)
	if game["script"] != "CREATE TABLE suspects (id int);" {
		t.Errorf("game = %v", body["game"])
	}
}

// Configuration, so it travels; checked turned off, since the default is also
// what an importer would assume for a missing key.
func TestTheContestPackageCarriesWhetherTheResultDownloadIsOffered(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)
	c.ResultDownload = false
	f.stores.Contests.Put(c)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	contest, _ := decode(t, rec)["contest"].(map[string]any)
	if got, present := contest["result_download"]; !present || got != false {
		t.Errorf("result_download = %v (present: %v), want false", got, present)
	}
}

// Configuration, so it travels; checked turned off, since the default is also
// what an importer would assume for a missing key.
func TestTheContestPackageCarriesWhetherTheSchemaDiagramIsShown(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)
	c.SchemaDiagram = false
	f.stores.Contests.Put(c)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	contest, _ := decode(t, rec)["contest"].(map[string]any)
	if got, present := contest["schema_diagram"]; !present || got != false {
		t.Errorf("schema_diagram = %v (present: %v), want false", got, present)
	}
}

// Additive to format 1: an older reader ignores the key, and a contest with
// none writes the file it wrote before.
func TestTheContestPackageCarriesTheSchemaNotes(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, present := decode(t, rec)["schema_notes"]; present {
		t.Fatalf("a contest with no table descriptions exported the key: %s", rec.Body.String())
	}

	if _, err := f.stores.SchemaNotes.Save(t.Context(), c.ID, map[string]string{"en": "The `suspects` table."}); err != nil {
		t.Fatalf("seed table descriptions: %v", err)
	}
	rec = f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	notes, _ := body["schema_notes"].(map[string]any)
	if len(notes) != 1 || notes["en"] != "The `suspects` table." {
		t.Errorf("schema_notes = %v, want the English text", body["schema_notes"])
	}
	if body["version"] != float64(1) {
		t.Errorf("version = %v, want 1: the key is additive", body["version"])
	}
}

func TestTheContestPackageLeavesLastYearsRunBehind(t *testing.T) {
	// The package is for authoring a contest again, not restoring one.
	// Identifiers, status and the run window describe the old run and would
	// make the file look like a backup, which it is not (no roster, submissions
	// or query log).
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	body := decode(t, rec)
	contest, _ := body["contest"].(map[string]any)
	for _, absent := range []string{"id", "status", "starts_at", "ends_at", "created_at", "updated_at"} {
		if _, present := contest[absent]; present {
			t.Errorf("the package carries %q, which belongs to the run it came from", absent)
		}
	}
	for _, absent := range []string{"participants", "registrations", "submissions", "query_log", "managers"} {
		if _, present := body[absent]; present {
			t.Errorf("the package carries %q, which is not part of authoring a contest", absent)
		}
	}
	// Questions carry no identifiers either: an importer mints its own.
	questions, _ := body["questions"].([]any)
	first, _ := questions[0].(map[string]any)
	if _, present := first["id"]; present {
		t.Error("a packaged question carries the identifier it had last year")
	}
}

func TestTheContestPackageIsBehindContestEditRatherThanContestView(t *testing.T) {
	// The package is a full answer key, so it needs the permission to author
	// answers, not to view (docs/ARCHITECTURE.md §9.1, "A contest package, as JSON"). Asserted on
	// what the route asked the authorizer: rbac grants managers contest.view
	// and contest.edit together, so no status code could tell the two wirings
	// apart.
	spy := &spyAuthorizer{allow: true}
	f := newContestFixtureWith(t, spy)
	c := seedPackagedContest(t, f)

	if rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", ""); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(spy.asked) != 1 || spy.asked[0] != rbac.PermissionContestEdit {
		t.Fatalf("the route asked for %v, want exactly [%s]", spy.asked, rbac.PermissionContestEdit)
	}
	if spy.scope != c.ID {
		t.Fatalf("the permission was checked against %s, want the contest in the URL", spy.scope)
	}
}

func TestAParticipantCannotReachTheAnswerKey(t *testing.T) {
	// No permission and no contest role, which is what a participant has (a
	// registration is not a role). The refusal must carry nothing of the
	// package.
	f := newContestFixture(t)
	c := seedPackagedContest(t, f)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body = %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "butler") {
		t.Fatalf("the refusal carried a reference answer: %s", rec.Body.String())
	}
	if f.stores.Audit.Recorded("contest.package_export") {
		t.Error("a refused export was recorded as one")
	}
}

func TestAContestWithMoreQuestionsThanThePackageHoldsIsRefusedWithItsOwnCode(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := f.stores.SeedContest(contests.StatusDraft)
	for i := range contests.MaxPackageQuestions + 1 {
		f.stores.Questions.Put(contests.Question{
			ContestID: c.ID, Ord: i + 1, Kind: contests.KindText, Points: 1, IsVisible: true,
			Texts: map[string]contests.QuestionText{"en": {BodyMD: "?"}},
		})
	}

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body = %s", rec.Code, rec.Body.String())
	}
	if got := errorCode(t, rec); got != "package_too_large" {
		t.Fatalf("code = %q, want package_too_large", got)
	}
}

// spyAuthorizer records what a route asked of it, so the permission a route
// demands can be asserted rather than inferred from a status code.
type spyAuthorizer struct {
	asked []string
	scope uuid.UUID
	allow bool
}

func (s *spyAuthorizer) Authorize(_ context.Context, _ rbac.Identity, permission string, contestID uuid.UUID) error {
	s.asked = append(s.asked, permission)
	s.scope = contestID
	if s.allow {
		return nil
	}
	return rbac.ErrForbidden
}

// newContestFixtureWith mounts the contest endpoints against a supplied
// authorizer.
func newContestFixtureWith(t *testing.T, authorizer auth.Authorizer) *contestFixture {
	t.Helper()

	stores := conteststest.NewFixture()
	actor := stores.Users.Add(users.User{
		Login: "organizer", FullName: "Organizer", Status: users.StatusActive,
	})

	c := cache.NewMemory(1000)
	t.Cleanup(func() { _ = c.Close() })

	log := logging.New("error", io.Discard)
	sessions := auth.NewSessionStore(c, time.Hour)
	token, err := sessions.Create(t.Context(), auth.Principal{UserID: actor.ID, Login: actor.Login})
	if err != nil {
		t.Fatalf("session Create() returned error: %v", err)
	}

	mw := auth.NewMiddleware(auth.MiddlewareConfig{
		Sessions: sessions, Users: stores.Users, Authorizer: authorizer,
		Cookies: auth.NewCookieWriter(false), Logger: log,
	})

	router := chi.NewRouter()
	api.NewContestsHandler(stores.Service, auth.NewLimiter(c), mw, log, "en", &droppedTables{}).Mount(router)

	return &contestFixture{
		router:   router,
		service:  stores.Service,
		stores:   stores,
		sessions: sessions,
		actor:    actor,
		cookie:   &http.Cookie{Name: sessionName, Value: token},
	}
}

// The two export routes are registered by different modules (ContestsHandler's
// subtree and a flat ParticipantHandler path), and chi silently lets one of two
// overlapping paths win instead of failing, so the assembled router is probed.
func TestBothExportRoutesSurviveBeingMountedTogether(t *testing.T) {
	stores := conteststest.NewFixture()
	actor := stores.Users.Add(users.User{
		Login: "student", FullName: "Student", Status: users.StatusActive,
	})

	memory := cache.NewMemory(1000)
	t.Cleanup(func() { _ = memory.Close() })

	log := logging.New("error", io.Discard)
	sessions := auth.NewSessionStore(memory, time.Hour)
	token, err := sessions.Create(t.Context(), auth.Principal{UserID: actor.ID, Login: actor.Login})
	if err != nil {
		t.Fatalf("session Create() returned error: %v", err)
	}
	mw := auth.NewMiddleware(auth.MiddlewareConfig{
		Sessions: sessions, Users: stores.Users, Authorizer: rbac.New(noRoles{}),
		Cookies: auth.NewCookieWriter(false), Logger: log,
	})

	router := chi.NewRouter()
	api.NewContestsHandler(stores.Service, auth.NewLimiter(memory), mw, log, "en", &droppedTables{}).Mount(router)
	// Nobody is on the roster, so every play route refuses as not_a_participant.
	nobody := api.Participation{Admitter: participationtest.NewAdmitter(participationtest.NewRoster(), nil, nil), Reads: &readBudget{}}
	api.NewParticipantHandler(nobody, contests.NewReader(stores.Stories, stores.SchemaNotes, stores.Questions, conteststest.NewAttempts(stores.Submissions), nil),
		&fakeHistory{}, &fakeSubmitter{}, answerRate(memory, fixtureAnswersPerMinute), mw, log, "en").Mount(router)

	contestID := uuid.New().String()
	for _, tc := range []struct{ name, path string }{
		{"the contest package", "/contests/" + contestID + "/export"},
		{"the participant's query log as CSV", "/contests/" + contestID + "/play/log.csv"},
		// The paged read beside it, which the .csv suffix must not have
		// shadowed.
		{"the participant's query log as a page", "/contests/" + contestID + "/play/log"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: sessionName, Value: token})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code == http.StatusNotFound {
			t.Errorf("%s answered 404: the route is not reachable once both modules are mounted", tc.name)
		}
	}
}

// Configuration, so it travels with the contest.
func TestTheContestPackageCarriesThePrizePlaces(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)
	c.PrizePlaces = contests.PrizePlaces{First: 1, Second: 2, Third: 3}
	f.stores.Contests.Put(c)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	contest, _ := decode(t, rec)["contest"].(map[string]any)
	places, _ := contest["prize_places"].(map[string]any)
	if places["first"] != float64(1) || places["second"] != float64(2) || places["third"] != float64(3) {
		t.Errorf("prize_places = %v, want 1/2/3", contest["prize_places"])
	}
}

// Additive to format 1, like the title: only a bonus question writes the key.
func TestTheContestPackageMarksABonusQuestion(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)
	c := seedPackagedContest(t, f)
	f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 3, Kind: contests.KindText, Points: 4, IsBonus: true, IsVisible: true,
		Texts:   map[string]contests.QuestionText{"en": {BodyMD: "Which book was moved?"}},
		Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the atlas"}},
	})

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/export", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	questions, _ := decode(t, rec)["questions"].([]any)
	if len(questions) != 3 {
		t.Fatalf("questions = %v, want three", questions)
	}
	for i, want := range []any{nil, nil, true} {
		q, _ := questions[i].(map[string]any)
		if got := q["is_bonus"]; got != want {
			t.Errorf("question %d is_bonus = %v, want %v", i+1, got, want)
		}
	}
}
