package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/api"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/rbac"
	"github.com/google/uuid"
)

// droppedTables records the contests whose cached standings a handler
// dropped, in order.
type droppedTables struct {
	contests []uuid.UUID
}

func (d *droppedTables) Invalidate(contestID uuid.UUID) {
	d.contests = append(d.contests, contestID)
}

// rejudgeRoute is a running contest of one text question worth 10 points,
// owned by the fixture's account, with what a rejudge test arranges.
type rejudgeRoute struct {
	t *testing.T
	f *contestFixture
	c contests.Contest
	q contests.Question
}

func newRejudgeRoute(t *testing.T) rejudgeRoute {
	t.Helper()
	f := newContestFixture(t)
	c := f.ownedContest(t, contests.StatusRunning)
	q := f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 10, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})
	return rejudgeRoute{t: t, f: f, c: c, q: q}
}

// another is a second such contest, owned by the same account.
func (r rejudgeRoute) another() rejudgeRoute {
	c := r.f.ownedContest(r.t, contests.StatusRunning)
	q := r.f.stores.Questions.Put(contests.Question{
		ContestID: c.ID, Ord: 1, Kind: contests.KindText, Points: 10, IsVisible: true,
		Answers: []contests.Answer{{MatchKind: contests.MatchExact, Value: "a"}},
	})
	return rejudgeRoute{t: r.t, f: r.f, c: c, q: q}
}

func (r rejudgeRoute) participant(name string) contests.Participant {
	return r.f.stores.Registrations.Put(contests.Participant{
		ContestID: r.c.ID, UserID: r.f.stores.AddUser(name).ID, Status: contests.RegistrationActive,
	})
}

// answer submits values in order, as the participant did during the contest.
func (r rejudgeRoute) answer(p contests.Participant, values ...string) {
	r.t.Helper()
	for _, v := range values {
		if _, err := r.f.stores.Service.Submit(r.t.Context(), contests.SubmitCommand{
			Participant: p, Contest: r.c, QuestionID: r.q.ID, Value: v,
		}); err != nil {
			r.t.Fatalf("Submit(%q) = %v", v, err)
		}
	}
}

// accept replaces the question's reference answers, as a correction does.
func (r rejudgeRoute) accept(values ...string) {
	r.t.Helper()
	answers := make([]contests.Answer, 0, len(values))
	for _, v := range values {
		answers = append(answers, contests.Answer{MatchKind: contests.MatchExact, Value: v})
	}
	if err := r.f.stores.Questions.ReplaceAnswers(r.t.Context(), r.q.ID, answers); err != nil {
		r.t.Fatalf("ReplaceAnswers() = %v", err)
	}
}

func (r rejudgeRoute) path(suffix string) string {
	return "/contests/" + r.c.ID.String() + "/rejudge" + suffix
}

const everything = `{"registrations": "all", "questions": "all"}`

func (r rejudgeRoute) preview(body string) *httptest.ResponseRecorder {
	return r.f.do(http.MethodPost, r.path("/preview"), body)
}

// previewed is the plan a preview of the whole contest answers.
func (r rejudgeRoute) previewed() rejudgePlanBody {
	r.t.Helper()
	rec := r.preview(everything)
	if rec.Code != http.StatusOK {
		r.t.Fatalf("preview: %d %s, want 200", rec.Code, rec.Body.String())
	}
	return decodeBody[rejudgePlanBody](r.t, rec)
}

// applying is the body of an apply of the whole contest confirming plan.
func applying(plan rejudgePlanBody, confirmLosses bool) string {
	return fmt.Sprintf(`{"registrations": "all", "questions": "all", "expected_version": %d, "plan_digest": %q, "confirm_losses": %t}`,
		plan.ContestVersion, plan.PlanDigest, confirmLosses)
}

func (r rejudgeRoute) apply(body string) *httptest.ResponseRecorder {
	return r.f.do(http.MethodPost, r.path(""), body)
}

