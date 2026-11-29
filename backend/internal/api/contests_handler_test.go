package api_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/api"
	"github.com/devrdn/olymp-db-platform/backend/internal/audit"
	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests/conteststest"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/cache"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/logging"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/storage/storagetest"
	"github.com/devrdn/olymp-db-platform/backend/internal/postgres"
	"github.com/devrdn/olymp-db-platform/backend/internal/provisioning"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// contestFixture mounts the contest endpoints behind a session for an account
// holding the given installation-wide permissions.
type contestFixture struct {
	router   http.Handler
	service  *contests.Service
	stores   *conteststest.Fixture
	sessions *auth.SessionStore
	actor    users.User
	cookie   *http.Cookie
	// tables records every contest whose cached standings the handler dropped.
	tables *droppedTables
	logs   *logBuffer
}

func newContestFixture(t *testing.T, permissions ...string) *contestFixture {
	t.Helper()
	return newContestFixtureDenying(t, "", permissions...)
}

// newContestFixtureDenying refuses one permission on every contest, whatever
// the role: the real authoriser cannot express a role that sees a contest but
// may not monitor it.
func newContestFixtureDenying(t *testing.T, denied string, permissions ...string) *contestFixture {
	t.Helper()
	return newContestFixtureAuthz(t, func(inner auth.Authorizer) auth.Authorizer {
		return denying{inner: inner, denied: denied}
	}, permissions...)
}

func newContestFixtureAuthz(t *testing.T, wrap func(auth.Authorizer) auth.Authorizer, permissions ...string) *contestFixture {
	t.Helper()

	stores := conteststest.NewFixture()
	stores.Users.GrantRole("staff", permissions...)
	actor := stores.Users.Add(users.User{
		Login: "organizer", FullName: "Organizer", Status: users.StatusActive, Roles: []string{"staff"},
	})

	c := cache.NewMemory(1000)
	t.Cleanup(func() { _ = c.Close() })

	logs := &logBuffer{}
	log := logging.New("error", logs)
	sessions := auth.NewSessionStore(c, time.Hour)
	token, err := sessions.Create(t.Context(), auth.Principal{UserID: actor.ID, Login: actor.Login})
	if err != nil {
		t.Fatalf("session Create() returned error: %v", err)
	}

	mw := auth.NewMiddleware(auth.MiddlewareConfig{
		Sessions: sessions, Users: stores.Users,
		Authorizer: wrap(rbac.New(contestRoles{stores})),
		Cookies:    auth.NewCookieWriter(false), Logger: log,
	})

	router := chi.NewRouter()
	tables := &droppedTables{}
	api.NewContestsHandler(stores.Service, auth.NewLimiter(c), mw, log, "en", tables).Mount(router)

	return &contestFixture{
		router:   router,
		service:  stores.Service,
		stores:   stores,
		sessions: sessions,
		actor:    actor,
		cookie:   &http.Cookie{Name: sessionName, Value: token},
		tables:   tables,
		logs:     logs,
	}
}

// denying refuses one permission on every contest and asks inner about the rest.
type denying struct {
	inner  auth.Authorizer
	denied string
}

func (d denying) Authorize(ctx context.Context, id rbac.Identity, permission string, contestID uuid.UUID) error {
	if permission == d.denied {
		return rbac.ErrForbidden
	}
	return d.inner.Authorize(ctx, id, permission, contestID)
}

// failing cannot decide one permission: the role lookup behind it failed.
type failing struct {
	inner      auth.Authorizer
	permission string
}

func (f failing) Authorize(ctx context.Context, id rbac.Identity, permission string, contestID uuid.UUID) error {
	if permission == f.permission {
		return errors.New("role lookup failed")
	}
	return f.inner.Authorize(ctx, id, permission, contestID)
}

// contestRoles resolves a contest role out of the in-memory staff store, so
// authorisation in these tests runs the real two-level check.
type contestRoles struct {
	stores *conteststest.Fixture
}

func (r contestRoles) ContestRole(ctx context.Context, userID, contestID uuid.UUID) (rbac.ContestRole, error) {
	m, err := r.stores.Managers.Get(ctx, contestID, userID)
	if err != nil {
		return rbac.RoleNone, nil
	}
	return m.Role, nil
}

func (f *contestFixture) do(method, path, body string) *httptest.ResponseRecorder {
	return f.doAs(f.cookie, method, path, body)
}

// doAs is do with another session.
func (f *contestFixture) doAs(cookie *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bodyReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not JSON: %v (%s)", err, rec.Body.String())
	}
	return body
}

func (f *contestFixture) ownedContest(t *testing.T, status string) contests.Contest {
	t.Helper()
	c := f.stores.SeedContest(status)
	if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
		ContestID: c.ID, UserID: f.actor.ID, Role: rbac.RoleOwner, GrantedBy: f.actor.ID,
	}); err != nil {
		t.Fatalf("Grant() returned error: %v", err)
	}
	return c
}

