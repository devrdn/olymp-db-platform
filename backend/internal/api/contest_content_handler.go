package api

import (
	"net/http"

	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// The authored content of a contest: its story, table descriptions, questions
// and reference answers. Every endpoint here is staff-only and carries the
// reference answers. The participant view is a separate projection, not this
// payload with a field removed: a filter can be forgotten.

// StoryResponse is the crime story in every language it was authored in.
type StoryResponse struct {
	ID string `json:"id"`
	// Translations maps a language code to the markdown body.
	Translations map[string]string `json:"translations"`
	UpdatedAt    string            `json:"updated_at,omitempty"`
}

func toStoryResponse(s contests.Story) StoryResponse {
	bodies := s.Bodies
	if bodies == nil {
		bodies = map[string]string{}
	}
	return StoryResponse{
		ID:           s.ID.String(),
		Translations: bodies,
		UpdatedAt:    s.UpdatedAt.UTC().Format(timeLayout),
	}
}

func (h *ContestsHandler) story(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	story, err := h.service.Story(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, toStoryResponse(story))
}

type storyRequest struct {
	Translations map[string]string `json:"translations"`
	versionGuard
}

func (h *ContestsHandler) setStory(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	var req storyRequest
	if !decodeBody(w, r, &req) {
		return
	}

	identity, _ := auth.IdentityFrom(r.Context())
	guard := contests.Expect(req.ExpectedVersion)
	saved, err := h.service.SetStory(r.Context(), identity.UserID, id, guard, req.Translations)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	sayContestVersion(w, guard.Stored)
	httpx.JSON(w, r, http.StatusOK, toStoryResponse(saved))
}

// SchemaNotesResponse is the table descriptions in every language they were
// written in.
type SchemaNotesResponse struct {
	// Translations maps a language code to the markdown body; never null.
	Translations map[string]string `json:"translations"`
	// UpdatedAt is absent when nothing was ever written.
	UpdatedAt string `json:"updated_at,omitempty"`
}

func toSchemaNotesResponse(n contests.SchemaNotes) SchemaNotesResponse {
	out := SchemaNotesResponse{Translations: n.Bodies}
	if out.Translations == nil {
		out.Translations = map[string]string{}
	}
	if !n.UpdatedAt.IsZero() {
		out.UpdatedAt = n.UpdatedAt.UTC().Format(timeLayout)
	}
	return out
}

func (h *ContestsHandler) schemaNotes(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	notes, err := h.service.SchemaNotes(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, toSchemaNotesResponse(notes))
}

type schemaNotesRequest struct {
	Translations map[string]string `json:"translations"`
	versionGuard
}

func (h *ContestsHandler) setSchemaNotes(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	var req schemaNotesRequest
	if !decodeBody(w, r, &req) {
		return
	}

	identity, _ := auth.IdentityFrom(r.Context())
	guard := contests.Expect(req.ExpectedVersion)
	saved, err := h.service.SetSchemaNotes(r.Context(), identity.UserID, id, guard, req.Translations)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	sayContestVersion(w, guard.Stored)
	httpx.JSON(w, r, http.StatusOK, toSchemaNotesResponse(saved))
}

// QuestionResponse is a question as its authors see it.
type QuestionResponse struct {
	ID          string `json:"id"`
	Ord         int    `json:"ord"`
	Kind        string `json:"kind"`
	Points      int    `json:"points"`
	MaxAttempts *int   `json:"max_attempts,omitempty"`
	// PenaltyPct is the percent of Points a wrong attempt costs (§6.1.1);
	// always returned, since zero means "no penalty".
	PenaltyPct int `json:"penalty_pct"`
	// IsVisible says whether participants see the question; a hidden question
	// still scores (§6.1).
	IsVisible bool `json:"is_visible"`
	// IsBonus: §6.1.1.
	IsBonus   bool                            `json:"is_bonus"`
	ChoiceIDs []string                        `json:"choice_ids"`
	Texts     map[string]QuestionTextResponse `json:"texts"`
	// Answers are the reference answers, and appear only here.
	Answers []AnswerResponse `json:"answers"`
}

// QuestionTextResponse is a question as authored in one language.
type QuestionTextResponse struct {
	// Title is always present; empty means the question has none.
	Title   string            `json:"title"`
	BodyMD  string            `json:"body_md"`
	Choices map[string]string `json:"choices,omitempty"`
}

// AnswerResponse is one accepted response to a question.
type AnswerResponse struct {
	ID        string `json:"id,omitempty"`
	MatchKind string `json:"match_kind"`
	Value     string `json:"value"`
}

func toQuestionResponse(q contests.Question) QuestionResponse {
	out := QuestionResponse{
		ID:          q.ID.String(),
		Ord:         q.Ord,
		Kind:        q.Kind,
		Points:      q.Points,
		MaxAttempts: q.MaxAttempts,
		PenaltyPct:  q.PenaltyPct,
		IsVisible:   q.IsVisible,
		IsBonus:     q.IsBonus,
		ChoiceIDs:   q.ChoiceIDs,
		Texts:       make(map[string]QuestionTextResponse, len(q.Texts)),
		Answers:     make([]AnswerResponse, 0, len(q.Answers)),
	}
	out.ChoiceIDs = emptyIfNil(out.ChoiceIDs)
	for lang, text := range q.Texts {
		out.Texts[lang] = QuestionTextResponse{Title: text.Title, BodyMD: text.BodyMD, Choices: text.Choices}
	}
	for _, a := range q.Answers {
		out.Answers = append(out.Answers, AnswerResponse{
			ID: a.ID.String(), MatchKind: a.MatchKind, Value: a.Value,
		})
	}
	return out
}

type questionListResponse struct {
	Items []QuestionResponse `json:"items"`
}

func (h *ContestsHandler) listQuestions(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	found, err := h.service.Questions(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	items := make([]QuestionResponse, 0, len(found))
	for _, q := range found {
		items = append(items, toQuestionResponse(q))
	}
	httpx.JSON(w, r, http.StatusOK, questionListResponse{Items: items})
}

func (h *ContestsHandler) question(w http.ResponseWriter, r *http.Request) {
	contestID, questionID, ok := h.questionRoute(w, r)
	if !ok {
		return
	}

	q, err := h.service.Question(r.Context(), contestID, questionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, r, http.StatusOK, toQuestionResponse(q))
}

type questionRequest struct {
	Kind        string `json:"kind"`
	Points      int    `json:"points"`
	MaxAttempts *int   `json:"max_attempts"`
	// PenaltyPct is a pointer so omitting it leaves the stored penalty alone;
	// zero is a real value.
	PenaltyPct *int `json:"penalty_pct"`
	// IsVisible is a pointer so omitting it means visible: hiding is the
	// deliberate choice.
	IsVisible *bool `json:"is_visible"`
	// IsBonus is a pointer for the same reason as PenaltyPct.
	IsBonus   *bool                           `json:"is_bonus"`
	ChoiceIDs []string                        `json:"choice_ids"`
	Texts     map[string]QuestionTextResponse `json:"texts"`
	versionGuard
}

func (req questionRequest) command(contestID, actorID uuid.UUID) contests.QuestionCommand {
	return contests.QuestionCommand{
		ActorID:     actorID,
		ContestID:   contestID,
		Kind:        req.Kind,
		Points:      req.Points,
		MaxAttempts: req.MaxAttempts,
		PenaltyPct:  req.PenaltyPct,
		IsVisible:   req.IsVisible,
		IsBonus:     req.IsBonus,
		ChoiceIDs:   req.ChoiceIDs,
		Texts:       toDomainTexts(req.Texts),
		Guard:       contests.Expect(req.ExpectedVersion),
	}
}

func (h *ContestsHandler) addQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	var req questionRequest
	if !decodeBody(w, r, &req) {
		return
	}

	identity, _ := auth.IdentityFrom(r.Context())
	cmd := req.command(id, identity.UserID)
	created, err := h.service.AddQuestion(r.Context(), cmd)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	sayContestVersion(w, cmd.Guard.Stored)
	httpx.JSON(w, r, http.StatusCreated, toQuestionResponse(created))
}

func (h *ContestsHandler) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	contestID, questionID, ok := h.questionRoute(w, r)
	if !ok {
		return
	}

	var req versionGuard
	if !decodeVersionQuery(w, r, &req) {
		return
	}

	identity, _ := auth.IdentityFrom(r.Context())
	guard := contests.Expect(req.ExpectedVersion)
	if err := h.service.DeleteQuestion(r.Context(), identity.UserID, contestID, guard, questionID); err != nil {
		h.fail(w, r, err)
		return
	}
	sayContestVersion(w, guard.Stored)
	httpx.NoContent(w, r)
}