// grades is each stored attempt of p as "correct/points/after-solve".
func (r rejudgeRoute) grades(p contests.Participant) string {
	var out []string
	for _, s := range r.f.stores.Submissions.All(p.ID, r.q.ID) {
		out = append(out, fmt.Sprintf("%t/%d/%t", s.IsCorrect, s.PointsAwarded, s.AfterSolve))
	}
	return strings.Join(out, " ")
}

type rejudgePlanBody struct {
	ContestVersion      int64               `json:"contest_version"`
	PlanDigest          string              `json:"plan_digest"`
	PairsExamined       int                 `json:"pairs_examined"`
	PairsChanged        int                 `json:"pairs_changed"`
	Gainers             int                 `json:"gainers"`
	Losers              int                 `json:"losers"`
	GainingParticipants int                 `json:"gaining_participants"`
	LosingParticipants  int                 `json:"losing_participants"`
	Reopened            int                 `json:"reopened"`
	NetPoints           int                 `json:"net_points"`
	Changes             []rejudgeChangeBody `json:"changes"`
	ChangesTruncated    bool                `json:"changes_truncated"`
}

type rejudgeChangeBody struct {
	RegistrationID  string `json:"registration_id"`
	ParticipantName string `json:"participant_name"`
	QuestionID      string `json:"question_id"`
	CorrectBefore   bool   `json:"correct_before"`
	CorrectAfter    bool   `json:"correct_after"`
	PointsBefore    int    `json:"points_before"`
	PointsAfter     int    `json:"points_after"`
	TotalBefore     int    `json:"total_before"`
	TotalAfter      int    `json:"total_after"`
}

func TestARejudgePreviewAnswersThePlanAndWritesNothing(t *testing.T) {
	r := newRejudgeRoute(t)
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, "b")
	r.answer(bob, "a")
	r.accept("b")

	plan := r.previewed()

	if plan.PairsExamined != 2 || plan.PairsChanged != 2 || plan.Gainers != 1 || plan.Losers != 1 ||
		plan.GainingParticipants != 1 || plan.LosingParticipants != 1 || plan.Reopened != 1 || plan.NetPoints != 0 {
		t.Errorf("plan = %+v, want ann gaining 10, bob losing 10 with his question open again", plan)
	}
	if plan.PlanDigest == "" || plan.ContestVersion != r.c.Version || plan.ChangesTruncated {
		t.Errorf("plan = %+v, want a digest at version %d and every change listed", plan, r.c.Version)
	}
	want := rejudgeChangeBody{
		RegistrationID: bob.ID.String(), ParticipantName: "bob", QuestionID: r.q.ID.String(),
		CorrectBefore: true, CorrectAfter: false, PointsBefore: 10, PointsAfter: 0, TotalBefore: 10, TotalAfter: 0,
	}
	if len(plan.Changes) != 2 || plan.Changes[0] != want {
		t.Errorf("changes = %+v, want the loser first: %+v", plan.Changes, want)
	}
	if r.grades(ann) != "false/0/false" || r.grades(bob) != "true/10/false" || len(r.f.tables.contests) != 0 {
		t.Errorf("the preview wrote: ann %s, bob %s, tables dropped %v", r.grades(ann), r.grades(bob), r.f.tables.contests)
	}
}