func TestCreatingAContestReturnsIt(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)

	rec := f.do(http.MethodPost, "/contests", `{
		"languages": [{"code": "en", "is_default": true}],
		"translations": {"en": {"title": "The Library Murder"}}
	}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["status"] != contests.StatusDraft {
		t.Errorf("status = %v, want draft", body["status"])
	}
}

func TestCreatingAContestNeedsThePermission(t *testing.T) {
	f := newContestFixture(t)

	rec := f.do(http.MethodPost, "/contests", `{}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestReadingAContestNeedsToStaffIt(t *testing.T) {
	// An organizer who did not create this contest may not read its answers.
	f := newContestFixture(t, rbac.PermissionContestCreate)
	other := f.stores.SeedContest(contests.StatusDraft)

	rec := f.do(http.MethodGet, "/contests/"+other.ID.String(), "")

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
}

func TestStaffSeeEveryTranslationOfTheirContest(t *testing.T) {
	// They author them, so the editor needs every translation, not the
	// negotiated one.
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	if err := f.service.SetLanguages(t.Context(), f.actor.ID, c.ID, nil,
		[]contests.ContestLanguage{{Code: "en", IsDefault: true}, {Code: "ro"}}); err != nil {
		t.Fatalf("SetLanguages() returned error: %v", err)
	}
	if err := f.service.SetTranslations(t.Context(), f.actor.ID, c.ID, nil, []contests.Translation{
		{Lang: "en", Title: "The Library Murder"},
		{Lang: "ro", Title: "Crima din bibliotecă"},
	}); err != nil {
		t.Fatalf("SetTranslations() returned error: %v", err)
	}

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	translations, ok := decode(t, rec)["translations"].(map[string]any)
	if !ok || len(translations) != 2 {
		t.Errorf("translations = %v, want both languages", translations)
	}
}

// The workspace offers its monitoring tab from this field alone.
func TestReadingAContestSaysWhetherTheViewerMayMonitorIt(t *testing.T) {
	t.Run("the owner may", func(t *testing.T) {
		f := newContestFixture(t)
		c := f.ownedContest(t, contests.StatusDraft)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if got := decode(t, rec)["may_monitor"]; got != true {
			t.Errorf("may_monitor = %v, want true", got)
		}
	})

	t.Run("an administrator of every contest may", func(t *testing.T) {
		f := newContestFixture(t, rbac.PermissionContestAdminAll)
		c := f.stores.SeedContest(contests.StatusDraft)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if got := decode(t, rec)["may_monitor"]; got != true {
			t.Errorf("may_monitor = %v, want true", got)
		}
	})

	// The field decides one tab; a failure to decide it must not cost the
	// whole contest page.
	t.Run("a decision that could not be made is a no, not a 500", func(t *testing.T) {
		f := newContestFixtureAuthz(t, func(inner auth.Authorizer) auth.Authorizer {
			return failing{inner: inner, permission: rbac.PermissionContestMonitor}
		})
		c := f.ownedContest(t, contests.StatusDraft)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if got, ok := decode(t, rec)["may_monitor"]; !ok || got != false {
			t.Errorf("may_monitor = %v (present %v), want false", got, ok)
		}
	})

	t.Run("staff without the permission may not", func(t *testing.T) {
		f := newContestFixtureDenying(t, rbac.PermissionContestMonitor)
		c := f.ownedContest(t, contests.StatusDraft)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if got, ok := decode(t, rec)["may_monitor"]; !ok || got != false {
			t.Errorf("may_monitor = %v (present %v), want false", got, ok)
		}
	})
}

// The workspace offers its tab of questions to the organisers from this field
// alone.
func TestReadingAContestSaysWhetherTheViewerMayAnswerItsQuestions(t *testing.T) {
	t.Run("the owner may", func(t *testing.T) {
		f := newContestFixture(t)
		c := f.ownedContest(t, contests.StatusRunning)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if got := decode(t, rec)["may_clarify"]; got != true {
			t.Errorf("may_clarify = %v, want true", got)
		}
	})

	t.Run("a decision that could not be made is a no, not a 500", func(t *testing.T) {
		f := newContestFixtureAuthz(t, func(inner auth.Authorizer) auth.Authorizer {
			return failing{inner: inner, permission: rbac.PermissionContestClarify}
		})
		c := f.ownedContest(t, contests.StatusRunning)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if got, ok := decode(t, rec)["may_clarify"]; !ok || got != false {
			t.Errorf("may_clarify = %v (present %v), want false", got, ok)
		}
	})

	t.Run("staff without the permission may not", func(t *testing.T) {
		f := newContestFixtureDenying(t, rbac.PermissionContestClarify)
		c := f.ownedContest(t, contests.StatusRunning)

		rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

		if got, ok := decode(t, rec)["may_clarify"]; !ok || got != false {
			t.Errorf("may_clarify = %v (present %v), want false", got, ok)
		}
	})
}

func TestListingAnswersInTheRequestedLanguage(t *testing.T) {
	// The title lives only in the translations, so a listing has to negotiate
	// one (§6.2).
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	// The contest has to offer the language, not merely have text in it, or a
	// Romanian title could sit over an English story.
	if err := f.service.SetLanguages(t.Context(), f.actor.ID, c.ID, nil,
		[]contests.ContestLanguage{{Code: "en", IsDefault: true}, {Code: "ro"}}); err != nil {
		t.Fatalf("SetLanguages() returned error: %v", err)
	}
	if err := f.service.SetTranslations(t.Context(), f.actor.ID, c.ID, nil, []contests.Translation{
		{Lang: "en", Title: "The Library Murder"},
		{Lang: "ro", Title: "Crima din bibliotecă"},
	}); err != nil {
		t.Fatalf("SetTranslations() returned error: %v", err)
	}

	rec := f.do(http.MethodGet, "/contests?lang=ro", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	items, _ := decode(t, rec)["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("no contests listed: %s", rec.Body.String())
	}
	first, _ := items[0].(map[string]any)
	if first["title"] != "Crima din bibliotecă" {
		t.Errorf("title = %v, want the Romanian one", first["title"])
	}
}

func TestListingFallsBackWhenTheRequestedLanguageIsMissing(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)
	c := f.ownedContest(t, contests.StatusDraft)
	if err := f.service.SetTranslations(t.Context(), f.actor.ID, c.ID, nil, []contests.Translation{
		{Lang: "en", Title: "The Library Murder"},
	}); err != nil {
		t.Fatalf("SetTranslations() returned error: %v", err)
	}

	rec := f.do(http.MethodGet, "/contests?lang=ru", "")

	items, _ := decode(t, rec)["items"].([]any)
	first, _ := items[0].(map[string]any)
	if first["title"] != "The Library Murder" {
		t.Errorf("title = %v, want the fallback language", first["title"])
	}
	if first["lang"] != "en" {
		t.Errorf("lang = %v, want the language actually served", first["lang"])
	}
}

// The play screen opens under a timer and already reads this listing, so the
// cover rides on it rather than costing a round trip (docs/design/SPEC.md §10).
func TestListingCarriesTheCoverAContestWears(t *testing.T) {
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	c := f.stores.SeedContest(contests.StatusPublished)
	c.Enrollment = contests.EnrollmentOpen
	c.CoverHash = "9f86d081884c7d65"
	c.CoverAttribution = "Photo: A. Organiser, CC BY 4.0"
	f.stores.Contests.Put(c)

	rec := f.asked(t, "/contests?scope=participant", cookie)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	items, _ := decode(t, rec)["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("no contests listed: %s", rec.Body.String())
	}
	first, _ := items[0].(map[string]any)
	if first["cover_hash"] != "9f86d081884c7d65" {
		t.Errorf("cover_hash = %v, want the hash the cover was stored under", first["cover_hash"])
	}
	if first["cover_attribution"] != "Photo: A. Organiser, CC BY 4.0" {
		t.Errorf("cover_attribution = %v, want the credit line the picture is published with",
			first["cover_attribution"])
	}
}

// The play screen offers the database reset only where writing is allowed,
// and a participant may not read the staff-only policy.
func TestListingCarriesTheModeOfAContestsPolicy(t *testing.T) {
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	writing := f.stores.SeedContest(contests.StatusPublished)
	writing.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(writing)
	policy := contests.DefaultSQLPolicy(writing.ID)
	policy.Mode = contests.ModeReadWrite
	if err := f.stores.Policies.Save(context.Background(), policy); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	reading := f.stores.SeedContest(contests.StatusPublished)
	reading.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(reading)

	rec := f.asked(t, "/contests?scope=participant", cookie)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	items, _ := decode(t, rec)["items"].([]any)
	modes := map[any]any{}
	for _, item := range items {
		row, _ := item.(map[string]any)
		modes[row["id"]] = row["sql_mode"]
	}
	if got := modes[writing.ID.String()]; got != contests.ModeReadWrite {
		t.Errorf("sql_mode = %v, want %q", got, contests.ModeReadWrite)
	}
	if got := modes[reading.ID.String()]; got != contests.ModeReadOnly {
		t.Errorf("sql_mode = %v for a contest left at the default, want %q", got, contests.ModeReadOnly)
	}
}

// No empty strings on every row of a register that shows no pictures
// (docs/design/SPEC.md §10).
func TestListingSaysNothingAboutTheCoverOfAContestThatWearsADrawnOne(t *testing.T) {
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	open := f.stores.SeedContest(contests.StatusPublished)
	open.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(open)

	rec := f.asked(t, "/contests?scope=participant", cookie)

	items, _ := decode(t, rec)["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("no contests listed: %s", rec.Body.String())
	}
	first, _ := items[0].(map[string]any)
	if got, ok := first["cover_hash"]; ok {
		t.Errorf("cover_hash = %v, want it absent for a contest with no uploaded picture", got)
	}
	if got, ok := first["cover_attribution"]; ok {
		t.Errorf("cover_attribution = %v, want it absent for a contest with no uploaded picture", got)
	}
}

func TestPublishCheckListsWhatIsMissing(t *testing.T) {
	// The constructor screen shows the remaining work rather than making an
	// organizer discover it by being refused.
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/publish-check", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["ready"] != false {
		t.Errorf("ready = %v, want false", body["ready"])
	}
	problems, _ := body["problems"].([]any)
	if len(problems) == 0 {
		t.Errorf("problems = %v, want the missing story and questions named", problems)
	}
}

// The interface's publish-gate report translates this code in every locale.
func TestPublishCheckNamesAGameThatIsNotBuilt(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedPublishableContest()
	if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
		ContestID: c.ID, UserID: f.actor.ID, Role: rbac.RoleOwner, GrantedBy: f.actor.ID,
	}); err != nil {
		t.Fatalf("Grant() returned error: %v", err)
	}
	f.stores.Games.Unbuilt(c.ID)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String()+"/publish-check", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	problems, _ := body["problems"].([]any)
	if body["ready"] != false || len(problems) != 1 {
		t.Fatalf("ready = %v, problems = %v, want not ready with the game as the only problem", body["ready"], problems)
	}
	if code := problems[0].(map[string]any)["code"]; code != "no_game" {
		t.Errorf("problem code = %v, want no_game", code)
	}
}

func TestPublishingAnIncompleteContestIsRefusedWithItsReasons(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/status", `{"status": "published"}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "not_publishable" {
		t.Errorf("error code = %q, want not_publishable", code)
	}
	// The shared table answers the same status and code without the problems,
	// so this checks that ContestsHandler.fail handles the typed error first.
	problems, _ := decode(t, rec)["problems"].([]any)
	if len(problems) == 0 {
		t.Errorf("problems = %v, want the missing story and questions named (%s)", problems, rec.Body.String())
	}
}

func TestAnImpossibleTransitionIsAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/status", `{"status": "running"}`)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
}

func TestEditingAFinishedContestIsAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
}

