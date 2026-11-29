package api

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/httpx"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/retry"
	"github.com/google/uuid"
)

// The budgets of a rejudge, spent after contest.edit and before the body is
// read, refusals counted. A preview grades up to
// contests.MaxRejudgeSubmissions answers for up to
// contests.RejudgeGradingTime of one core and one pooled connection; an apply
// does that and then holds the registrations it regrades locked while
// participants' answers wait. An organiser previews a few times and applies
// once. The account is charged first, so one account spends at most its own
// budget of the contest's, which every staff account shares: more staff do
// not multiply what one contest can make the server do.
var (
	rejudgePreviewsByAccount = httpx.PerKey("rejudge_preview:user", 6, time.Minute, codeRejudgeTooOften,
		"Too many rejudge previews by this account this minute; wait before previewing again")
	rejudgePreviewsByContest = httpx.PerKey("rejudge_preview:contest", 10, time.Minute, codeRejudgeTooOften,
		"Too many rejudge previews for this contest this minute; wait before previewing again")
	rejudgeAppliesByAccount = httpx.PerKey("rejudge_apply:user", 4, time.Minute, codeRejudgeTooOften,
		"Too many rejudges applied by this account this minute; wait before applying again")
	rejudgeAppliesByContest = httpx.PerKey("rejudge_apply:contest", 6, time.Minute, codeRejudgeTooOften,
		"Too many rejudges applied to this contest this minute; wait before applying again")
)

// MaxRejudgeChangesShown bounds the changed pairs a rejudge's answer lists,
// out of up to contests.MaxRejudgeChanges: the first ones, losers first, with
// changes_truncated set and every count still whole. The digest covers the
// whole plan.
const MaxRejudgeChangesShown = 1000

// RejudgesAtOnce bounds the rejudges grading at once on this instance, of
// any contests; a contest has at most one. Each holds a pooled connection and
// a core for up to contests.RejudgeGradingTime, and an apply then holds its
// registrations locked: two of the core pool's connections (25 unless
// CORE_DB_POOL_MAX says otherwise) leave the rest to answers. In-process, as
// every Slots is: each replica keeps its own count.
const RejudgesAtOnce = 2

// RejudgeSlotWait is the Retry-After of a rejudge refused because a slot is
// taken: the grading bound, about as long as the rejudge holding it takes. A
// retry is charged to the budgets, so a shorter wait would spend them on
// refusals.
const RejudgeSlotWait = contests.RejudgeGradingTime

// TableCache is what a rejudge's apply tells that the standings it rewrote
// are stale (leaderboard.Service).
type TableCache interface {
	Invalidate(contestID uuid.UUID)
}

// rejudgeAxis is one axis of a scope as a request names it: the string "all"
// or a list of identifiers.
type rejudgeAxis struct {
	given bool
	all   bool
	ids   []uuid.UUID
}

var errRejudgeAxis = errors.New(`must be "all" or a list of identifiers`)

func (a *rejudgeAxis) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	switch {
	case len(raw) > 0 && raw[0] == '"':
		var word string
		if err := json.Unmarshal(raw, &word); err != nil || word != "all" {
			return errRejudgeAxis
		}
		*a = rejudgeAxis{given: true, all: true}
	case len(raw) > 0 && raw[0] == '[':
		// Pointers, because a null element would otherwise decode as the nil
		// identifier.
		var listed []*uuid.UUID
		if err := json.Unmarshal(raw, &listed); err != nil {
			return fmt.Errorf("%w: %w", errRejudgeAxis, err)
		}
		ids := make([]uuid.UUID, len(listed))
		for i, id := range listed {
			if id == nil {
				return errRejudgeAxis
			}
			ids[i] = *id
		}
		*a = rejudgeAxis{given: true, ids: ids}
	default:
		return errRejudgeAxis
	}
	return nil
}

// named refuses an axis left out or naming none.
func (a rejudgeAxis) named(name string) error {
	switch {
	case !a.given:
		return fmt.Errorf("%s %w", name, errRejudgeAxis)
	case !a.all && len(a.ids) == 0:
		return fmt.Errorf("%s names none: send \"all\" or at least one identifier", name)
	}
	return nil
}