func TestApplyingARejudgeWritesItsPlanAndDropsTheCachedTables(t *testing.T) {
	r := newRejudgeRoute(t)
	ann := r.participant("ann")
	r.answer(ann, "b")
	r.accept("b")
	plan := r.previewed()

	rec := r.apply(applying(plan, false))

	if rec.Code != http.StatusOK {
		t.Fatalf("apply: %d %s, want 200", rec.Code, rec.Body.String())
	}
	if applied := decodeBody[rejudgePlanBody](t, rec); applied.PlanDigest != plan.PlanDigest || applied.Gainers != 1 {
		t.Errorf("applied = %+v, want the plan previewed", applied)
	}
	if got := rec.Header().Get(api.ContestVersionHeader); got != fmt.Sprint(plan.ContestVersion) {
		t.Errorf("Contest-Version = %q, want %d: a rejudge leaves the version alone", got, plan.ContestVersion)
	}
	if r.grades(ann) != "true/10/false" {
		t.Errorf("ann's attempt = %s, want the rejudge written", r.grades(ann))
	}
	if len(r.f.tables.contests) != 1 || r.f.tables.contests[0] != r.c.ID {
		t.Errorf("tables dropped for %v, want this contest's once", r.f.tables.contests)
	}
}

// The contest is the path's, and only who may edit it may rejudge it.
func TestARejudgeNeedsThePermissionToEditTheContest(t *testing.T) {
	r := newRejudgeRoute(t)
	ann := r.participant("ann")
	r.answer(ann, "b")
	r.accept("b")
	enrolled, student := r.f.asParticipant(t, "student")
	r.f.stores.Registrations.Put(contests.Participant{ContestID: r.c.ID, UserID: enrolled.ID, Status: contests.RegistrationActive})
	elsewhere := r.f.colleague(t, r.f.stores.SeedContest(contests.StatusRunning))

	for name, cookie := range map[string]*http.Cookie{"a participant": student, "a manager of another contest": elsewhere} {
		t.Run(name, func(t *testing.T) {
			for _, path := range []string{r.path("/preview"), r.path("")} {
				// More than the contest's budget: a refused caller spends none of it.
				for range 12 {
					if rec := r.f.doAs(cookie, http.MethodPost, path, everything); rec.Code != http.StatusForbidden {
						t.Fatalf("POST %s: %d %s, want 403", path, rec.Code, rec.Body.String())
					}
				}
			}
		})
	}
	if rec := r.preview(everything); rec.Code != http.StatusOK {
		t.Errorf("the owner's preview after the refusals: %d %s, want 200", rec.Code, rec.Body.String())
	}
	if r.grades(ann) != "false/0/false" {
		t.Errorf("ann's attempt = %s, want it left alone", r.grades(ann))
	}
}

// Review focus 3 at the route: the fresh plan comes back under preview, in
// the shape a preview answers, and nothing is written.
func TestAnApplyWhosePlanChangedAnswersTheFreshPreview(t *testing.T) {
	r := newRejudgeRoute(t)
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, "b")
	r.accept("b")
	plan := r.previewed()
	r.accept("a")
	r.answer(bob, "b")
	r.accept("b")

	rec := r.apply(applying(plan, false))

	if rec.Code != http.StatusConflict || errorCode(t, rec) != "rejudge_plan_changed" {
		t.Fatalf("apply: %d %s, want 409 rejudge_plan_changed", rec.Code, rec.Body.String())
	}
	fresh := decodeBody[struct {
		Preview rejudgePlanBody `json:"preview"`
	}](t, rec).Preview
	if fresh.PlanDigest == "" || fresh.PlanDigest == plan.PlanDigest || fresh.Gainers != 2 || len(fresh.Changes) != 2 {
		t.Errorf("preview = %+v, want the plan as it is now: ann and bob gaining", fresh)
	}
	if r.grades(ann) != "false/0/false" || len(r.f.tables.contests) != 0 {
		t.Errorf("the refused apply wrote: ann %s, tables dropped %v", r.grades(ann), r.f.tables.contests)
	}
}