type reorderRequest struct {
	// Order names every question exactly once; a partial list would duplicate
	// or lose positions.
	Order []string `json:"order"`
	versionGuard
}

func (h *ContestsHandler) reorderQuestions(w http.ResponseWriter, r *http.Request) {
	id, ok := contestIDFrom(w, r)
	if !ok {
		return
	}

	var req reorderRequest
	if !decodeBody(w, r, &req) {
		return
	}

	ordered := make([]uuid.UUID, 0, len(req.Order))
	for _, raw := range req.Order {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, r, http.StatusBadRequest, codeInvalidQuestionID,
				"The order contains an identifier that is not valid")
			return
		}
		ordered = append(ordered, parsed)
	}

	identity, _ := auth.IdentityFrom(r.Context())
	guard := contests.Expect(req.ExpectedVersion)
	if err := h.service.ReorderQuestions(r.Context(), identity.UserID, id, guard, ordered); err != nil {
		h.fail(w, r, err)
		return
	}
	sayContestVersion(w, guard.Stored)
	httpx.NoContent(w, r)
}

type saveQuestionRequest struct {
	questionRequest
	Answers []AnswerResponse `json:"answers"`
}

// saveQuestion replaces a question whole, in one transaction: a save lands
// entirely or not at all, so a change spanning several parts (a text question
// turned into a choice question, say) is checked and stored as one.
func (h *ContestsHandler) saveQuestion(w http.ResponseWriter, r *http.Request) {
	contestID, questionID, ok := h.questionRoute(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())

	var req saveQuestionRequest
	if !decodeBody(w, r, &req) {
		return
	}

	guard := contests.Expect(req.ExpectedVersion)
	saved, err := h.service.SaveQuestion(r.Context(), contests.SaveQuestionCommand{
		ActorID:     identity.UserID,
		ContestID:   contestID,
		QuestionID:  questionID,
		Kind:        req.Kind,
		Points:      req.Points,
		MaxAttempts: req.MaxAttempts,
		PenaltyPct:  req.PenaltyPct,
		IsVisible:   req.IsVisible,
		IsBonus:     req.IsBonus,
		ChoiceIDs:   req.ChoiceIDs,
		Texts:       toDomainTexts(req.Texts),
		Answers:     toDomainAnswers(req.Answers),
		Guard:       guard,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	sayContestVersion(w, guard.Stored)
	httpx.JSON(w, r, http.StatusOK, toQuestionResponse(saved))
}

type saveAnswersRequest struct {
	Answers []AnswerResponse `json:"answers"`
	versionGuard
}

// savedAnswersResponse is the question as saveAnswers left it.
type savedAnswersResponse struct {
	QuestionResponse
	// ChoiceCapExceeded is the editor's warning, as contests.SavedAnswers
	// reports it.
	ChoiceCapExceeded bool `json:"choice_cap_exceeded"`
}

// saveAnswers corrects a question's reference answers alone, the one part of
// it that stays editable once the contest has started (contests.SaveAnswers).
func (h *ContestsHandler) saveAnswers(w http.ResponseWriter, r *http.Request) {
	contestID, questionID, ok := h.questionRoute(w, r)
	if !ok {
		return
	}
	identity, _ := auth.IdentityFrom(r.Context())

	var req saveAnswersRequest
	if !decodeBody(w, r, &req) {
		return
	}

	guard := contests.Expect(req.ExpectedVersion)
	saved, err := h.service.SaveAnswers(r.Context(), contests.SaveAnswersCommand{
		ActorID:    identity.UserID,
		ContestID:  contestID,
		QuestionID: questionID,
		Answers:    toDomainAnswers(req.Answers),
		Guard:      guard,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	sayContestVersion(w, guard.Stored)
	httpx.JSON(w, r, http.StatusOK, savedAnswersResponse{
		QuestionResponse:  toQuestionResponse(saved.Question),
		ChoiceCapExceeded: saved.ChoiceCapExceeded,
	})
}

func (h *ContestsHandler) questionRoute(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	contestID, ok := contestIDFrom(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	questionID, err := uuid.Parse(chi.URLParam(r, questionIDParam))
	if err != nil {
		httpx.Error(w, r, http.StatusBadRequest, codeInvalidQuestionID, "Question identifier is not valid")
		return uuid.Nil, uuid.Nil, false
	}
	return contestID, questionID, true
}

func toDomainAnswers(in []AnswerResponse) []contests.Answer {
	out := make([]contests.Answer, 0, len(in))
	for _, a := range in {
		out = append(out, contests.Answer{MatchKind: a.MatchKind, Value: a.Value})
	}
	return out
}

func toDomainTexts(in map[string]QuestionTextResponse) map[string]contests.QuestionText {
	if in == nil {
		return nil
	}
	out := make(map[string]contests.QuestionText, len(in))
	for lang, text := range in {
		out[lang] = contests.QuestionText{Title: text.Title, BodyMD: text.BodyMD, Choices: text.Choices}
	}
	return out
}