// versionGuardedSave is a save that takes expected_version, on a contest in
// status. request readies the contest for it (a question to edit, say) and
// returns the save: its method, its path past the contest's and its own
// fields, which landed reads back from the stores. inQuery says the version
// travels in the query string, as on a delete, whose body a proxy may drop.
type versionGuardedSave struct {
	name    string
	status  string
	inQuery bool
	request func(t *testing.T, f *contestFixture, c contests.Contest) (method, path, ours string)
	landed  func(t *testing.T, f *contestFixture, c contests.Contest) bool
}

// send makes the save carrying version, the raw JSON value, or none when "".
func (save versionGuardedSave) send(f *contestFixture, c contests.Contest, method, path, ours, version string) *httptest.ResponseRecorder {
	path = "/contests/" + c.ID.String() + path
	if !save.inQuery {
		return f.do(method, path, bodyOf(version, ours))
	}
	if version != "" {
		path += "?expected_version=" + url.QueryEscape(version)
	}
	return f.do(method, path, bodyOf("", ours))
}

// fixed is the request of a save that needs nothing readied.
func fixed(method, path, ours string) func(*testing.T, *contestFixture, contests.Contest) (string, string, string) {
	return func(*testing.T, *contestFixture, contests.Contest) (string, string, string) {
		return method, path, ours
	}
}

func storedContest(t *testing.T, f *contestFixture, c contests.Contest) contests.Contest {
	t.Helper()
	stored, err := f.stores.Contests.ByID(t.Context(), c.ID)
	if err != nil {
		t.Fatalf("ByID() = %v", err)
	}
	return stored
}

func storedQuestions(t *testing.T, f *contestFixture, c contests.Contest) []contests.Question {
	t.Helper()
	questions, err := f.stores.Questions.List(t.Context(), c.ID)
	if err != nil {
		t.Fatalf("List() = %v", err)
	}
	return questions
}

// versionGuardedSaves are every save of the contests handler that takes
// expected_version and moves the version: the three of the contest row, and
// every edit of its content. A rejudge's apply takes it too but leaves the
// version alone, so rejudge_handler_test.go holds its refusal. The game's two
// typed saves are gameTypedSaves, on the game handler; a guarded route on
// another handler needs a table of its own.
var versionGuardedSaves = []versionGuardedSave{
	{
		name: "settings", status: contests.StatusDraft,
		request: fixed(http.MethodPatch, "", `"question_mode": "single"`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedContest(t, f, c).QuestionMode == contests.QuestionModeSingle
		},
	},
	{
		name: "prize places", status: contests.StatusFinished,
		request: fixed(http.MethodPut, "/prize-places", `"first": 1, "second": 2, "third": 3`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedContest(t, f, c).PrizePlaces == contests.PrizePlaces{First: 1, Second: 2, Third: 3}
		},
	},
	{
		name: "archive settings", status: contests.StatusFinished,
		request: fixed(http.MethodPut, "/archive-settings", `"visibility": "open", "archive_tasks": true`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			stored := storedContest(t, f, c)
			return stored.Visibility == contests.VisibilityOpen && stored.ArchiveTasks
		},
	},
	{
		name: "title", status: contests.StatusDraft,
		request: fixed(http.MethodPut, "/translations", `"translations": {"en": {"title": "The Second Case"}}`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedContest(t, f, c).Translations["en"].Title == "The Second Case"
		},
	},
	{
		name: "languages", status: contests.StatusDraft,
		request: fixed(http.MethodPut, "/languages",
			`"languages": [{"code": "en", "is_default": true}, {"code": "ro", "is_default": false}]`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return len(storedContest(t, f, c).Languages) == 2
		},
	},
	{
		name: "story", status: contests.StatusDraft,
		request: fixed(http.MethodPut, "/story", `"translations": {"en": "A body in the stacks."}`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			story, err := f.stores.Stories.ByContest(t.Context(), c.ID)
			return err == nil && story.Bodies["en"] == "A body in the stacks."
		},
	},
	{
		name: "schema notes", status: contests.StatusDraft,
		request: fixed(http.MethodPut, "/schema-notes", `"translations": {"en": "One row per suspect."}`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			notes, err := f.stores.SchemaNotes.ByContest(t.Context(), c.ID)
			return err == nil && notes.Bodies["en"] == "One row per suspect."
		},
	},
	{
		name: "sql policy", status: contests.StatusDraft,
		request: fixed(http.MethodPut, "/sql-policy", `"mode": "read_write", "writable_tables": ["notes"], "disk_quota_ratio": 2`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			policy, err := f.stores.Policies.ByContest(t.Context(), c.ID)
			return err == nil && policy.Mode == contests.ModeReadWrite
		},
	},
	{
		name: "question added", status: contests.StatusDraft,
		request: fixed(http.MethodPost, "/questions", `"kind": "text", "points": 5`),
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return len(storedQuestions(t, f, c)) == 1
		},
	},
	{
		name: "question saved", status: contests.StatusDraft,
		request: func(t *testing.T, f *contestFixture, c contests.Contest) (string, string, string) {
			return http.MethodPut, "/questions/" + f.addQuestion(t, c.ID), `"kind": "text", "points": 9`
		},
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedQuestions(t, f, c)[0].Points == 9
		},
	},
	{
		name: "answers corrected", status: contests.StatusRunning,
		request: func(t *testing.T, f *contestFixture, c contests.Contest) (string, string, string) {
			q := f.stores.Questions.Put(contests.Question{
				ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 5, IsVisible: true,
				Answers: []contests.Answer{{MatchKind: contests.MatchExactCI, Value: "the butler"}},
			})
			return http.MethodPut, "/questions/" + q.ID.String() + "/answers",
				`"answers": [{"match_kind": "exact_ci", "value": "the gardener"}]`
		},
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedQuestions(t, f, c)[0].Answers[0].Value == "the gardener"
		},
	},
	{
		name: "question deleted", status: contests.StatusDraft, inQuery: true,
		request: func(t *testing.T, f *contestFixture, c contests.Contest) (string, string, string) {
			return http.MethodDelete, "/questions/" + f.addQuestion(t, c.ID), ""
		},
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return len(storedQuestions(t, f, c)) == 0
		},
	},
	{
		name: "questions reordered", status: contests.StatusDraft,
		request: func(t *testing.T, f *contestFixture, c contests.Contest) (string, string, string) {
			first, second := f.addQuestionWorth(t, c.ID, 1), f.addQuestionWorth(t, c.ID, 2)
			return http.MethodPut, "/questions/order", `"order": ["` + second + `", "` + first + `"]`
		},
		landed: func(t *testing.T, f *contestFixture, c contests.Contest) bool {
			return storedQuestions(t, f, c)[0].Points == 2
		},
	},
}