func TestARefusedApplyAnswersItsConflictAndWritesNothing(t *testing.T) {
	confirmed := func(plan rejudgePlanBody) string { return applying(plan, true) }
	for name, tc := range map[string]struct {
		arrange func(r rejudgeRoute)
		body    func(plan rejudgePlanBody) string
		code    string
	}{
		"a loss not confirmed": {
			arrange: func(rejudgeRoute) {},
			body:    func(plan rejudgePlanBody) string { return applying(plan, false) },
			code:    "rejudge_losses_unconfirmed",
		},
		"a contest saved since the preview": {
			arrange: func(r rejudgeRoute) { r.f.colleagueSaved(r.t, r.c) },
			body:    confirmed,
			code:    "contest_changed",
		},
		// Without expected_version, a save between the apply's two
		// passes is still refused.
		"a contest saved while it graded, with no expected version": {
			arrange: func(r rejudgeRoute) {
				saved := false
				r.f.stores.Contests.OnLock = func() {
					if !saved {
						saved = true
						r.f.colleagueSaved(r.t, r.c)
					}
				}
			},
			body: func(plan rejudgePlanBody) string {
				return fmt.Sprintf(`{"registrations": "all", "questions": "all", "plan_digest": %q, "confirm_losses": true}`, plan.PlanDigest)
			},
			code: "contest_changed",
		},
		"a contest archived since the preview": {
			arrange: func(r rejudgeRoute) {
				r.c.Status = contests.StatusArchived
				r.f.stores.Contests.Put(r.c)
			},
			body: confirmed,
			code: "rejudge_not_available",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			bob := r.participant("bob")
			r.answer(bob, "a")
			r.accept("b")
			plan := r.previewed()
			tc.arrange(r)

			rec := r.apply(tc.body(plan))

			if rec.Code != http.StatusConflict || errorCode(t, rec) != tc.code {
				t.Fatalf("apply: %d %s, want 409 %s", rec.Code, rec.Body.String(), tc.code)
			}
			if r.grades(bob) != "true/10/false" || len(r.f.tables.contests) != 0 {
				t.Errorf("the refused apply wrote: bob %s, tables dropped %v", r.grades(bob), r.f.tables.contests)
			}
		})
	}
}

func TestARejudgeOfAContestThatHasNotStartedIsNotAvailable(t *testing.T) {
	r := newRejudgeRoute(t)
	r.c.Status = contests.StatusPublished
	r.f.stores.Contests.Put(r.c)

	rec := r.preview(everything)

	if rec.Code != http.StatusConflict || errorCode(t, rec) != "rejudge_not_available" {
		t.Errorf("preview: %d %s, want 409 rejudge_not_available", rec.Code, rec.Body.String())
	}
}

func TestARejudgeReadingMoreAnswersThanItsBoundIsUnprocessable(t *testing.T) {
	r := newRejudgeRoute(t)
	// One answer to each of side questions by each of side participants.
	side := 317
	if side*side <= contests.MaxRejudgeSubmissions {
		t.Fatalf("the test's %d answers do not pass the bound of %d", side*side, contests.MaxRejudgeSubmissions)
	}
	questions := make([]uuid.UUID, side)
	for i := range questions {
		questions[i] = r.f.stores.Questions.Put(contests.Question{
			ContestID: r.c.ID, Ord: i + 2, Kind: contests.KindText, Points: 1, IsVisible: true,
		}).ID
	}
	for range side {
		p := r.f.stores.Registrations.Put(contests.Participant{ContestID: r.c.ID, UserID: uuid.New()})
		for _, q := range questions {
			if _, err := r.f.stores.Submissions.Insert(t.Context(), contests.SubmissionRequest{
				RegistrationID: p.ID, QuestionID: q, Value: "b", Deadline: time.Now().Add(time.Hour),
			}); err != nil {
				t.Fatalf("Insert() = %v", err)
			}
		}
	}

	rec := r.preview(everything)

	if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "rejudge_scope_too_large" {
		t.Errorf("preview: %d %s, want 422 rejudge_scope_too_large", rec.Code, rec.Body.String())
	}
}

