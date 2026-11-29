package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/devrdn/olymp-db-platform/backend/internal/auth"
	"github.com/devrdn/olymp-db-platform/backend/internal/clarifications"
	"github.com/devrdn/olymp-db-platform/backend/internal/connector"
	"github.com/devrdn/olymp-db-platform/backend/internal/contests"
	"github.com/devrdn/olymp-db-platform/backend/internal/federation"
	"github.com/devrdn/olymp-db-platform/backend/internal/leaderboard"
	"github.com/devrdn/olymp-db-platform/backend/internal/microsoft"
	"github.com/devrdn/olymp-db-platform/backend/internal/monitor"
	"github.com/devrdn/olymp-db-platform/backend/internal/participation"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/httpx"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/retry"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryproxy"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryrunner"
	"github.com/devrdn/olymp-db-platform/backend/internal/recovery"
	"github.com/devrdn/olymp-db-platform/backend/internal/registrations"
	"github.com/devrdn/olymp-db-platform/backend/internal/signup"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
)

// errorRow is how one domain error answers a request, wherever it surfaces. A
// row, not a case in each handler's switch, so the answer to a sentinel is
// decided in one place.
type errorRow struct {
	err    error
	status int
	code   httpx.Code
	// message is the text sent to the client; empty sends the error's own text.
	message string
	// logAs, when set, logs the error at Error level under this message, for
	// answers an operator must hear about.
	logAs string
	// retryAfter is the Retry-After of an error that does not carry its own
	// wait (sayRetryAfter).
	retryAfter time.Duration
}

// contestChangedRow answers a write refused because the contest moved since
// it was read, on every handler that can meet it: the contests table, the
// reveal and the game's typed saves.
var contestChangedRow = errorRow{err: contests.ErrContestChanged, status: http.StatusConflict, code: codeContestChanged}

// errorTable is a domain package's errors, answered. Rows are matched in order
// with errors.Is, so a wrapped sentinel finds its row.
type errorTable []errorRow

// with returns a table that answers the overrides first and everything else as
// t does, for a handler whose contract names one error differently. t is not
// changed.
func (t errorTable) with(overrides ...errorRow) errorTable {
	derived := make(errorTable, 0, len(overrides)+len(t))
	derived = append(derived, overrides...)
	return append(derived, t...)
}

// answer writes the response for err and reports whether a row matched; an
// unknown error is left to the caller.
func (t errorTable) answer(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) bool {
	for _, row := range t {
		if !errors.Is(err, row.err) {
			continue
		}
		if row.logAs != "" {
			log.ErrorContext(r.Context(), row.logAs, "error", err)
		}
		sayRetryAfter(w, err, row.retryAfter)
		message := row.message
		if message == "" {
			message = err.Error()
		}
		httpx.Error(w, r, row.status, row.code, message)
		return true
	}
	return false
}

// sayRetryAfter sets Retry-After to err's own wait when it carries one
// (retry.Delay), and to fallback otherwise; to nothing when neither says.
// The refusing code decides that wait: the rest of the window for a window
// only the caller spends, such as its own password changes, and the whole
// window for one shared with others, so its rest cannot time their attempts.
func sayRetryAfter(w http.ResponseWriter, err error, fallback time.Duration) {
	wait, ok := retry.Delay(err)
	if !ok {
		wait = fallback
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retry.Seconds(wait)))
	}
}

// joined concatenates tables, so rows shared by several packages
// (standingErrors) are written once.
func joined(tables ...errorTable) errorTable {
	var all errorTable
	for _, t := range tables {
		all = append(all, t...)
	}
	return all
}

// budgetErrors answers what a request budget refuses with besides a spent
// budget, which answerBudgetError answers from its own declaration: an empty
// typed key, the caller's, and a counter that could not be kept, ours, whose
// cause goes to the log only.
var budgetErrors = errorTable{
	// The caller's own request: the field the budget is keyed by was left out.
	{err: httpx.ErrTypedKeyEmpty, status: http.StatusBadRequest, code: codeInvalidRequest,
		message: "A required field is empty"},
	{err: httpx.ErrBudgetUnavailable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a request budget could not be counted"},
}

// answerBudgetError answers what httpx.Budgets.Charge returns, wherever a
// budget is charged: a spent budget as 429 under the code and text it was
// declared with and Retry-After its window; an unreadable address as ours, a
// 500 with no Retry-After, since waiting never helps; anything else from
// budgetErrors.
// TestEveryBudgetErrorHasItsAnswer walks both.
func answerBudgetError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) bool {
	if errors.Is(err, httpx.ErrAddressUnreadable) {
		warnUnreadableAddress(r, log, err)
		httpx.Error(w, r, http.StatusInternalServerError, httpx.CodeInternalError, "Internal server error")
		return true
	}
	var spent *httpx.Refusal
	if errors.As(err, &spent) {
		return errorTable{{err: httpx.ErrBudgetSpent, status: http.StatusTooManyRequests,
			code: spent.Code(), message: spent.Message(), retryAfter: spent.RetryAfter()}}.answer(w, r, log, err)
	}
	return budgetErrors.answer(w, r, log, err)
}