// rejudgeScopeRequest is the scope both rejudge routes take.
type rejudgeScopeRequest struct {
	Registrations rejudgeAxis `json:"registrations"`
	Questions     rejudgeAxis `json:"questions"`
}

// scope is the request as the domain takes it, or why it is malformed. A list
// longer than its bound is well formed; the domain refuses it as too large.
func (req rejudgeScopeRequest) scope(contestID uuid.UUID) (contests.RejudgeScope, error) {
	if err := req.Registrations.named("registrations"); err != nil {
		return contests.RejudgeScope{}, err
	}
	if err := req.Questions.named("questions"); err != nil {
		return contests.RejudgeScope{}, err
	}
	return contests.RejudgeScope{
		ContestID:        contestID,
		AllRegistrations: req.Registrations.all, Registrations: req.Registrations.ids,
		AllQuestions: req.Questions.all, Questions: req.Questions.ids,
	}, nil
}

type rejudgeApplyRequest struct {
	rejudgeScopeRequest
	versionGuard
	PlanDigest    string `json:"plan_digest"`
	ConfirmLosses bool   `json:"confirm_losses"`
}

func (req rejudgeApplyRequest) digest() error {
	if req.PlanDigest == "" || len(req.PlanDigest) > contests.RejudgeDigestChars {
		return fmt.Errorf("plan_digest must be the digest a preview answered, at most %d characters", contests.RejudgeDigestChars)
	}
	if _, err := hex.DecodeString(req.PlanDigest); err != nil {
		return errors.New("plan_digest must be hexadecimal")
	}
	return nil
}

// rejudgePlanResponse is a rejudge's plan as both routes, and the apply's
// rejudge_plan_changed under preview, answer it.
type rejudgePlanResponse struct {
	ContestVersion int64  `json:"contest_version"`
	PlanDigest     string `json:"plan_digest"`
	PairsExamined  int    `json:"pairs_examined"`
	// PairsChanged counts every changed pair, listed or not.
	PairsChanged        int                     `json:"pairs_changed"`
	Gainers             int                     `json:"gainers"`
	Losers              int                     `json:"losers"`
	GainingParticipants int                     `json:"gaining_participants"`
	LosingParticipants  int                     `json:"losing_participants"`
	Reopened            int                     `json:"reopened"`
	NetPoints           int                     `json:"net_points"`
	Changes             []rejudgeChangeResponse `json:"changes"`
	ChangesTruncated    bool                    `json:"changes_truncated"`
}

type rejudgeChangeResponse struct {
	RegistrationID  uuid.UUID `json:"registration_id"`
	ParticipantName string    `json:"participant_name"`
	QuestionID      uuid.UUID `json:"question_id"`
	CorrectBefore   bool      `json:"correct_before"`
	CorrectAfter    bool      `json:"correct_after"`
	PointsBefore    int       `json:"points_before"`
	PointsAfter     int       `json:"points_after"`
	TotalBefore     int       `json:"total_before"`
	TotalAfter      int       `json:"total_after"`
}

func toRejudgePlanResponse(plan contests.RejudgePlan) rejudgePlanResponse {
	listed, truncated := plan.FirstChanges(MaxRejudgeChangesShown)
	changes := make([]rejudgeChangeResponse, len(listed))
	for i, c := range listed {
		changes[i] = rejudgeChangeResponse{
			RegistrationID: c.RegistrationID, ParticipantName: c.ParticipantName, QuestionID: c.QuestionID,
			CorrectBefore: c.CorrectBefore, CorrectAfter: c.CorrectAfter,
			PointsBefore: c.PointsBefore, PointsAfter: c.PointsAfter,
			TotalBefore: c.TotalBefore, TotalAfter: c.TotalAfter,
		}
	}
	return rejudgePlanResponse{
		ContestVersion: plan.ContestVersion, PlanDigest: plan.Digest,
		PairsExamined: plan.PairsExamined, PairsChanged: len(plan.Changes),
		Gainers: plan.Gainers, Losers: plan.Losers,
		GainingParticipants: plan.GainingParticipants, LosingParticipants: plan.LosingParticipants,
		Reopened: plan.Reopened, NetPoints: plan.NetPoints,
		Changes: changes, ChangesTruncated: truncated,
	}
}