// Each axis is "all" or a list naming something; the apply's digest is the
// hex a preview answered.
func TestAMalformedRejudgeIsRefusedBeforeAnythingIsRead(t *testing.T) {
	scopes := map[string]string{
		"no body":                         ``,
		"no axis":                         `{}`,
		"no question axis":                `{"registrations": "all"}`,
		"an empty list":                   `{"registrations": [], "questions": "all"}`,
		"another word than all":           `{"registrations": "every", "questions": "all"}`,
		"null":                            `{"registrations": null, "questions": "all"}`,
		"a number":                        `{"registrations": "all", "questions": 3}`,
		"an object":                       `{"registrations": "all", "questions": {}}`,
		"an identifier that is not one":   `{"registrations": ["ann"], "questions": "all"}`,
		"a null in a list":                `{"registrations": [null], "questions": "all"}`,
		"a field the route does not take": `{"registrations": "all", "questions": "all", "everyone": true}`,
	}
	for name, body := range scopes {
		t.Run("preview: "+name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			if rec := r.preview(body); rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
				t.Errorf("preview: %d %s, want 400 invalid_request", rec.Code, rec.Body.String())
			}
			if len(r.f.stores.Rejudge.Calls) != 0 {
				t.Errorf("store calls = %v, want none", r.f.stores.Rejudge.Calls)
			}
		})
	}
	digest := strings.Repeat("a", contests.RejudgeDigestChars)
	applies := map[string]string{
		"no digest":           `{"registrations": "all", "questions": "all"}`,
		"an empty digest":     `{"registrations": "all", "questions": "all", "plan_digest": ""}`,
		"a digest too long":   `{"registrations": "all", "questions": "all", "plan_digest": "` + digest + `a"}`,
		"a digest not in hex": `{"registrations": "all", "questions": "all", "plan_digest": "` + digest[1:] + `g"}`,
		"an empty list":       `{"registrations": "all", "questions": [], "plan_digest": "` + digest + `"}`,
	}
	for name, body := range applies {
		t.Run("apply: "+name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			if rec := r.apply(body); rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
				t.Errorf("apply: %d %s, want 400 invalid_request", rec.Code, rec.Body.String())
			}
			if len(r.f.stores.Rejudge.Calls) != 0 {
				t.Errorf("store calls = %v, want none", r.f.stores.Rejudge.Calls)
			}
		})
	}
}

// A list longer than its bound is well formed and too large: the domain's
// refusal, before anything is read.
func TestARejudgeNamingMoreThanItsListsHoldIsTooLarge(t *testing.T) {
	ids := func(n int) string {
		quoted := make([]string, n)
		for i := range quoted {
			quoted[i] = `"` + uuid.NewString() + `"`
		}
		return "[" + strings.Join(quoted, ",") + "]"
	}
	digest := `, "plan_digest": "` + strings.Repeat("a", contests.RejudgeDigestChars) + `"`
	scopes := map[string]string{
		"more registrations than one rejudge names": fmt.Sprintf(`{"registrations": %s, "questions": "all"`,
			ids(contests.MaxRejudgeRegistrations+1)),
		"more questions than one rejudge names": fmt.Sprintf(`{"registrations": "all", "questions": %s`,
			ids(contests.MaxRejudgeQuestions+1)),
	}
	for name, scope := range scopes {
		t.Run(name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			for route, rec := range map[string]*httptest.ResponseRecorder{
				"preview": r.preview(scope + "}"), "apply": r.apply(scope + digest + "}"),
			} {
				if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "rejudge_scope_too_large" {
					t.Errorf("%s: %d %s, want 422 rejudge_scope_too_large", route, rec.Code, rec.Body.String())
				}
			}
			if len(r.f.stores.Rejudge.Calls) != 0 {
				t.Errorf("store calls = %v, want none", r.f.stores.Rejudge.Calls)
			}
		})
	}
}