// bodyOf is a save's body: its own fields, with expected_version unless
// version is "".
func bodyOf(version, ours string) string {
	var fields []string
	if version != "" {
		fields = append(fields, `"expected_version": `+version)
	}
	if ours != "" {
		fields = append(fields, ours)
	}
	if len(fields) == 0 {
		return ""
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// loadedVersion is the version a screen reading the contest is handed.
func (f *contestFixture) loadedVersion(t *testing.T, c contests.Contest) string {
	t.Helper()
	loaded := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")
	if loaded.Code != http.StatusOK {
		t.Fatalf("GET status = %d (%s)", loaded.Code, loaded.Body.String())
	}
	version, present := decode(t, loaded)["version"].(float64)
	if !present {
		t.Fatalf("the contest carries no version: %s", loaded.Body.String())
	}
	return strconv.FormatFloat(version, 'f', -1, 64)
}

// colleagueSaved moves the contest's version, as a colleague's save does.
func (f *contestFixture) colleagueSaved(t *testing.T, c contests.Contest) {
	t.Helper()
	stored := storedContest(t, f, c)
	stored.Version++
	f.stores.Contests.Put(stored)
}

func succeeded(rec *httptest.ResponseRecorder) bool {
	return rec.Code >= 200 && rec.Code < 300
}

// A form sends back the version it was loaded at, so a save made after
// somebody else's is refused rather than written over it.
func TestASaveDecidedAgainstAnOlderVersionIsAConflict(t *testing.T) {
	for _, save := range versionGuardedSaves {
		t.Run(save.name, func(t *testing.T) {
			f := newContestFixture(t)
			c := f.ownedContest(t, save.status)
			method, path, ours := save.request(t, f, c)
			version := f.loadedVersion(t, c)
			f.colleagueSaved(t, c)

			rec := save.send(f, c, method, path, ours, version)

			if rec.Code != http.StatusConflict || errorCode(t, rec) != "contest_changed" {
				t.Fatalf("status = %d (%s), want 409 contest_changed", rec.Code, rec.Body.String())
			}
			if answered := rec.Header().Get(api.ContestVersionHeader); answered != "" {
				t.Errorf("Contest-Version = %q on a refusal, want none: nothing was stored", answered)
			}
			if save.landed(t, f, c) {
				t.Error("the stale save landed")
			}
		})
	}
}

// The answer names the version the save left the contest at (ContestVersionHeader).
func TestASaveCarryingTheCurrentVersionIsApplied(t *testing.T) {
	for _, save := range versionGuardedSaves {
		t.Run(save.name, func(t *testing.T) {
			f := newContestFixture(t)
			c := f.ownedContest(t, save.status)
			method, path, ours := save.request(t, f, c)
			version := f.loadedVersion(t, c)

			rec := save.send(f, c, method, path, ours, version)

			if !succeeded(rec) {
				t.Fatalf("status = %d (%s), want it saved", rec.Code, rec.Body.String())
			}
			moved := f.loadedVersion(t, c)
			if moved == version {
				t.Errorf("version = %s, want one past %s", moved, version)
			}
			if answered := rec.Header().Get(api.ContestVersionHeader); answered != moved {
				t.Errorf("Contest-Version = %q, want the stored %s", answered, moved)
			}
			if !save.landed(t, f, c) {
				t.Error("the save did not land")
			}
		})
	}
}

// A malformed expected version is refused as malformed, never read as absent,
// which would save over whatever is stored. Zero and negative numbers are
// compared like any version: zero is a never-written row's (the column
// default), so each case moves the version first and both are then stale. A
// version ahead of the stored one is refused as well: only the stored one
// saves.
func TestTheExpectedVersionOfASaveIsReadStrictly(t *testing.T) {
	const ahead = "the stored version + 1"
	for _, save := range versionGuardedSaves {
		for raw, want := range map[string]struct {
			status int
			code   string
		}{
			`"1"`:                 {http.StatusBadRequest, "invalid_request"},
			`"abc"`:               {http.StatusBadRequest, "invalid_request"},
			`1.5`:                 {http.StatusBadRequest, "invalid_request"},
			`9223372036854775808`: {http.StatusBadRequest, "invalid_request"},
			`0`:                   {http.StatusConflict, "contest_changed"},
			`-1`:                  {http.StatusConflict, "contest_changed"},
			ahead:                 {http.StatusConflict, "contest_changed"},
		} {
			t.Run(save.name+" "+raw, func(t *testing.T) {
				f := newContestFixture(t)
				c := f.ownedContest(t, save.status)
				method, path, ours := save.request(t, f, c)
				f.colleagueSaved(t, c)
				if raw == ahead {
					raw = strconv.FormatInt(storedContest(t, f, c).Version+1, 10)
				}

				rec := save.send(f, c, method, path, ours, raw)

				if rec.Code != want.status || errorCode(t, rec) != want.code {
					t.Errorf("status = %d (%s), want %d %s", rec.Code, rec.Body.String(), want.status, want.code)
				}
				if save.landed(t, f, c) {
					t.Error("a refused save landed")
				}
			})
		}
	}
}

// A query string has malformations a JSON body cannot: an escape that does not
// decode, a stray separator, a plus read as a space, a misspelt or differently
// cased name, a parameter the route does not take. Each is refused, never read
// as no version at all, which would delete over whatever is stored.
func TestTheQueryOfAGuardedSaveIsReadStrictly(t *testing.T) {
	for _, save := range versionGuardedSaves {
		if !save.inQuery {
			continue
		}
		for _, query := range []string{
			"expected_version=%zz",
			"expected_version=1;x",
			"expected_version=+7",
			"expected_version=%207",
			"Expected_Version=1",
			"expected_versoin=1",
			"expected_version=1&confirm=yes",
		} {
			t.Run(save.name+" "+query, func(t *testing.T) {
				f := newContestFixture(t)
				c := f.ownedContest(t, save.status)
				method, path, ours := save.request(t, f, c)
				f.colleagueSaved(t, c)

				rec := f.do(method, "/contests/"+c.ID.String()+path+"?"+query, bodyOf("", ours))

				if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
					t.Errorf("status = %d (%s), want 400 invalid_request", rec.Code, rec.Body.String())
				}
				if save.landed(t, f, c) {
					t.Error("a refused save landed")
				}
			})
		}
	}
}

// Null is the field left out: the guard is the client's to opt into.
func TestASaveWithANullExpectedVersionSavesOverWhateverIsStored(t *testing.T) {
	for _, save := range versionGuardedSaves {
		for _, version := range []string{"null", ""} {
			t.Run(save.name+" "+cmp.Or(version, "absent"), func(t *testing.T) {
				f := newContestFixture(t)
				c := f.ownedContest(t, save.status)
				method, path, ours := save.request(t, f, c)
				f.colleagueSaved(t, c)

				rec := save.send(f, c, method, path, ours, version)

				if !succeeded(rec) {
					t.Fatalf("status = %d (%s), want it saved", rec.Code, rec.Body.String())
				}
				if !save.landed(t, f, c) {
					t.Error("the save did not land")
				}
			})
		}
	}
}

// The game's template is being built, so the draft can go once the build
// finishes: the organiser's to wait for, not an outage.
func TestDeletingADraftWhoseGameIsBeingBuiltIsAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	f.stores.Games.DropErr = fmt.Errorf("mark the template dropped: %w", provisioning.ErrBuildInProgress)

	rec := f.do(http.MethodDelete, "/contests/"+c.ID.String(), "")

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "build_in_progress" {
		t.Errorf("error code = %q, want build_in_progress", code)
	}
}

// A database of the draft still has a connection open: the draft was not
// deleted, and the organiser tries again once the connection has gone. That
// connection is the Query Runner's, not one the organiser can close, and it
// may idle for up to QUERY_CONN_IDLE_TIMEOUT.
func TestDeletingADraftWhoseGameIsStillInUseIsAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	f.stores.Games.DropErr = fmt.Errorf("drop game_c1_u1: %w", provisioning.ErrGameInUse)

	rec := f.do(http.MethodDelete, "/contests/"+c.ID.String(), "")

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "game_in_use" {
		t.Errorf("error code = %q, want game_in_use", code)
	}
	if message := errorMessage(t, rec); strings.Contains(message, "close the connection") || !strings.Contains(message, "minutes") {
		t.Errorf("message = %q, want it to say the database frees within minutes, with nothing for the organiser to close", message)
	}
}

// The organiser is told why, not just that the contest is running.
func TestMovingEndsAtEarlierAfterTheFreezeIsAConflictWithItsOwnCode(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)
	freeze := 130 // SeedContest's EndsAt is +2h; this freeze already passed.
	c.LeaderboardFreezeMin = &freeze
	f.stores.Contests.Put(c)
	earlier := c.EndsAt.Add(-10 * time.Minute).UTC().Format(time.RFC3339)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		fmt.Sprintf(`{"ends_at": %q}`, earlier))

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "freeze_already_reached" {
		t.Errorf("error code = %q, want freeze_already_reached", code)
	}
}