// previewRejudge answers what regrading the scope would change. It writes
// nothing.
func (h *ContestsHandler) previewRejudge(w http.ResponseWriter, r *http.Request) {
	contestID, ok := contestIDFrom(w, r)
	if !ok {
		return
	}
	if !h.budgets.spend(w, r, ofAccount(r, rejudgePreviewsByAccount), rejudgePreviewsByContest.Of(contestID.String())) {
		return
	}
	var req rejudgeScopeRequest
	if !decodeBody(w, r, &req) {
		return
	}
	scope, err := req.scope(contestID)
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}

	leave, ok := h.enterRejudge(w, r, contestID)
	if !ok {
		return
	}
	defer leave()

	identity, _ := auth.IdentityFrom(r.Context())
	plan, err := h.service.PreviewRejudge(r.Context(), contests.RejudgeCommand{ActorID: identity.UserID, Scope: scope})
	if err != nil {
		h.failRejudge(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, toRejudgePlanResponse(plan))
}

// applyRejudge writes the plan the request confirms, then drops this
// instance's cached standings of the contest.
func (h *ContestsHandler) applyRejudge(w http.ResponseWriter, r *http.Request) {
	contestID, ok := contestIDFrom(w, r)
	if !ok {
		return
	}
	if !h.budgets.spend(w, r, ofAccount(r, rejudgeAppliesByAccount), rejudgeAppliesByContest.Of(contestID.String())) {
		return
	}
	var req rejudgeApplyRequest
	if !decodeBody(w, r, &req) {
		return
	}
	scope, err := req.scope(contestID)
	if err == nil {
		err = req.digest()
	}
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, codeInvalidRequest, err.Error())
		return
	}

	leave, ok := h.enterRejudge(w, r, contestID)
	if !ok {
		return
	}
	defer leave()

	identity, _ := auth.IdentityFrom(r.Context())
	applied, err := h.service.ApplyRejudge(r.Context(), contests.RejudgeCommand{
		ActorID: identity.UserID, Scope: scope, ExpectedVersion: req.ExpectedVersion,
		PlanDigest: req.PlanDigest, ConfirmLosses: req.ConfirmLosses,
	})
	if err != nil {
		h.failRejudge(w, r, err)
		return
	}
	h.tables.Invalidate(contestID)
	sayContestVersion(w, applied.ContestVersion)
	httpx.JSON(w, r, http.StatusOK, toRejudgePlanResponse(applied))
}

// enterRejudge takes the contest's one rejudge slot and one of this
// instance's, answering rejudge_busy when either is taken; leave gives both
// back and is never nil.
func (h *ContestsHandler) enterRejudge(w http.ResponseWriter, r *http.Request, contestID uuid.UUID) (leave func(), ok bool) {
	leaveContest, free := h.rejudging.enter(contestID)
	if !free {
		h.fail(w, r, retry.After(fmt.Errorf("%w: another rejudge of this contest is grading", contests.ErrRejudgeBusy),
			RejudgeSlotWait))
		return func() {}, false
	}
	leaveInstance, free := h.rejudges.enter()
	if !free {
		leaveContest()
		h.fail(w, r, retry.After(fmt.Errorf("%w: %d rejudges are grading", contests.ErrRejudgeBusy, RejudgesAtOnce),
			RejudgeSlotWait))
		return func() {}, false
	}
	return func() {
		leaveInstance()
		leaveContest()
	}, true
}

// failRejudge is fail for the rejudge routes, which an organiser may leave
// while answers are graded.
func (h *ContestsHandler) failRejudge(w http.ResponseWriter, r *http.Request, err error) {
	if !callerLeft(w, r, h.log, err) {
		h.fail(w, r, err)
	}
}