// A named list reaches the domain as named, each axis on its own.
func TestARejudgeOfNamedParticipantsAndQuestionsRegradesOnlyThose(t *testing.T) {
	r := newRejudgeRoute(t)
	ann, bob := r.participant("ann"), r.participant("bob")
	r.answer(ann, "b")
	r.answer(bob, "b")
	r.accept("b")
	scope := fmt.Sprintf(`{"registrations": [%q], "questions": [%q]}`, ann.ID, r.q.ID)

	rec := r.preview(scope)

	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s, want 200", rec.Code, rec.Body.String())
	}
	if plan := decodeBody[rejudgePlanBody](t, rec); plan.PairsExamined != 1 || len(plan.Changes) != 1 ||
		plan.Changes[0].RegistrationID != ann.ID.String() {
		t.Errorf("plan = %+v, want ann's pair alone", plan)
	}
}

// A plan can change twenty thousand pairs; the answer lists the first
// of them, losers first, and says how many there are.
func TestTheChangesARejudgeListsStopAtTheirBoundAndSaySo(t *testing.T) {
	r := newRejudgeRoute(t)
	loser := r.participant("loser")
	r.answer(loser, "a")
	for i := range api.MaxRejudgeChangesShown {
		r.answer(r.participant(fmt.Sprintf("p%04d", i)), "b")
	}
	r.accept("b")

	plan := r.previewed()

	if len(plan.Changes) != api.MaxRejudgeChangesShown || !plan.ChangesTruncated {
		t.Fatalf("%d changes listed, truncated %t, want %d and truncated", len(plan.Changes), plan.ChangesTruncated, api.MaxRejudgeChangesShown)
	}
	if plan.PairsChanged != api.MaxRejudgeChangesShown+1 || plan.Gainers != api.MaxRejudgeChangesShown || plan.Losers != 1 ||
		plan.GainingParticipants != api.MaxRejudgeChangesShown {
		t.Errorf("plan = %d changed, %d gaining (%d people), %d losing, want every one counted",
			plan.PairsChanged, plan.Gainers, plan.GainingParticipants, plan.Losers)
	}
	if plan.Changes[0].RegistrationID != loser.ID.String() {
		t.Errorf("first change is %s's, want the loser's", plan.Changes[0].ParticipantName)
	}
}

// An organiser who gave up waiting is answered as the console answers
// one, and the cancellation is not reported as a failure of ours.
func TestARejudgeWhoseCallerLeftIsNotAFailure(t *testing.T) {
	r := newRejudgeRoute(t)
	r.answer(r.participant("ann"), "b")
	r.accept("b")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, r.path("/preview"), strings.NewReader(everything))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(r.f.cookie)
	rec := httptest.NewRecorder()
	r.f.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestTimeout || errorCode(t, rec) != "query_cancelled" {
		t.Errorf("preview: %d %s, want 408 query_cancelled", rec.Code, rec.Body.String())
	}
	if r.f.logs.loggedError("contest operation failed") {
		t.Error("the cancellation was logged as a failure")
	}
}

// A preview reads up to a hundred thousand answers, so an account has
// a few a minute, refusals counted, before the body is read.
func TestPreviewingARejudgeIsBudgetedPerAccount(t *testing.T) {
	r := newRejudgeRoute(t)

	var last *httptest.ResponseRecorder
	for range 7 {
		last = r.preview(`{"registrations": `)
	}

	if last.Code != http.StatusTooManyRequests || errorCode(t, last) != "rejudge_too_often" || last.Header().Get("Retry-After") == "" {
		t.Fatalf("the 7th preview: %d %s, want 429 rejudge_too_often with Retry-After", last.Code, last.Body.String())
	}
	if rec := r.apply(`{"registrations": `); rec.Code != http.StatusBadRequest {
		t.Errorf("an apply after the previews are spent: %d, want its own budget, so 400", rec.Code)
	}
}