// The settings form saves a later ends_at with no freeze key once the table
// froze (the locked field submits none); the freeze lengthens with it so the
// table stays frozen where it froze.
func TestExtendingEndsAtAfterTheFreezeLengthensTheFreeze(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)
	freeze := 130
	c.LeaderboardFreezeMin = &freeze
	f.stores.Contests.Put(c)
	later := c.EndsAt.Add(time.Hour).UTC().Format(time.RFC3339)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		fmt.Sprintf(`{"ends_at": %q, "leaderboard": {"names": "login"}}`, later))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		EndsAt      time.Time `json:"ends_at"`
		Leaderboard struct {
			FreezeMin *int `json:"freeze_min"`
		} `json:"leaderboard"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if body.Leaderboard.FreezeMin == nil || *body.Leaderboard.FreezeMin != 190 {
		t.Errorf("freeze_min = %v, want 190", body.Leaderboard.FreezeMin)
	}
	if want := c.EndsAt.Add(time.Hour); !body.EndsAt.Equal(want) {
		t.Errorf("ends_at = %v, want %v", body.EndsAt, want)
	}
}

func TestMovingStartsAtOnARunningICPCContestIsAConflictWithItsOwnCode(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)
	c.Scoring = contests.ScoringICPC
	f.stores.Contests.Put(c)
	earlier := f.stores.Now.Add(-2 * time.Hour).UTC().Format(time.RFC3339)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		fmt.Sprintf(`{"starts_at": %q}`, earlier))

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "icpc_start_locked" {
		t.Errorf("error code = %q, want icpc_start_locked", code)
	}
}

// The one setting a finished contest can still change (§2.4,
// contests.Service.ExtendGrace).
func TestExtendingTheGracePeriodOfAFinishedContestSucceeds(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)

	// c has no explicit grace, so the grace in force is the fixture default
	// (conteststest.FixtureDefaultGraceMin, 24h); the request must clear that.
	grace := conteststest.FixtureDefaultGraceMin + 60
	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String()+"/grace",
		fmt.Sprintf(`{"grace_period_min": %d}`, grace))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	settings, ok := body["settings"].(map[string]any)
	if !ok {
		t.Fatalf("response carries no settings object: %s", rec.Body.String())
	}
	if settings["grace_period_min"] != float64(grace) {
		t.Errorf("settings.grace_period_min = %v, want %d", settings["grace_period_min"], grace)
	}
}

// Without an explicit grace the installation default governs, so a value below
// it shortens the grace and is refused.
func TestExtendingTheGracePeriodBelowTheInstallationDefaultIsRejected(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)
	if c.Settings.GracePeriodMin != 0 {
		t.Fatalf("setup: GracePeriodMin = %d, want 0", c.Settings.GracePeriodMin)
	}

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String()+"/grace", `{"grace_period_min": 60}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "grace_not_longer" {
		t.Errorf("error code = %q, want grace_not_longer", code)
	}
}

// Other statuses have the ordinary settings door; this one must not become a
// wider second way in.
func TestExtendingTheGracePeriodOfARunningContestIsAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String()+"/grace", `{"grace_period_min": 120}`)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
}

func TestShorteningAnAlreadyExtendedGracePeriodIsRejected(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)
	extended := conteststest.FixtureDefaultGraceMin + 60
	if _, err := f.service.ExtendGrace(t.Context(), f.actor.ID, c.ID, extended); err != nil {
		t.Fatalf("setup ExtendGrace() = %v", err)
	}

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String()+"/grace", `{"grace_period_min": 100}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "grace_not_longer" {
		t.Errorf("error code = %q, want grace_not_longer", code)
	}
}

func TestAnUnsafeWritableTableIsRejected(t *testing.T) {
	// These names end up in GRANT statements, so the refusal has to reach the
	// organizer as a bad request rather than a 500 from the database.
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/sql-policy", `{
		"mode": "read_write",
		"writable_tables": ["evidence; DROP TABLE users"],
		"disk_quota_ratio": 5
	}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestAnUnknownContestIsNotFound(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)

	rec := f.do(http.MethodGet, "/contests/"+uuid.NewString(), "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (%s)", rec.Code, rec.Body.String())
	}
}

func TestAMalformedContestIdentifierIsABadRequest(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestAdminAll)

	rec := f.do(http.MethodGet, "/contests/not-a-uuid", "")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestNetworkRestrictionsAreReadBackAsWritten(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		`{"allowed_cidrs": ["10.20.0.0/16", "192.168.1.42/32"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	cidrs, _ := decode(t, rec)["allowed_cidrs"].([]any)
	if len(cidrs) != 2 || cidrs[0] != "10.20.0.0/16" {
		t.Errorf("allowed_cidrs = %v, want both networks", cidrs)
	}
}

// Each Patch field must be reachable from the request: a setting added to the
// domain but never decoded passes the domain's table test and is still
// unsettable. A field with no case here fails the guard.
func TestEveryContestSettingCanBeSetThroughTheAPI(t *testing.T) {
	cases := map[string]struct {
		body  string
		seed  func(c *contests.Contest)
		holds func(c contests.Contest) bool
	}{
		"Enrollment": {
			body:  `{"enrollment": "open"}`,
			holds: func(c contests.Contest) bool { return c.Enrollment == contests.EnrollmentOpen },
		},
		"QuestionMode": {
			body:  `{"question_mode": "single"}`,
			holds: func(c contests.Contest) bool { return c.QuestionMode == contests.QuestionModeSingle },
		},
		"Progression": {
			body:  `{"progression": "sequential"}`,
			holds: func(c contests.Contest) bool { return c.Progression == contests.ProgressionSequential },
		},
		"Scoring": {
			body:  `{"scoring": "icpc"}`,
			holds: func(c contests.Contest) bool { return c.Scoring == contests.ScoringICPC },
		},
		"Timing": {
			body:  `{"timing": "individual", "duration_min": 90}`,
			holds: func(c contests.Contest) bool { return c.Timing == contests.TimingIndividual },
		},
		"DurationMin": {
			body:  `{"timing": "individual", "duration_min": 90}`,
			holds: func(c contests.Contest) bool { return c.DurationMin != nil && *c.DurationMin == 90 },
		},
		"StartsAt": {
			body: `{"starts_at": "2026-03-01T08:00:00Z"}`,
			holds: func(c contests.Contest) bool {
				return c.StartsAt != nil && c.StartsAt.Equal(time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC))
			},
		},
		"EndsAt": {
			body: `{"ends_at": "2026-03-01T13:00:00Z"}`,
			holds: func(c contests.Contest) bool {
				return c.EndsAt != nil && c.EndsAt.Equal(time.Date(2026, 3, 1, 13, 0, 0, 0, time.UTC))
			},
		},
		"AllowedCIDRs": {
			body:  `{"allowed_cidrs": ["10.20.0.0/16"]}`,
			holds: func(c contests.Contest) bool { return len(c.AllowedCIDRs) == 1 },
		},
		"Settings.EnrollmentDeadline": {
			body: `{"settings": {"enrollment_deadline": "2026-02-28T09:00:00Z"}}`,
			holds: func(c contests.Contest) bool {
				d := c.Settings.EnrollmentDeadline
				return d != nil && d.Equal(time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC))
			},
		},
		"Settings.QueryRateLimitPerMin": {
			body:  `{"settings": {"query_rate_limit_per_min": 30}}`,
			holds: func(c contests.Contest) bool { return c.Settings.QueryRateLimitPerMin == 30 },
		},
		"Settings.GracePeriodMin": {
			body:  `{"settings": {"grace_period_min": 60}}`,
			holds: func(c contests.Contest) bool { return c.Settings.GracePeriodMin == 60 },
		},
		"Settings.TrustedDomainOnly": {
			body:  `{"settings": {"trusted_domain_only": true}}`,
			holds: func(c contests.Contest) bool { return c.Settings.TrustedDomainOnly },
		},
		"LeaderboardFreezeMin": {
			body:  `{"leaderboard": {"freeze_min": 30}}`,
			holds: func(c contests.Contest) bool { return c.LeaderboardFreezeMin != nil && *c.LeaderboardFreezeMin == 30 },
		},
		"ClearLeaderboardFreeze": {
			body: `{"leaderboard": {"freeze_min": null}}`,
			seed: func(c *contests.Contest) {
				freeze := 30
				c.LeaderboardFreezeMin = &freeze
			},
			holds: func(c contests.Contest) bool { return c.LeaderboardFreezeMin == nil },
		},
		"LeaderboardNames": {
			body:  `{"leaderboard": {"names": "full_name"}}`,
			holds: func(c contests.Contest) bool { return c.LeaderboardNames == contests.LeaderboardNamesFullName },
		},
		"ICPCPenaltyMin": {
			body:  `{"icpc_penalty_min": 0}`,
			holds: func(c contests.Contest) bool { return c.ICPCPenaltyMin == 0 },
		},
		"ResultDownload": {
			body:  `{"result_download": false}`,
			holds: func(c contests.Contest) bool { return !c.ResultDownload },
		},
		"SchemaDiagram": {
			body:  `{"schema_diagram": false}`,
			holds: func(c contests.Contest) bool { return !c.SchemaDiagram },
		},
	}
	// Patch.Settings replaces every member at once, so a member the request
	// does not decode is written as zero by every save that sends settings.
	required := []string{}
	for _, field := range reflect.VisibleFields(reflect.TypeFor[contests.Patch]()) {
		if field.Name != "Settings" {
			required = append(required, field.Name)
			continue
		}
		for _, member := range reflect.VisibleFields(reflect.TypeFor[contests.Settings]()) {
			required = append(required, "Settings."+member.Name)
		}
	}
	for _, name := range required {
		if _, ok := cases[name]; !ok {
			t.Errorf("Patch.%s has no case here: decode it in contestRequest.patch and add one", name)
		}
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newContestFixture(t)
			f.service.WithTrustedDomain("example.edu")
			c := f.ownedContest(t, contests.StatusDraft)
			if tc.seed != nil {
				tc.seed(&c)
				f.stores.Contests.Put(c)
			}
			if tc.holds(c) {
				t.Fatalf("the seeded contest already holds what %s sets", tc.body)
			}

			rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), tc.body)

			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH %s = %d (%s), want 200", tc.body, rec.Code, rec.Body.String())
			}
			stored, _ := f.stores.Contests.ByID(t.Context(), c.ID)
			if !tc.holds(stored) {
				t.Errorf("PATCH %s did not reach the stored contest: %+v", tc.body, stored)
			}
		})
	}
}

// An empty string means "not sent", so a blank value is no longer read as
// the default: it reaches validation and is refused.
func TestCreatingAContestWithABlankSettingIsRefused(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)

	rec := f.do(http.MethodPost, "/contests", `{"scoring": "  "}`)

	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("status = %d (%s), want 400 invalid_request", rec.Code, rec.Body.String())
	}
}

func TestProgressionAndScoringSurviveARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		`{"progression": "sequential", "scoring": "winner"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	body := decode(t, rec)
	if body["progression"] != "sequential" {
		t.Errorf("progression = %v, want sequential", body["progression"])
	}
	if body["scoring"] != "winner" {
		t.Errorf("scoring = %v, want winner", body["scoring"])
	}
}

// Absent means unchanged, as for enrollment and question_mode.
func TestUpdatingAContestPreservesUnmentionedProgressionAndScoring(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	set := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		`{"progression": "sequential", "scoring": "winner"}`)
	if set.Code != http.StatusOK {
		t.Fatalf("setup PATCH status = %d, want 200 (%s)", set.Code, set.Body.String())
	}

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	body := decode(t, rec)
	if body["progression"] != "sequential" {
		t.Errorf("progression = %v, want it to survive an unrelated update", body["progression"])
	}
	if body["scoring"] != "winner" {
		t.Errorf("scoring = %v, want it to survive an unrelated update", body["scoring"])
	}
}