// warnUnreadableAddress tells the operator which route met a request whose
// address could not be read. A Warn, not an Error: the code is right, and the
// listener or proxy in front of it is not. It logs the route's pattern, never
// the path the client typed.
func warnUnreadableAddress(r *http.Request, log *slog.Logger, err error) {
	route := "an unmatched route"
	if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
		route = rctx.RoutePattern()
	}
	log.WarnContext(r.Context(), "a request was refused because its client address could not be read",
		"route", r.Method+" "+route, "error", err)
}

// standingErrors answers the participation gate's refusals
// (contests.Gate.StandingOf), which the console, play screen, events channel
// and answer route all meet. Composed into participationErrors and
// contestsErrors and walked by both their tests.
var standingErrors = errorTable{
	// One answer whether the caller never registered, was disqualified, or
	// named someone else's contest: telling them apart would reveal rosters and
	// which contests exist.
	{err: contests.ErrNotAParticipant, status: http.StatusForbidden, code: codeNotAParticipant,
		message: "The caller is not taking part in this contest"},
	{err: contests.ErrContestNotRunning, status: http.StatusConflict, code: codeContestNotRunning,
		message: "The contest is not running"},
	// A code of its own because the play screen stops for good on this one and
	// keeps waiting on contest_not_running.
	{err: contests.ErrContestEnded, status: http.StatusConflict, code: codeContestEnded,
		message: "The contest has ended"},
	{err: contests.ErrParticipantFinished, status: http.StatusConflict, code: codeContestFinished,
		message: "The contest has ended for this participant"},
	{err: contests.ErrDeadlinePassed, status: http.StatusConflict, code: codeDeadlinePassed,
		message: "The deadline for this contest has passed"},
	// Explicit, because the participant can act on "wrong network", unlike a
	// bare 403.
	{err: contests.ErrAddressNotAllowed, status: http.StatusForbidden, code: codeAddressNotAllowed,
		message: "This contest is only available from the university network"},
}