func TestApplyingARejudgeIsBudgetedPerAccount(t *testing.T) {
	r := newRejudgeRoute(t)

	var last *httptest.ResponseRecorder
	for range 5 {
		last = r.apply(`{"registrations": `)
	}

	if last.Code != http.StatusTooManyRequests || errorCode(t, last) != "rejudge_too_often" || last.Header().Get("Retry-After") == "" {
		t.Fatalf("the 5th apply: %d %s, want 429 rejudge_too_often with Retry-After", last.Code, last.Body.String())
	}
}

// Every account staffing a contest shares its budget, so adding staff does
// not multiply what one contest can make the server do.
func TestARejudgeIsBudgetedPerContest(t *testing.T) {
	for name, tc := range map[string]struct {
		path              string
		byAccount, shared int
	}{
		"preview": {path: "/preview", byAccount: 6, shared: 10},
		"apply":   {path: "", byAccount: 4, shared: 6},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			colleague := r.f.colleague(t, r.c)
			for range tc.byAccount {
				r.f.do(http.MethodPost, r.path(tc.path), `{"registrations": `)
			}
			for i := range tc.shared - tc.byAccount {
				if rec := r.f.doAs(colleague, http.MethodPost, r.path(tc.path), `{"registrations": `); rec.Code != http.StatusBadRequest {
					t.Fatalf("the colleague's request %d: %d, want 400 within the contest's budget", i+1, rec.Code)
				}
			}

			rec := r.f.doAs(colleague, http.MethodPost, r.path(tc.path), `{"registrations": `)

			if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "rejudge_too_often" {
				t.Errorf("past the contest's budget: %d %s, want 429 rejudge_too_often", rec.Code, rec.Body.String())
			}
		})
	}
}

// The account is charged before the contest, so an account past its own
// budget spends none of the contest's and its colleagues keep their share.
func TestARejudgeChargesTheAccountBeforeTheContest(t *testing.T) {
	r := newRejudgeRoute(t)
	colleague := r.f.colleague(t, r.c)
	for range 10 {
		r.preview(`{"registrations": `)
	}

	for i := range 4 {
		if rec := r.f.doAs(colleague, http.MethodPost, r.path("/preview"), `{"registrations": `); rec.Code != http.StatusBadRequest {
			t.Fatalf("the colleague's preview %d after the owner's ten: %d %s, want 400 within the contest's budget",
				i+1, rec.Code, rec.Body.String())
		}
	}
}

// pending is a rejudge of r ready to apply: an answer the corrected list
// grades right, and its preview.
func (r rejudgeRoute) pending() rejudgePlanBody {
	r.t.Helper()
	r.answer(r.participant("ann-"+uuid.NewString()[:8]), "b")
	r.accept("b")
	return r.previewed()
}

// One rejudge of a contest grades at a time: a second, while the first holds
// its contest locked, is told to come back, and the slot is free again
// once the first is done.
func TestASecondRejudgeOfAContestIsRefusedWhileTheFirstGrades(t *testing.T) {
	r := newRejudgeRoute(t)
	plan := r.pending()
	var during []*httptest.ResponseRecorder
	r.f.stores.Contests.OnLock = func() {
		if during == nil {
			during = []*httptest.ResponseRecorder{r.preview(everything), r.apply(applying(plan, true))}
		}
	}

	if rec := r.apply(applying(plan, true)); rec.Code != http.StatusOK {
		t.Fatalf("the first apply: %d %s, want 200", rec.Code, rec.Body.String())
	}
	for i, rec := range during {
		if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "rejudge_busy" {
			t.Errorf("rejudge %d while another grades: %d %s, want 503 rejudge_busy", i+1, rec.Code, rec.Body.String())
		}
		// As long as one rejudge grades, so a client that obeys it does not
		// spend its budget on refusals.
		assertRetryAfter(t, rec, strconv.Itoa(int(api.RejudgeSlotWait/time.Second)))
	}
	if rec := r.preview(everything); rec.Code != http.StatusOK {
		t.Errorf("a preview after the apply: %d %s, want 200, the slot free", rec.Code, rec.Body.String())
	}
}