// icpc_penalty_min is a pointer on the wire like freeze_min, so an update that
// never mentions it leaves it alone.
func TestICPCPenaltyMinSurvivesARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		`{"scoring": "icpc", "icpc_penalty_min": 15}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	body := decode(t, rec)
	if body["scoring"] != "icpc" {
		t.Errorf("scoring = %v, want icpc", body["scoring"])
	}
	if body["icpc_penalty_min"] != float64(15) {
		t.Errorf("icpc_penalty_min = %v, want 15", body["icpc_penalty_min"])
	}

	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["icpc_penalty_min"]; got != float64(15) {
		t.Errorf("icpc_penalty_min = %v, want it to survive an unrelated update", got)
	}
}

// The in-memory stores keep any prefix, but the column is cidr[], which
// refuses bits to the right of the mask, so this crosses the real database.
// Everything runs in one transaction that is rolled back.
func TestANetworkTypedWithHostBitsIsSavedAsTheNetworkItNames(t *testing.T) {
	pool, err := storagetest.OpenCore(t.Context(), nil)
	if err != nil {
		t.Fatalf("OpenCore() = %v", err)
	}
	if pool == nil {
		t.Skip("CORE_DB_DSN is not set; run the database tests")
	}
	t.Cleanup(pool.Close)

	errRollback := errors.New("roll back the test transaction")
	err = storage.NewUnitOfWork(pool).Do(t.Context(), func(ctx context.Context) error {
		accounts := postgres.NewUsers(pool)
		actor, err := accounts.Create(ctx, users.User{
			Login: "cidr-" + uuid.NewString()[:8], FullName: "Organizer",
			Status: users.StatusActive, PasswordHash: "not-a-real-hash",
		})
		if err != nil {
			t.Fatalf("create the organizer: %v", err)
		}
		var contestID uuid.UUID
		if err := storage.QuerierFrom(ctx, pool).QueryRow(ctx,
			`INSERT INTO contests (created_by) VALUES ($1) RETURNING id`, actor.ID).Scan(&contestID); err != nil {
			t.Fatalf("create the contest: %v", err)
		}
		managers := postgres.NewContestManagers(pool)
		if err := managers.Grant(ctx, contests.Manager{
			ContestID: contestID, UserID: actor.ID, Role: rbac.RoleOwner, GrantedBy: actor.ID,
		}); err != nil {
			t.Fatalf("make the organizer its owner: %v", err)
		}

		c := cache.NewMemory(100)
		t.Cleanup(func() { _ = c.Close() })
		log := logging.New("error", io.Discard)
		sessions := auth.NewSessionStore(c, time.Hour)
		token, err := sessions.Create(ctx, auth.Principal{UserID: actor.ID, Login: actor.Login})
		if err != nil {
			t.Fatalf("session Create() = %v", err)
		}
		mw := auth.NewMiddleware(auth.MiddlewareConfig{
			Sessions: sessions, Users: accounts, Authorizer: rbac.New(postgres.NewContestRoles(pool)),
			Cookies: auth.NewCookieWriter(false), Logger: log,
		})
		service := contests.NewService(contests.ServiceConfig{
			Contests:      postgres.NewContests(pool),
			Managers:      managers,
			Registrations: postgres.NewRegistrations(pool),
			Policies:      postgres.NewSQLPolicies(pool),
			Languages:     postgres.NewLanguages(pool),
			Users:         accounts,
			Appointees:    accounts,
			Audit:         audit.New(postgres.NewAuditSink(pool)),
			UnitOfWork:    storage.NewUnitOfWork(pool),
			Gate:          contests.NewGate(0),
			GameReadiness: postgres.NewGameInstances(pool),
			Covers:        postgres.NewCovers(pool),
			Logger:        log,
		})
		router := chi.NewRouter()
		api.NewContestsHandler(service, auth.NewLimiter(c), mw, log, "en", &droppedTables{}).Mount(router)
		send := func(method, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequestWithContext(ctx, method, "/contests/"+contestID.String(), strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: sessionName, Value: token})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec
		}

		if rec := send(http.MethodPatch, `{"allowed_cidrs": ["192.168.1.10/24"]}`); rec.Code != http.StatusOK {
			t.Fatalf("PATCH status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}

		rec := send(http.MethodGet, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		cidrs, _ := decode(t, rec)["allowed_cidrs"].([]any)
		if len(cidrs) != 1 || cidrs[0] != "192.168.1.0/24" {
			t.Errorf("allowed_cidrs = %v, want the network 192.168.1.0/24", cidrs)
		}
		return errRollback
	})
	if err != nil && !errors.Is(err, errRollback) {
		t.Fatalf("test transaction failed: %v", err)
	}
}

func TestAMalformedNetworkIsRejected(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"allowed_cidrs": ["10.20.0.0/64"]}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

// asParticipant returns a session cookie for a fresh account holding no
// installation-wide permission, which is what a student is.
func (f *contestFixture) asParticipant(t *testing.T, login string) (users.User, *http.Cookie) {
	t.Helper()

	user := f.stores.Users.Add(users.User{
		Login: login, FullName: login, Status: users.StatusActive,
	})
	token, err := f.sessions.Create(t.Context(), auth.Principal{UserID: user.ID, Login: user.Login})
	if err != nil {
		t.Fatalf("session Create() returned error: %v", err)
	}
	return user, &http.Cookie{Name: sessionName, Value: token}
}

func (f *contestFixture) asked(t *testing.T, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func listed(t *testing.T, rec *httptest.ResponseRecorder) map[string]map[string]any {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	items, _ := body["items"].([]any)

	out := map[string]map[string]any{}
	for _, item := range items {
		row, _ := item.(map[string]any)
		id, _ := row["id"].(string)
		out[id] = row
	}
	return out
}

func TestTheListingSaysWhetherTheCallerIsOnEachContest(t *testing.T) {
	// The catalogue must tell "join" from "you are already in" without turning
	// already_enrolled into an error message.
	f := newContestFixture(t)
	student, cookie := f.asParticipant(t, "s.popescu")
	mine := f.stores.SeedContest(contests.StatusPublished)
	// Open, so that it is offered to a student who is not on it: an
	// invitation-only contest they never joined is not listed to them at all.
	other := f.stores.SeedContest(contests.StatusPublished)
	other.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(other)
	if _, err := f.stores.Registrations.Add(t.Context(), mine.ID, student.ID); err != nil {
		t.Fatalf("Add() returned error: %v", err)
	}

	rows := listed(t, f.asked(t, "/contests?scope=participant", cookie))

	if rows[mine.ID.String()]["enrolled"] != true {
		t.Error("the contest the student is on is not marked as theirs")
	}
	if rows[other.ID.String()]["enrolled"] != false {
		t.Error("a contest the student never joined is marked as theirs")
	}
}

func TestTheEnrolmentFlagIsAlwaysAboutTheCaller(t *testing.T) {
	// It must come from the authenticated identity and from nothing a request
	// can carry. A parameter that steered it would make the listing a way to
	// ask who takes part in what.
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	other, _ := f.asParticipant(t, "i.ivanov")
	// Open, so that the caller is offered it without being on it: the only
	// way the listing can say anything about it is the flag under test.
	shared := f.stores.SeedContest(contests.StatusPublished)
	shared.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(shared)
	if _, err := f.stores.Registrations.Add(t.Context(), shared.ID, other.ID); err != nil {
		t.Fatalf("Add() returned error: %v", err)
	}

	// The caller is not on the contest, so asking for the contests they are on
	// lists nothing; the other two list it, and not as theirs.
	for query, listedForCaller := range map[string]bool{
		"/contests?scope=participant&user_id=" + other.ID.String():               true,
		"/contests?scope=participant&enrolled=true&user_id=" + other.ID.String(): false,
		"/contests?scope=participant&visible_to=" + other.ID.String():            true,
	} {
		rows := listed(t, f.asked(t, query, cookie))
		row, present := rows[shared.ID.String()]
		if present != listedForCaller {
			t.Errorf("%s: contest listed = %v, want %v", query, present, listedForCaller)
		}
		if row["enrolled"] == true {
			t.Errorf("%s reported somebody else's registration as the caller's", query)
		}
	}
}

func TestAnUnreadableEnrolledParameterIsRefusedRatherThanIgnored(t *testing.T) {
	// Dropping it would quietly show the wrong list.
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")

	rec := f.asked(t, "/contests?scope=participant&enrolled=perhaps", cookie)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestStaffListingsCarryNoEnrolmentFlagWorthReading(t *testing.T) {
	// An organizer's register answers "what do I run", so the flag is false
	// rather than invented.
	f := newContestFixture(t, rbac.PermissionContestCreate)
	owned := f.ownedContest(t, contests.StatusPublished)

	rows := listed(t, f.asked(t, "/contests", f.cookie))

	if rows[owned.ID.String()]["enrolled"] != false {
		t.Error("a contest the organizer runs but does not sit is marked as theirs")
	}
}

func TestAManagerWithoutAGlobalPermissionListsTheContestsTheyStaff(t *testing.T) {
	f := newContestFixture(t)
	managed := f.stores.SeedContest(contests.StatusDraft)
	if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
		ContestID: managed.ID, UserID: f.actor.ID, Role: rbac.RoleManager, GrantedBy: uuid.New(),
	}); err != nil {
		t.Fatalf("Grant() returned error: %v", err)
	}
	other := f.stores.SeedContest(contests.StatusPublished)
	other.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(other)

	rec := f.asked(t, "/contests", f.cookie)
	rows := listed(t, rec)

	if _, ok := rows[managed.ID.String()]; !ok {
		t.Error("the contest the account manages is missing from its list")
	}
	if _, ok := rows[other.ID.String()]; ok {
		t.Error("a contest the account does not staff is listed")
	}
	if total := decode(t, rec)["total"]; total != float64(1) {
		t.Errorf("total = %v, want 1", total)
	}
}

func TestTwoManagersEachListOnlyTheirOwnContest(t *testing.T) {
	f := newContestFixture(t)
	mine := f.stores.SeedContest(contests.StatusDraft)
	theirs := f.stores.SeedContest(contests.StatusDraft)
	rival, rivalCookie := f.asParticipant(t, "rival")
	for contestID, userID := range map[uuid.UUID]uuid.UUID{mine.ID: f.actor.ID, theirs.ID: rival.ID} {
		if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
			ContestID: contestID, UserID: userID, Role: rbac.RoleManager, GrantedBy: uuid.New(),
		}); err != nil {
			t.Fatalf("Grant() returned error: %v", err)
		}
	}

	first := listed(t, f.asked(t, "/contests", f.cookie))
	second := listed(t, f.asked(t, "/contests", rivalCookie))

	if len(first) != 1 || first[mine.ID.String()] == nil {
		t.Errorf("first manager lists %d contests, want only their own", len(first))
	}
	if len(second) != 1 || second[theirs.ID.String()] == nil {
		t.Errorf("second manager lists %d contests, want only their own", len(second))
	}
}

func TestAnAccountStaffingNothingListsNothingUnscoped(t *testing.T) {
	f := newContestFixture(t)
	open := f.stores.SeedContest(contests.StatusPublished)
	open.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(open)
	_, cookie := f.asParticipant(t, "s.popescu")

	if _, ok := listed(t, f.asked(t, "/contests?scope=participant", cookie))[open.ID.String()]; !ok {
		t.Fatal("the open contest is not visible in the participant scope, so the fixture proves nothing")
	}
	rec := f.asked(t, "/contests", cookie)

	if rows := listed(t, rec); len(rows) != 0 {
		t.Errorf("listed %d contests, want none", len(rows))
	}
	if total := decode(t, rec)["total"]; total != float64(0) {
		t.Errorf("total = %v, want 0", total)
	}
}

func TestTheEnrolmentNarrowingIsRefusedWhereItMeansNothing(t *testing.T) {
	// Outside the participant scope there is no "me": the SQL would compare
	// against a null identity and return an empty list, answering a different
	// question.
	f := newContestFixture(t, rbac.PermissionContestCreate)
	f.ownedContest(t, contests.StatusPublished)

	rec := f.asked(t, "/contests?enrolled=true", f.cookie)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

// The leaderboard settings travel as one object, so that "no freeze" (null)
// and "leave the freeze alone" (no object at all) are both sayable.
func TestLeaderboardSettingsSurviveARoundTripThroughTheAPI(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(),
		`{"leaderboard": {"freeze_min": 30, "names": "full_name"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	board, _ := decode(t, rec)["leaderboard"].(map[string]any)
	if board["freeze_min"] != float64(30) || board["names"] != "full_name" {
		t.Fatalf("leaderboard = %v, want freeze_min 30 and names full_name", board)
	}

	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)
	board, _ = decode(t, rec)["leaderboard"].(map[string]any)
	if board["freeze_min"] != float64(30) {
		t.Fatalf("leaderboard = %v, want the freeze to survive an unrelated update", board)
	}

	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"leaderboard": {"freeze_min": null}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	board, _ = decode(t, rec)["leaderboard"].(map[string]any)
	if value, present := board["freeze_min"]; !present || value != nil {
		t.Fatalf("leaderboard = %v, want freeze_min present and null", board)
	}
	if board["names"] != "full_name" {
		t.Fatalf("leaderboard = %v, want names to survive clearing the freeze", board)
	}
}