// participationErrors answers every error in participation.Errors() and the
// gate's refusals admission passes on, wherever a participant route is
// admitted. TestEveryParticipationErrorHasItsAnswer walks both.
var participationErrors = joined(errorTable{
	// Ours, not the participant's: the cause goes to the log only.
	{err: participation.ErrUnavailable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a participant's request could not be admitted"},
	{err: participation.ErrInvalidContest, status: http.StatusBadRequest, code: auth.CodeInvalidContestID,
		message: "Contest identifier is not valid"},
	{err: participation.ErrTooManyReads, status: http.StatusTooManyRequests, code: codePlayReadTooOften,
		message:    "This participant is loading the contest faster than this installation allows",
		retryAfter: queryRetryAfter},
}, standingErrors)

// queryproxyErrors answers every error in queryproxy.Errors(), and
// admission's, since every query is admitted first.
// TestEveryQueryproxyErrorHasItsAnswer walks that list.
var queryproxyErrors = joined(errorTable{
	// 409, not 403: where the contest stands for this participant, not a
	// permission, and it changes once there is something to answer again.
	{err: queryproxy.ErrNothingLeftToAnswer, status: http.StatusConflict, code: codeNothingLeftToAnswer},
	{err: queryproxy.ErrNoGameYet, status: http.StatusConflict, code: codeNoGameYet,
		message: "The contest has no game database yet"},
	// 503, not 500: the game cluster has reached its operator's disk budget,
	// which is a state, not a fault. Logged too, since participants are now
	// being turned away.
	{err: queryproxy.ErrNoRoomForDatabase, status: http.StatusServiceUnavailable, code: codeGameClusterFull,
		message: "The game cluster has no room for another copy of this contest",
		logAs:   "the game cluster has no room for a participant's database"},
	// Ours, not the participant's: the cause goes to the log only.
	{err: queryproxy.ErrUnavailable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a participant's request could not be answered"},
	// The database's message withheld because the contest hides its schema.
	{err: queryproxy.ErrDatabaseDeclined, status: http.StatusBadRequest, code: codeQueryDeclined},
	// A rule of the game, not an outage: the interface simply does not offer
	// the panel.
	{err: queryproxy.ErrSchemaHidden, status: http.StatusForbidden, code: codeSchemaHidden,
		message: "This contest does not show the game's schema"},
	// 409, like nothing_left_to_answer: the contest's policy refuses, not a
	// permission the caller lacks.
	{err: queryproxy.ErrResetReadOnly, status: http.StatusConflict, code: codeResetReadOnly,
		message: "This contest is read-only, so a participant's database has nothing to reset"},
	{err: queryproxy.ErrResetTooOften, status: http.StatusTooManyRequests, code: codeResetTooOften,
		message:    "This participant has reset their database as often as allowed for now",
		retryAfter: queryproxy.ResetWindow},
}, participationErrors)

// queryRetryAfter is long enough for a slot to be free: the limiter is a
// sliding minute, so a full window always clears.
const queryRetryAfter = time.Minute

// queryrunnerErrors answers every error in queryrunner.Outcomes() (walked by
// TestEveryQueryRunnerOutcomeHasItsAnswer), plus a journal that could not be
// opened.
var queryrunnerErrors = errorTable{
	{err: queryrunner.ErrTimeout, status: http.StatusGatewayTimeout, code: codeQueryTimedOut},
	{err: queryrunner.ErrCanceled, status: http.StatusRequestTimeout, code: codeQueryCancelled,
		message: "The caller stopped waiting"},
	{err: queryrunner.ErrBusy, status: http.StatusServiceUnavailable, code: codeQueryBusy},
	{err: queryrunner.ErrAlreadyRunning, status: http.StatusConflict, code: codeQueryAlreadyRunning},
	// One code whether the runner or a façade's pre-check caught the caller:
	// one limit, checked in two places.
	{err: queryrunner.ErrTooManyQueries, status: http.StatusTooManyRequests, code: codeQueryTooOften,
		message:    "This caller is asking faster than this installation allows",
		retryAfter: queryRetryAfter},
	{err: queryrunner.ErrDiskFull, status: http.StatusConflict, code: codeQueryDiskFull},
	{err: queryrunner.ErrResultTooLarge, status: http.StatusBadRequest, code: codeQueryResultTooLarge},
	// The journal row could not be opened, so the query never ran. Ours; none
	// of the database's words go out.
	{err: queryrunner.ErrJournalUnavailable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a query could not be journalled"},
}

// callerLeft answers an error that the client's going away caused while the
// service waited on its behalf, as the console answers it: 408
// query_cancelled, not logged. Only when the request's own context ended, so a
// cancellation of ours is still answered as a failure.
func callerLeft(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) bool {
	if r.Context().Err() == nil || !errors.Is(err, context.Canceled) {
		return false
	}
	return queryrunnerErrors.answer(w, r, log, fmt.Errorf("%w: %w", queryrunner.ErrCanceled, err))
}

// usersErrors answers every error in users.Errors() (walked by
// TestEveryUsersErrorHasItsAnswer).
var usersErrors = errorTable{
	{err: users.ErrNotFound, status: http.StatusNotFound, code: codeNotFound,
		message: "User not found"},
	{err: users.ErrLoginTaken, status: http.StatusConflict, code: codeLoginTaken,
		message: "This login is already in use"},
	{err: users.ErrEmailTaken, status: http.StatusConflict, code: codeEmailTaken,
		message: "This email is already in use"},
	// 409, not 403: the caller has the right, and the installation's state
	// refuses.
	{err: users.ErrLastAdministrator, status: http.StatusConflict, code: codeLastAdministrator},
	{err: users.ErrCannotActOnSelf, status: http.StatusBadRequest, code: codeCannotActOnSelf,
		message: "This operation cannot be performed on your own account"},
	{err: users.ErrReasonRequired, status: http.StatusBadRequest, code: codeReasonRequired,
		message: "A reason is required"},
	// 409, not 403: the caller has the right, and the deleted account's state
	// refuses.
	{err: users.ErrAccountDeleted, status: http.StatusConflict, code: codeAccountDeleted,
		message: "This account is deleted"},
	// Reuses the code auth's sign-in refusal answers with; the client already
	// has a message for it.
	{err: users.ErrAccountBlocked, status: http.StatusConflict, code: codeAccountBlocked,
		message: "This account is blocked"},
	{err: users.ErrTooManyAccounts, status: http.StatusBadRequest, code: codeTooManyAccounts},
	{err: users.ErrUnknownRole, status: http.StatusBadRequest, code: codeUnknownRole,
		message: "One of the roles does not exist"},
	{err: users.ErrRosterTooLarge, status: http.StatusBadRequest, code: codeInvalidRequest},
	// Above ErrInvalidAccount, which it wraps.
	{err: users.ErrLoginHasDot, status: http.StatusBadRequest, code: codeLoginHasDot,
		message: "A new login must not contain a dot"},
	{err: users.ErrInvalidAccount, status: http.StatusBadRequest, code: codeInvalidRequest},
	// Only changing one's own password can be refused for strength; resets and
	// imports generate theirs. The unchanged-password case gets a sentence,
	// since the sentinel's text is written for a log.
	{err: users.ErrWeakPassword, status: http.StatusBadRequest, code: codeWeakPassword},
	{err: users.ErrSamePassword, status: http.StatusBadRequest, code: codeSamePassword,
		message: "Choose a password different from the current one"},
	{err: users.ErrWrongPassword, status: http.StatusBadRequest, code: codeWrongPassword,
		message: "Current password is incorrect"},
	// The deployment's to mend, as for the test message; refused before any
	// account or password changed.
	{err: users.ErrMailOff, status: http.StatusConflict, code: codeMailOff,
		message: "Email is off on this installation, so sign-in details cannot be emailed"},
	// Ours if any of these arrives: federation answers a lost race by entering
	// the account that won it, and the others with refusals of its own.
	{err: users.ErrExternalIdentityTaken, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "an external identity was linked twice"},
	{err: users.ErrStaffNotLinkable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a staff account's refusal to link reached a handler"},
	{err: users.ErrUnverifiedNotLinkable, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "an unverified account's refusal to link reached a handler"},
	{err: users.ErrIssuerAlreadyLinked, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "a second identity's refusal to link reached a handler"},
	{err: users.ErrIdentityNotFound, status: http.StatusNotFound, code: codeIdentityNotFound,
		message: "This sign-in service is no longer linked to the account"},
	// Answered only by the external sign-in's redirect.
	{err: users.ErrIdentityUnlinked, status: http.StatusInternalServerError, code: httpx.CodeInternalError,
		message: "Internal server error",
		logAs:   "an unlinked identity's refusal to link reached a handler"},
	{err: users.ErrUnlinkedIdentityNotFound, status: http.StatusNotFound, code: codeUnlinkedIdentityNotFound,
		message: "This sign-in service is already allowed again"},
}

// monitorErrors answers every error in monitor.Errors() (walked by
// TestEveryMonitorErrorHasItsAnswer). The profile derives its own codes with
// with (profileMonitorErrors).
var monitorErrors = errorTable{
	{err: monitor.ErrParticipantNotFound, status: http.StatusNotFound, code: codeMonitorParticipantNotFound,
		message: "No such participant in this contest"},
	{err: monitor.ErrRevisionNotFound, status: http.StatusNotFound, code: codeMonitorRevisionNotFound,
		message: "No such revision of this participant"},
	{err: monitor.ErrInvalidCursor, status: http.StatusBadRequest, code: codeMonitorInvalidCursor},
	// Both filters share one code; the error's own text says which was refused.
	{err: monitor.ErrInvalidFeedFilter, status: http.StatusBadRequest, code: codeMonitorInvalidFilter},
	{err: monitor.ErrInvalidQueryFilter, status: http.StatusBadRequest, code: codeMonitorInvalidFilter},
	{err: monitor.ErrSignalsTooOften, status: http.StatusTooManyRequests, code: codeSignalsTooOften,
		message:    "Too many signal batches this minute; keep them and send them later",
		retryAfter: monitor.SignalRetryAfter()},
	{err: monitor.ErrBatchTooLarge, status: http.StatusBadRequest, code: codeSignalsBatchTooLarge},
	// 409, not 429: refused by what this registration has already stored, not
	// by speed, so the collector should drop the batch rather than retry
	// (docs/ARCHITECTURE.md §9.4).
	{err: monitor.ErrTooManyEvents, status: http.StatusConflict, code: codeSignalsTooManyStored},
}

// leaderboardErrors answers every error in leaderboard.Errors() (walked by
// TestEveryLeaderboardErrorHasItsAnswer), for the tables and the results
// export alike.
var leaderboardErrors = errorTable{
	{err: leaderboard.ErrNotFound, status: http.StatusNotFound, code: codeNotFound,
		message: "Resource not found"},
	{err: leaderboard.ErrNotAParticipant, status: http.StatusForbidden, code: codeNotAParticipant,
		message: "The caller is not taking part in this contest"},
	{err: leaderboard.ErrNotRevealable, status: http.StatusConflict, code: codeLeaderboardNotRevealable},
	{err: leaderboard.ErrInvalidReport, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: leaderboard.ErrUnknownRegistration, status: http.StatusUnprocessableEntity, code: codeResultsUnknownRegistration,
		message: "A registration in the list is not on this contest's table"},
	{err: leaderboard.ErrEmailForbidden, status: http.StatusForbidden, code: codeResultsEmailForbidden,
		message: "Email addresses are exported only by an account holding users.manage"},
	{err: leaderboard.ErrTooManyRows, status: http.StatusConflict, code: codeResultsTooManyRows},
}

// clarificationsErrors answers every error in clarifications.Errors() (walked
// by TestEveryClarificationsErrorHasItsAnswer), for both the participant's
// routes and the staff's.
var clarificationsErrors = errorTable{
	{err: clarifications.ErrQuestionTooLong, status: http.StatusBadRequest, code: codeClarificationTooLong},
	{err: clarifications.ErrAnswerTooLong, status: http.StatusBadRequest, code: codeClarificationAnswerTooLong},
	{err: clarifications.ErrAnnouncementTooLong, status: http.StatusBadRequest, code: codeAnnouncementTooLong},
	{err: clarifications.ErrEmpty, status: http.StatusBadRequest, code: codeClarificationEmpty},
	{err: clarifications.ErrTextInvalid, status: http.StatusBadRequest, code: codeClarificationTextInvalid},
	{err: clarifications.ErrInvalidVisibility, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: clarifications.ErrInvalidCursor, status: http.StatusBadRequest, code: codeClarificationInvalidCursor},
	{err: clarifications.ErrTooManyOpen, status: http.StatusConflict, code: codeClarificationTooManyOpen},
	{err: clarifications.ErrTooOften, status: http.StatusTooManyRequests, code: codeClarificationTooOften,
		retryAfter: clarifications.RetryAfter()},
	// One answer for a clarification that does not exist and one of another
	// contest, so an id says nothing about where it belongs.
	{err: clarifications.ErrNotFound, status: http.StatusNotFound, code: codeClarificationNotFound},
	{err: clarifications.ErrQuestionNotFound, status: http.StatusNotFound, code: codeQuestionNotFound,
		message: "No such question in this contest"},
	{err: clarifications.ErrContestNotFound, status: http.StatusNotFound, code: codeNotFound,
		message: "Contest not found"},
	{err: clarifications.ErrAlreadyAnswered, status: http.StatusConflict, code: codeClarificationAlreadyAnswered},
	{err: clarifications.ErrNotAnswered, status: http.StatusConflict, code: codeClarificationNotAnswered},
	{err: clarifications.ErrClosed, status: http.StatusConflict, code: codeClarificationsClosed},
}

// registrationsErrors answers every error in registrations.Errors() (walked
// by TestEveryRegistrationsErrorHasItsAnswer).
var registrationsErrors = errorTable{
	{err: registrations.ErrInvalidName, status: http.StatusBadRequest, code: codeRegistrationInvalidName},
	{err: registrations.ErrInvalidEmail, status: http.StatusBadRequest, code: codeRegistrationInvalidEmail},
	{err: registrations.ErrFull, status: http.StatusConflict, code: codeRegistrationFull},
	{err: registrations.ErrNotFound, status: http.StatusNotFound, code: codeRegistrationNotFound},
	// Parse refuses what the account would; this keeps a rule added to users
	// alone the person's mistake rather than a 500.
	{err: users.ErrInvalidAccount, status: http.StatusBadRequest, code: codeInvalidRequest,
		message: "the registration details are not valid"},
}

// signupErrors answers every error in signup.Errors() (walked by
// TestEverySignupErrorHasItsAnswer).
var signupErrors = errorTable{
	// 404, like the routes that are not mounted when sign-up is off.
	{err: signup.ErrNotAvailable, status: http.StatusNotFound, code: codeSignupNotAvailable},
	{err: signup.ErrWrongCode, status: http.StatusBadRequest, code: codeSignupWrongCode},
	{err: signup.ErrCodeExpired, status: http.StatusGone, code: codeSignupCodeExpired,
		message: signupExpiredMessage},
	{err: signup.ErrTooSoon, status: http.StatusTooManyRequests, code: codeSignupTooSoon,
		retryAfter: signup.ResendCooldown},
	{err: signup.ErrFull, status: http.StatusServiceUnavailable, code: codeSignupFull},
	{err: signup.ErrMailBudget, status: http.StatusTooManyRequests, code: codeTooManyAttempts,
		retryAfter: mailWindowCeiling},
	{err: signup.ErrTooManyCodes, status: http.StatusTooManyRequests, code: codeTooManyAttempts,
		retryAfter: mailWindowCeiling},
}

// mailWindowCeiling is the longest window behind the self-service mail
// refusals, a day. The services say which window refused (retry.After); a
// sentinel that arrives without it waits the longest it could.
const mailWindowCeiling = 24 * time.Hour

// signupExpiredMessage is written out because a spent sign-up whose address
// an account took since is answered with it too (signupAnswers).
const signupExpiredMessage = "The code has expired or was tried too often; sign up again"

// recoveryErrors answers every error in recovery.Errors() (walked by
// TestEveryRecoveryErrorHasItsAnswer).
var recoveryErrors = errorTable{
	{err: recovery.ErrInvalidLink, status: http.StatusGone, code: codeResetLinkInvalid},
	{err: recovery.ErrTooManyLinks, status: http.StatusTooManyRequests, code: codeTooManyAttempts,
		retryAfter: mailWindowCeiling},
	{err: recovery.ErrMailBudget, status: http.StatusTooManyRequests, code: codeTooManyAttempts,
		retryAfter: mailWindowCeiling},
}

// externalSignInRedirects answers what a sign-in through a provider meets:
// federation.Errors(), federation.PassedThrough(), connector.Errors(),
// microsoft.Errors() and auth's refusal (walked by
// TestEveryExternalSignInErrorHasItsRedirect). The browser
// is sent to the sign-in page with the code, since the callback is a
// navigation. An outage is logged as an error, a refusal as a warning.
var externalSignInRedirects = []struct {
	err    error
	code   httpx.Code
	outage bool
}{
	{err: federation.ErrStaffAccount, code: codeExternalSignInStaffAccount},
	{err: federation.ErrSignupClosed, code: codeExternalSignInClosed},
	// A deleted account is answered as a blocked one, as the password
	// sign-in answers it.
	{err: users.ErrAccountBlocked, code: codeAccountBlocked},
	{err: users.ErrAccountDeleted, code: codeAccountBlocked},
	{err: auth.ErrAccountBlocked, code: codeAccountBlocked},
	{err: users.ErrNotFound, code: codeExternalSignInFailed},
	{err: users.ErrEmailTaken, code: codeExternalSignInFailed},
	{err: users.ErrLoginTaken, code: codeExternalSignInFailed},
	{err: users.ErrInvalidAccount, code: codeExternalSignInFailed},
	{err: federation.ErrInvalidClaims, code: codeExternalSignInFailed},
	// Refused on every try, so the person is sent to an administrator, not
	// back to the button.
	{err: federation.ErrIdentityConflict, code: codeExternalSignInConflict},
	// The holder can lift this one: a password reset link proves the address.
	{err: federation.ErrUnverifiedAccount, code: codeExternalSignInUnverified},
	// Only an administrator lifts this one.
	{err: users.ErrIdentityUnlinked, code: codeExternalSignInUnlinked},
	{err: connector.ErrSignInRefused, code: codeExternalSignInFailed},
	{err: connector.ErrExchangeFailed, code: codeExternalSignInFailed},
	{err: connector.ErrKeysUnavailable, code: codeExternalSignInFailed, outage: true},
	{err: connector.ErrInvalidToken, code: codeExternalSignInFailed},
	{err: microsoft.ErrTenantNotAllowed, code: codeExternalSignInConflict},
	{err: connector.ErrStateInvalid, code: codeExternalSignInFailed},
	{err: connector.ErrStateExpired, code: codeExternalSignInFailed},
	{err: errSignInSwitchedOff, code: codeExternalSignInUnavailable},
}

// externalSignInCode is the code err sends the browser back with, whether
// it is an outage, and whether a row named it; anything unlisted is a
// failed sign-in an operator must hear about.
func externalSignInCode(err error) (code httpx.Code, outage, listed bool) {
	for _, row := range externalSignInRedirects {
		if errors.Is(err, row.err) {
			return row.code, row.outage, true
		}
	}
	return codeExternalSignInFailed, true, false
}

// contestsErrors answers every error in contests.Errors() (walked by
// TestEveryContestsErrorHasItsAnswer). Staff routes answer account refusals
// first (contestUserErrors); gate refusals come from standingErrors.
//
// The contract: 404 for what is not there, 400 for a request that could never
// be right, 409 for one that is right but not now, 422 for one that is
// understood and cannot be met.
var contestsErrors = joined(errorTable{
	{err: contests.ErrNotFound, status: http.StatusNotFound, code: codeNotFound,
		message: "Contest not found"},
	// Also the answer for a question of another contest: that it exists
	// elsewhere is not the caller's business.
	{err: contests.ErrQuestionNotFound, status: http.StatusNotFound, code: codeQuestionNotFound,
		message: "No such question in this contest"},
	{err: contests.ErrStoryNotFound, status: http.StatusNotFound, code: codeStoryNotFound,
		message: "This contest has no story yet"},
	{err: contests.ErrParticipantNotFound, status: http.StatusNotFound, code: codeParticipantNotFound,
		message: "Participant not found"},
	{err: contests.ErrManagerNotFound, status: http.StatusNotFound, code: codeManagerNotFound,
		message: "This user does not staff the contest"},

	// 422: the contest has more questions than one package holds. Its own code,
	// since there is no field for the caller to correct.
	{err: contests.ErrPackageTooLarge, status: http.StatusUnprocessableEntity, code: codePackageTooLarge},
	// ContestsHandler.fail answers this with the list of problems; this row is
	// the same answer without it, for the bare sentinel.
	{err: contests.ErrNotPublishable, status: http.StatusUnprocessableEntity, code: codeNotPublishable,
		message: notPublishableMessage},

	{err: contests.ErrInvalidTransition, status: http.StatusConflict, code: codeInvalidTransition},
	// Its own code: the request was legal when sent, so the interface says to
	// look again rather than that it was wrong.
	{err: contests.ErrStatusChanged, status: http.StatusConflict, code: codeStatusChanged},
	contestChangedRow,
	{err: contests.ErrNotEditable, status: http.StatusConflict, code: codeNotEditable},
	{err: contests.ErrFreezeAlreadyReached, status: http.StatusConflict, code: codeFreezeAlreadyReached},
	{err: contests.ErrICPCStartLocked, status: http.StatusConflict, code: codeICPCStartLocked},
	{err: contests.ErrBonusNeedsPoints, status: http.StatusConflict, code: codeBonusNeedsPoints},
	// 409: right once the enrolment changes, not now.
	{err: contests.ErrVisibilityNeedsInviteOnly, status: http.StatusConflict, code: codeVisibilityNeedsInviteOnly},
	{err: contests.ErrOwnerImmutable, status: http.StatusConflict, code: codeOwnerImmutable},
	{err: contests.ErrAlreadyEnrolled, status: http.StatusConflict, code: codeAlreadyEnrolled},
	{err: contests.ErrEnrollmentClosed, status: http.StatusConflict, code: codeEnrollmentClosed},
	// Explicit: the person can act on it by signing in with a different address.
	{err: contests.ErrTrustedEmailRequired, status: http.StatusForbidden, code: codeTrustedEmailRequired,
		message: "This contest is open only to people with a verified address in the installation's email domain"},
	{err: contests.ErrTrustedDomainUnset, status: http.StatusBadRequest, code: codeTrustedDomainUnset,
		message: "This installation has no trusted email domain, so a contest cannot be limited to it"},
	{err: contests.ErrParticipantStarted, status: http.StatusConflict, code: codeParticipantStarted},
	{err: contests.ErrStaffCannotParticipate, status: http.StatusConflict, code: codeStaffCannotParticipate},
	{err: contests.ErrParticipantCannotBeStaff, status: http.StatusConflict, code: codeParticipantCannotBeStaff},

	// A request that could never be right; the error's text says why.
	{err: contests.ErrGraceNotLonger, status: http.StatusBadRequest, code: codeGraceNotLonger},
	{err: contests.ErrInvalidContest, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: contests.ErrInvalidQuestion, status: http.StatusBadRequest, code: codeInvalidRequest},
	// Above ErrInvalidAnswer, which it wraps. 422: the list is well formed;
	// the question's state is what refuses it.
	{err: contests.ErrNoReferenceAnswer, status: http.StatusUnprocessableEntity, code: codeNoReferenceAnswer,
		message: "Once the contest has started, a question keeps at least one accepted answer"},
	{err: contests.ErrInvalidAnswer, status: http.StatusBadRequest, code: codeInvalidRequest},
	// 422: the pattern is valid; what it costs to grade is what is refused.
	{err: contests.ErrAnswerPatternTooComplex, status: http.StatusUnprocessableEntity, code: codeAnswerPatternTooComplex,
		message: "This pattern is too complex to check answers against quickly; simplify it or split it into several answers"},
	{err: contests.ErrInvalidPolicy, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: contests.ErrInvalidRole, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: contests.ErrUnknownLanguage, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: contests.ErrRosterTooLarge, status: http.StatusBadRequest, code: codeInvalidRequest},
	{err: contests.ErrQueryTooLong, status: http.StatusBadRequest, code: codeInvalidRequest},

	// What a participant meets submitting an answer.
	{err: contests.ErrAnswerTooLong, status: http.StatusBadRequest, code: codeAnswerTooLong},
	// The caller's own malformed request: the interface only sends an option id
	// for a choice question.
	{err: contests.ErrNotAChoice, status: http.StatusBadRequest, code: codeAnswerNotAChoice,
		message: "A choice question takes one of its own option identifiers"},
	{err: contests.ErrQuestionClosed, status: http.StatusConflict, code: codeQuestionClosed,
		message: "This question is already answered correctly, or every attempt has been used"},
	// The server enforces sequential order (§6.1.1): naming a question not yet
	// open is a 409, a fact about its state.
	{err: contests.ErrQuestionNotOpen, status: http.StatusConflict, code: codeQuestionNotOpen,
		message: "A question ordered before this one is not closed yet"},
	// Another writer held the registration past the bounded wait; the answer
	// was not recorded and a moment later it will be.
	{err: contests.ErrRegistrationBusy, status: http.StatusServiceUnavailable, code: codeRegistrationBusy,
		message: "The answer could not be recorded just now; try again in a moment", retryAfter: time.Second},
	// Answers held the registrations past the rejudge's bounded wait, or the
	// database ended a statement of it; nothing was regraded and a moment
	// later it can be. A rejudge refused for a taken slot carries its own,
	// longer wait (enterRejudge).
	{err: contests.ErrRejudgeBusy, status: http.StatusServiceUnavailable, code: codeRejudgeBusy,
		message: "The rejudge could not be carried out just now; try it again in a moment", retryAfter: time.Second},
	// The request is well formed and names real things; it asks for more
	// than one rejudge does.
	{err: contests.ErrRejudgeScopeTooLarge, status: http.StatusUnprocessableEntity, code: codeRejudgeScopeTooLarge,
		message: "The rejudge covers too much at once; rejudge fewer questions or participants at a time"},
	{err: contests.ErrRejudgeLossesUnconfirmed, status: http.StatusConflict, code: codeRejudgeLossesUnconfirmed,
		message: "The rejudge takes points away from participants; confirm that to apply it"},
	{err: contests.ErrRejudgeNotAvailable, status: http.StatusConflict, code: codeRejudgeNotAvailable,
		message: "A contest is rejudged only while it runs or once it has finished"},
	// The apply answers it with the plan as it is now (ContestsHandler.fail).
	{err: contests.ErrRejudgePlanChanged, status: http.StatusConflict, code: codeRejudgePlanChanged,
		message: rejudgePlanChangedMessage},
}, standingErrors)

// notPublishableMessage is what an unready contest is told, with or without the
// list of problems.
const notPublishableMessage = "The contest is not ready to publish"

// rejudgePlanChangedMessage is what an apply whose plan changed is told, with
// or without the plan as it is now.
const rejudgePlanChangedMessage = "The rejudge would no longer do what its preview showed; look at the preview again"