// Each rejudge holds a pooled connection and a core while it grades, so this
// instance grades at most RejudgesAtOnce, whatever their contests.
func TestRejudgesOfDifferentContestsAreBoundedOnThisInstance(t *testing.T) {
	first := newRejudgeRoute(t)
	routes := []rejudgeRoute{first}
	for range api.RejudgesAtOnce {
		routes = append(routes, first.another())
	}
	plans := make([]rejudgePlanBody, api.RejudgesAtOnce)
	for i := range plans {
		plans[i] = routes[i].pending()
	}
	locked := 0
	var nested []*httptest.ResponseRecorder
	var over *httptest.ResponseRecorder
	first.f.stores.Contests.OnLock = func() {
		locked++
		switch {
		case locked < api.RejudgesAtOnce:
			nested = append(nested, routes[locked].apply(applying(plans[locked], true)))
		case locked == api.RejudgesAtOnce:
			over = routes[locked].preview(everything)
		}
	}

	if rec := first.apply(applying(plans[0], true)); rec.Code != http.StatusOK {
		t.Fatalf("the first apply: %d %s, want 200", rec.Code, rec.Body.String())
	}
	for i, rec := range nested {
		if rec.Code != http.StatusOK {
			t.Errorf("apply %d beside the first: %d %s, want 200 within the bound", i+2, rec.Code, rec.Body.String())
		}
	}
	if over == nil || over.Code != http.StatusServiceUnavailable || errorCode(t, over) != "rejudge_busy" {
		t.Fatalf("the rejudge past the bound: %v, want 503 rejudge_busy", over)
	}
	assertRetryAfter(t, over, strconv.Itoa(int(api.RejudgeSlotWait/time.Second)))
	if rec := routes[api.RejudgesAtOnce].preview(everything); rec.Code != http.StatusOK {
		t.Errorf("its preview once the others are done: %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// Every way a rejudge ends gives its slot back.
func TestARefusedRejudgeGivesItsSlotBack(t *testing.T) {
	for name, refuse := range map[string]func(r rejudgeRoute) *httptest.ResponseRecorder{
		"a loss not confirmed": func(r rejudgeRoute) *httptest.ResponseRecorder {
			bob := r.participant("bob")
			r.answer(bob, "a")
			r.accept("c")
			return r.apply(applying(r.previewed(), false))
		},
		"a scope naming a question of another contest": func(r rejudgeRoute) *httptest.ResponseRecorder {
			return r.preview(fmt.Sprintf(`{"registrations": "all", "questions": [%q]}`, uuid.New()))
		},
		"a caller gone": func(r rejudgeRoute) *httptest.ResponseRecorder {
			r.answer(r.participant("cat"), "b")
			r.accept("b")
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, r.path("/preview"), strings.NewReader(everything))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(r.f.cookie)
			rec := httptest.NewRecorder()
			r.f.router.ServeHTTP(rec, req)
			return rec
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRejudgeRoute(t)
			if rec := refuse(r); rec.Code < 400 {
				t.Fatalf("setup: %d %s, want a refusal", rec.Code, rec.Body.String())
			}
			if rec := r.preview(everything); rec.Code != http.StatusOK {
				t.Errorf("a preview after the refusal: %d %s, want 200, the slot given back", rec.Code, rec.Body.String())
			}
		})
	}
}

// colleague returns a session of a new account managing c.
func (f *contestFixture) colleague(t *testing.T, c contests.Contest) *http.Cookie {
	t.Helper()
	user, cookie := f.asParticipant(t, "colleague-"+uuid.NewString()[:8])
	if err := f.stores.Managers.Grant(t.Context(), contests.Manager{
		ContestID: c.ID, UserID: user.ID, Role: rbac.RoleManager, GrantedBy: f.actor.ID,
	}); err != nil {
		t.Fatalf("Grant() = %v", err)
	}
	return cookie
}