func TestCreatingAContestOffersTheResultDownloadByDefault(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)

	rec := f.do(http.MethodPost, "/contests", `{}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["result_download"]; got != true {
		t.Errorf("result_download = %v, want true when the request does not mention it", got)
	}
}

// A pointer on the wire, so an update that never mentions it leaves a false
// in place rather than turning the download back on.
func TestTheResultDownloadStaysOffThroughAnUnrelatedUpdate(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"result_download": false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["result_download"]; got != false {
		t.Errorf("result_download = %v, want false", got)
	}

	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["result_download"]; got != false {
		t.Errorf("result_download = %v, want false to survive an unrelated update", got)
	}
}

// The play screen decides from the listing whether to offer the CSV file.
func TestListingCarriesWhetherAContestOffersTheResultDownload(t *testing.T) {
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	offering := f.stores.SeedContest(contests.StatusPublished)
	offering.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(offering)
	withholding := f.stores.SeedContest(contests.StatusPublished)
	withholding.Enrollment = contests.EnrollmentOpen
	withholding.ResultDownload = false
	f.stores.Contests.Put(withholding)

	rec := f.asked(t, "/contests?scope=participant", cookie)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	items, _ := decode(t, rec)["items"].([]any)
	offered := map[any]any{}
	for _, item := range items {
		row, _ := item.(map[string]any)
		offered[row["id"]] = row["result_download"]
	}
	if got := offered[offering.ID.String()]; got != true {
		t.Errorf("result_download = %v for a contest offering it, want true", got)
	}
	if got := offered[withholding.ID.String()]; got != false {
		t.Errorf("result_download = %v for a contest withholding it, want false", got)
	}
}

func TestCreatingAContestOffersTheSchemaDiagramByDefault(t *testing.T) {
	f := newContestFixture(t, rbac.PermissionContestCreate)

	rec := f.do(http.MethodPost, "/contests", `{}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["schema_diagram"]; got != true {
		t.Errorf("schema_diagram = %v, want true when the request does not mention it", got)
	}
}

// A pointer on the wire, so an update that never mentions it leaves a false
// in place rather than turning the diagram back on.
func TestTheSchemaDiagramStaysOffThroughAnUnrelatedUpdate(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"schema_diagram": false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["schema_diagram"]; got != false {
		t.Errorf("schema_diagram = %v, want false", got)
	}

	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"enrollment": "open"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if got := decode(t, rec)["schema_diagram"]; got != false {
		t.Errorf("schema_diagram = %v, want false to survive an unrelated update", got)
	}
}

// The play screen decides from the listing whether to offer the schema diagram.
func TestListingCarriesWhetherAContestOffersTheSchemaDiagram(t *testing.T) {
	f := newContestFixture(t)
	_, cookie := f.asParticipant(t, "s.popescu")
	offering := f.stores.SeedContest(contests.StatusPublished)
	offering.Enrollment = contests.EnrollmentOpen
	f.stores.Contests.Put(offering)
	withholding := f.stores.SeedContest(contests.StatusPublished)
	withholding.Enrollment = contests.EnrollmentOpen
	withholding.SchemaDiagram = false
	f.stores.Contests.Put(withholding)

	rec := f.asked(t, "/contests?scope=participant", cookie)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	items, _ := decode(t, rec)["items"].([]any)
	offered := map[any]any{}
	for _, item := range items {
		row, _ := item.(map[string]any)
		offered[row["id"]] = row["schema_diagram"]
	}
	if got := offered[offering.ID.String()]; got != true {
		t.Errorf("schema_diagram = %v for a contest offering it, want true", got)
	}
	if got := offered[withholding.ID.String()]; got != false {
		t.Errorf("schema_diagram = %v for a contest withholding it, want false", got)
	}
}

func prizePlacesOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	places, ok := decode(t, rec)["prize_places"].(map[string]any)
	if !ok {
		t.Fatalf("response carries no prize_places object: %s", rec.Body.String())
	}
	return places
}

func TestAContestShowsNoPrizePlacesUntilTheyAreSet(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)

	rec := f.do(http.MethodGet, "/contests/"+c.ID.String(), "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	places := prizePlacesOf(t, rec)
	if places["first"] != float64(0) || places["second"] != float64(0) || places["third"] != float64(0) {
		t.Errorf("prize_places = %v, want 0/0/0", places)
	}
}

// The counts change only what the table shows, so a finished contest still
// takes them.
func TestPrizePlacesAreSetOnAFinishedContest(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/prize-places", `{"first": 1, "second": 2, "third": 3}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	places := prizePlacesOf(t, rec)
	if places["first"] != float64(1) || places["second"] != float64(2) || places["third"] != float64(3) {
		t.Errorf("prize_places = %v, want 1/2/3", places)
	}
	if stored, _ := f.stores.Contests.ByID(t.Context(), c.ID); stored.PrizePlaces != (contests.PrizePlaces{First: 1, Second: 2, Third: 3}) {
		t.Errorf("stored PrizePlaces = %+v, want 1/2/3", stored.PrizePlaces)
	}
}

func TestPrizePlacesOfAnArchivedContestAreAConflict(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusArchived)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/prize-places", `{"first": 1}`)

	if rec.Code != http.StatusConflict || errorCode(t, rec) != "not_editable" {
		t.Errorf("status = %d (%s), want 409 not_editable", rec.Code, rec.Body.String())
	}
}

func TestPrizePlacesPastTheBoundAreRefused(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/prize-places", `{"first": 1001}`)

	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Errorf("status = %d (%s), want 400 invalid_request", rec.Code, rec.Body.String())
	}
}

func TestPrizePlacesNeedTheRightToEditTheContest(t *testing.T) {
	f := newContestFixtureDenying(t, rbac.PermissionContestEdit)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/prize-places", `{"first": 1}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d (%s), want 403", rec.Code, rec.Body.String())
	}
}

// One door: the general update does not take them, so it cannot carry them
// past its own freeze.
func TestTheGeneralUpdateDoesNotTakePrizePlaces(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), `{"prize_places": {"first": 1}}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d (%s), want 400", rec.Code, rec.Body.String())
	}
}

func TestTheTrustedDomainSettingRoundTripsAndNeedsADomain(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusDraft)
	body := `{"settings": {"trusted_domain_only": true}}`

	rec := f.do(http.MethodPatch, "/contests/"+c.ID.String(), body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("without a domain, status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "contest_trusted_domain_unset" {
		t.Errorf("error code = %q, want contest_trusted_domain_unset", code)
	}

	f.service.WithTrustedDomain("example.edu")
	rec = f.do(http.MethodPatch, "/contests/"+c.ID.String(), body)
	if rec.Code != http.StatusOK {
		t.Fatalf("with a domain, status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	settings, _ := decode(t, rec)["settings"].(map[string]any)
	if settings["trusted_domain_only"] != true {
		t.Errorf("settings = %v, want trusted_domain_only true", settings)
	}
}

func TestAnEnrolmentRefusedForItsEmailAnswers403(t *testing.T) {
	f := newContestFixture(t)
	f.service.WithTrustedDomain("example.edu")
	c := f.stores.SeedContest(contests.StatusPublished)
	c.Enrollment = contests.EnrollmentOpen
	c.Settings.TrustedDomainOnly = true
	f.stores.Contests.Put(c)

	rec := f.do(http.MethodPost, "/contests/"+c.ID.String()+"/enroll", "")

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "contest_trusted_email_required" {
		t.Errorf("error code = %q, want contest_trusted_email_required", code)
	}
}

func TestSetArchiveSettingsAnswersWithTheContest(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/archive-settings", `{"visibility": "open", "archive_tasks": true}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["visibility"] != contests.VisibilityOpen || body["archive_tasks"] != true {
		t.Errorf("visibility = %v, archive_tasks = %v, want open and true", body["visibility"], body["archive_tasks"])
	}
}

func TestSetArchiveSettingsRefusesClosingASelfRegistrationContest(t *testing.T) {
	f := newContestFixture(t)
	c := f.stores.SeedContest(contests.StatusFinished)
	c.Enrollment = contests.EnrollmentOpen
	c.Visibility = contests.VisibilityOpen
	c = f.stores.Contests.Put(c)
	if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
		ContestID: c.ID, UserID: f.actor.ID, Role: rbac.RoleOwner, GrantedBy: f.actor.ID,
	}); err != nil {
		t.Fatalf("Grant() returned error: %v", err)
	}

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/archive-settings", `{"visibility": "closed", "archive_tasks": false}`)

	if rec.Code != http.StatusConflict || errorCode(t, rec) != "visibility_needs_invite_only" {
		t.Errorf("status = %d (%s), want 409 visibility_needs_invite_only", rec.Code, rec.Body.String())
	}
}

func TestSetArchiveSettingsRequiresBothFields(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusFinished)

	for _, body := range []string{`{"visibility": "open"}`, `{"archive_tasks": true}`, `{"visibility": "public", "archive_tasks": true}`} {
		rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/archive-settings", body)

		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
			t.Errorf("body %s: status = %d (%s), want 400 invalid_request", body, rec.Code, rec.Body.String())
		}
	}
}

func TestSetArchiveSettingsNeedsContestEdit(t *testing.T) {
	f := newContestFixtureDenying(t, rbac.PermissionContestEdit)
	c := f.ownedContest(t, contests.StatusFinished)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/archive-settings", `{"visibility": "open", "archive_tasks": true}`)

	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d (%s), want 403", rec.Code, rec.Body.String())
	}
}

func TestSetArchiveSettingsIsOpenOnAnArchivedContest(t *testing.T) {
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusArchived)

	rec := f.do(http.MethodPut, "/contests/"+c.ID.String()+"/archive-settings", `{"visibility": "open", "archive_tasks": false}`)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d (%s), want 200", rec.Code, rec.Body.String())
	}
}
