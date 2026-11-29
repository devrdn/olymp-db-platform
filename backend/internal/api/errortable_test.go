package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/cache"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/httpx"
	"github.com/devrdn/olymp-db-platform/backend/internal/platform/retry"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryproxy"
	"github.com/devrdn/olymp-db-platform/backend/internal/queryrunner"
	"github.com/devrdn/olymp-db-platform/backend/internal/recovery"
	"github.com/devrdn/olymp-db-platform/backend/internal/registrations"
	"github.com/devrdn/olymp-db-platform/backend/internal/signup"
	"github.com/devrdn/olymp-db-platform/backend/internal/users"
)

// answered is what one error turned into: the response a client sees, and
// whether an operator was told.
type answered struct {
	status     int
	code       string
	message    string
	retryAfter string
	logged     bool
}

func answer(t *testing.T, table errorTable, err error) (answered, bool) {
	t.Helper()
	return answerBy(t, table.answer, err)
}

// answerBy is answer for a function that answers like a table.
func answerBy(t *testing.T, answerer func(http.ResponseWriter, *http.Request, *slog.Logger, error) bool, err error) (answered, bool) {
	t.Helper()
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	if !answerer(rec, req, log, err) {
		return answered{}, false
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), decodeErr)
	}
	return answered{
		status: rec.Code, code: body.Error.Code, message: body.Error.Message,
		retryAfter: rec.Header().Get("Retry-After"),
		logged:     strings.Contains(logs.String(), "level=ERROR"),
	}, true
}

// The expected values are written out, not derived: they are the contract the
// interface reads codes from. Every participant route is admitted through
// participation, so the gate's refusals arrive through it and answer the same
// on every route.
func TestEveryParticipationErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		contests.ErrNotAParticipant: {status: http.StatusForbidden, code: "not_a_participant",
			message: "The caller is not taking part in this contest"},
		contests.ErrContestNotRunning: {status: http.StatusConflict, code: "contest_not_running",
			message: "The contest is not running"},
		contests.ErrContestEnded: {status: http.StatusConflict, code: "contest_ended",
			message: "The contest has ended"},
		contests.ErrParticipantFinished: {status: http.StatusConflict, code: "contest_finished",
			message: "The contest has ended for this participant"},
		contests.ErrDeadlinePassed: {status: http.StatusConflict, code: "deadline_passed",
			message: "The deadline for this contest has passed"},
		contests.ErrAddressNotAllowed: {status: http.StatusForbidden, code: "address_not_allowed",
			message: "This contest is only available from the university network"},
		participation.ErrUnavailable: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		participation.ErrInvalidContest: {status: http.StatusBadRequest, code: "invalid_contest_id",
			message: "Contest identifier is not valid"},
		participation.ErrTooManyReads: {status: http.StatusTooManyRequests, code: "play_read_too_often",
			message: "This participant is loading the contest faster than this installation allows", retryAfter: "60"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	gate := []error{
		contests.ErrNotAParticipant, contests.ErrContestNotRunning, contests.ErrContestEnded,
		contests.ErrParticipantFinished, contests.ErrDeadlinePassed, contests.ErrAddressNotAllowed,
	}
	for _, err := range append(participation.Errors(), gate...) {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			for name, table := range map[string]errorTable{"participation": participationErrors, "queryproxy": queryproxyErrors} {
				got, ok := answer(t, table, err)
				if !ok {
					t.Fatalf("the %s table has no row for it, so it would reach the client as internal_error", name)
				}
				if got != expected {
					t.Errorf("%s answered %+v, want %+v", name, got, expected)
				}
			}
			// Wrapped, as admission hands several over, it still finds its row.
			wrapped, ok := answer(t, participationErrors, fmt.Errorf("%w: while admitting", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[expected.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", expected.code)
			}
		})
	}
}

// The expected values are written out, not derived: they are the contract the
// interface reads codes from. The console is admitted through participation,
// so its table answers admission's errors too (walked above).
func TestEveryQueryproxyErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		contests.ErrNotAParticipant: {status: http.StatusForbidden, code: "not_a_participant",
			message: "The caller is not taking part in this contest"},
		contests.ErrContestNotRunning: {status: http.StatusConflict, code: "contest_not_running",
			message: "The contest is not running"},
		contests.ErrContestEnded: {status: http.StatusConflict, code: "contest_ended",
			message: "The contest has ended"},
		contests.ErrParticipantFinished: {status: http.StatusConflict, code: "contest_finished",
			message: "The contest has ended for this participant"},
		contests.ErrDeadlinePassed: {status: http.StatusConflict, code: "deadline_passed",
			message: "The deadline for this contest has passed"},
		contests.ErrAddressNotAllowed: {status: http.StatusForbidden, code: "address_not_allowed",
			message: "This contest is only available from the university network"},
		queryproxy.ErrNothingLeftToAnswer: {status: http.StatusConflict, code: "nothing_left_to_answer",
			message: "no question of this contest is still answerable"},
		queryproxy.ErrNoGameYet: {status: http.StatusConflict, code: "no_game_yet",
			message: "The contest has no game database yet"},
		queryproxy.ErrNoRoomForDatabase: {status: http.StatusServiceUnavailable, code: "game_cluster_full",
			message: "The game cluster has no room for another copy of this contest", logged: true},
		queryproxy.ErrUnavailable: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		queryproxy.ErrDatabaseDeclined: {status: http.StatusBadRequest, code: "query_declined",
			message: "the database refused the query"},
		queryproxy.ErrSchemaHidden: {status: http.StatusForbidden, code: "schema_hidden",
			message: "This contest does not show the game's schema"},
		queryproxy.ErrResetReadOnly: {status: http.StatusConflict, code: "reset_read_only",
			message: "This contest is read-only, so a participant's database has nothing to reset"},
		queryproxy.ErrResetTooOften: {status: http.StatusTooManyRequests, code: "reset_too_often",
			message: "This participant has reset their database as often as allowed for now", retryAfter: "600"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	gate := []error{
		contests.ErrNotAParticipant, contests.ErrContestNotRunning, contests.ErrContestEnded,
		contests.ErrParticipantFinished, contests.ErrDeadlinePassed, contests.ErrAddressNotAllowed,
	}
	for _, err := range append(queryproxy.Errors(), gate...) {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, queryproxyErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			// Wrapped, as the service hands several over, it still finds its
			// row.
			wrapped, ok := answer(t, queryproxyErrors, fmt.Errorf("%w: while admitting", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

// A journal that could not be opened has a row too.
func TestEveryQueryRunnerOutcomeHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		queryrunner.ErrTimeout: {status: http.StatusGatewayTimeout, code: "query_timed_out",
			message: "the query took too long"},
		queryrunner.ErrCanceled: {status: http.StatusRequestTimeout, code: "query_cancelled",
			message: "The caller stopped waiting"},
		queryrunner.ErrBusy: {status: http.StatusServiceUnavailable, code: "query_busy",
			message: "the system is busy"},
		queryrunner.ErrAlreadyRunning: {status: http.StatusConflict, code: "query_already_running",
			message: "a query is already running"},
		queryrunner.ErrTooManyQueries: {status: http.StatusTooManyRequests, code: "query_too_often",
			message: "This caller is asking faster than this installation allows", retryAfter: "60"},
		queryrunner.ErrDiskFull: {status: http.StatusConflict, code: "query_disk_full",
			message: "the database is at its size limit"},
		queryrunner.ErrResultTooLarge: {status: http.StatusBadRequest, code: "query_result_too_large",
			message: "the result is too large to read"},
		queryrunner.ErrJournalUnavailable: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
	}

	for _, err := range append(queryrunner.Outcomes(), queryrunner.ErrJournalUnavailable) {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, queryrunnerErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
		})
	}
}

func TestAnErrorTheTableDoesNotKnowIsLeftToTheHandler(t *testing.T) {
	if _, ok := answer(t, queryproxyErrors, fmt.Errorf("something else entirely")); ok {
		t.Fatal("the table answered an error it has no row for")
	}
}

// A contest's staff list answers one of these differently, checked below.
func TestEveryUsersErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		users.ErrNotFound: {status: http.StatusNotFound, code: "not_found",
			message: "User not found"},
		users.ErrInvalidAccount: {status: http.StatusBadRequest, code: "invalid_request",
			message: "account details are not valid"},
		users.ErrLoginHasDot: {status: http.StatusBadRequest, code: "login_has_dot",
			message: "A new login must not contain a dot"},
		users.ErrLoginTaken: {status: http.StatusConflict, code: "login_taken",
			message: "This login is already in use"},
		users.ErrEmailTaken: {status: http.StatusConflict, code: "email_taken",
			message: "This email is already in use"},
		users.ErrWeakPassword: {status: http.StatusBadRequest, code: "weak_password",
			message: "password does not meet the policy"},
		users.ErrSamePassword: {status: http.StatusBadRequest, code: "same_password",
			message: "Choose a password different from the current one"},
		users.ErrWrongPassword: {status: http.StatusBadRequest, code: "wrong_password",
			message: "Current password is incorrect"},
		users.ErrLastAdministrator: {status: http.StatusConflict, code: "last_administrator",
			message: "this would leave the installation without an administrator"},
		users.ErrReasonRequired: {status: http.StatusBadRequest, code: "reason_required",
			message: "A reason is required"},
		users.ErrAccountDeleted: {status: http.StatusConflict, code: "account_deleted",
			message: "This account is deleted"},
		users.ErrAccountBlocked: {status: http.StatusConflict, code: "account_blocked",
			message: "This account is blocked"},
		users.ErrCannotActOnSelf: {status: http.StatusBadRequest, code: "cannot_act_on_self",
			message: "This operation cannot be performed on your own account"},
		users.ErrRosterTooLarge: {status: http.StatusBadRequest, code: "invalid_request",
			message: "too many rows in one import"},
		users.ErrTooManyAccounts: {status: http.StatusBadRequest, code: "too_many_accounts",
			message: "too many accounts in one operation"},
		users.ErrMailOff: {status: http.StatusConflict, code: "mail_off",
			message: "Email is off on this installation, so sign-in details cannot be emailed"},
		users.ErrUnknownRole: {status: http.StatusBadRequest, code: "unknown_role",
			message: "One of the roles does not exist"},
		users.ErrExternalIdentityTaken: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		users.ErrStaffNotLinkable: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		users.ErrUnverifiedNotLinkable: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		users.ErrIssuerAlreadyLinked: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		users.ErrIdentityNotFound: {status: http.StatusNotFound, code: "identity_not_found",
			message: "This sign-in service is no longer linked to the account"},
		users.ErrIdentityUnlinked: {status: http.StatusInternalServerError, code: "internal_error",
			message: "Internal server error", logged: true},
		users.ErrUnlinkedIdentityNotFound: {status: http.StatusNotFound, code: "unlinked_identity_not_found",
			message: "This sign-in service is already allowed again"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range users.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, usersErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, usersErrors, fmt.Errorf("%w: while saving", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

// A contest's staff list calls a missing account user_not_found, where the
// accounts screens call it not_found; the same sentinel, so one override.
func TestAContestAnswersAMissingAccountUnderItsOwnCode(t *testing.T) {
	got, ok := answer(t, contestUserErrors, users.ErrNotFound)
	want := answered{status: http.StatusNotFound, code: "user_not_found", message: "User not found"}
	if !ok || got != want {
		t.Errorf("answered %+v (matched %v), want %+v", got, ok, want)
	}
	// Everything else is the package's own answer.
	got, ok = answer(t, contestUserErrors, users.ErrAccountBlocked)
	if !ok || got.code != "account_blocked" {
		t.Errorf("answered %+v (matched %v), want account_blocked", got, ok)
	}
}

// The other rows still answer as before, and the base table is unchanged.
func TestAnOverrideTakesPrecedenceOverTheTableItReplacesARowOf(t *testing.T) {
	base := errorTable{
		{err: users.ErrNotFound, status: http.StatusNotFound, code: codeNotFound, message: "base"},
		{err: users.ErrLoginTaken, status: http.StatusConflict, code: codeLoginTaken, message: "taken"},
	}
	derived := base.with(errorRow{
		err: users.ErrNotFound, status: http.StatusGone, code: codeUserNotFound, message: "derived",
	})

	got, _ := answer(t, derived, users.ErrNotFound)
	if got.status != http.StatusGone || got.code != "user_not_found" || got.message != "derived" {
		t.Errorf("derived table answered %+v, want the override", got)
	}
	got, ok := answer(t, derived, users.ErrLoginTaken)
	if !ok || got.code != "login_taken" {
		t.Errorf("derived table answered %+v (matched %v), want the base row for the rest", got, ok)
	}
	got, _ = answer(t, base, users.ErrNotFound)
	if got.message != "base" {
		t.Errorf("the base table answered %+v after deriving from it, want it unchanged", got)
	}
}

// The profile answers three of these under its own codes, checked below.
func TestEveryMonitorErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		monitor.ErrParticipantNotFound: {status: http.StatusNotFound, code: "monitor_participant_not_found",
			message: "No such participant in this contest"},
		monitor.ErrRevisionNotFound: {status: http.StatusNotFound, code: "monitor_revision_not_found",
			message: "No such revision of this participant"},
		monitor.ErrInvalidCursor: {status: http.StatusBadRequest, code: "monitor_invalid_cursor",
			message: "the feed cursor is not valid"},
		monitor.ErrInvalidFeedFilter: {status: http.StatusBadRequest, code: "monitor_invalid_filter",
			message: "the feed filter is not valid"},
		monitor.ErrInvalidQueryFilter: {status: http.StatusBadRequest, code: "monitor_invalid_filter",
			message: "the query filter is not valid"},
		monitor.ErrSignalsTooOften: {status: http.StatusTooManyRequests, code: "signals_too_often",
			message:    "Too many signal batches this minute; keep them and send them later",
			retryAfter: "60"},
		monitor.ErrBatchTooLarge: {status: http.StatusBadRequest, code: "signals_batch_too_large",
			message: "a batch holds at most 50 events"},
		monitor.ErrTooManyEvents: {status: http.StatusConflict, code: "signals_too_many_stored",
			message: "a participant stores at most 20000 events"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range monitor.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, monitorErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, monitorErrors, fmt.Errorf("%w: while reading", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

func TestEveryLeaderboardErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		leaderboard.ErrNotFound: {status: http.StatusNotFound, code: "not_found",
			message: "Resource not found"},
		leaderboard.ErrNotAParticipant: {status: http.StatusForbidden, code: "not_a_participant",
			message: "The caller is not taking part in this contest"},
		leaderboard.ErrNotRevealable: {status: http.StatusConflict, code: "leaderboard_not_revealable",
			message: "the leaderboard cannot be revealed"},
		leaderboard.ErrInvalidReport: {status: http.StatusBadRequest, code: "invalid_request",
			message: "the report request is not acceptable"},
		leaderboard.ErrUnknownRegistration: {status: http.StatusUnprocessableEntity, code: "results_unknown_registration",
			message: "A registration in the list is not on this contest's table"},
		leaderboard.ErrEmailForbidden: {status: http.StatusForbidden, code: "results_email_forbidden",
			message: "Email addresses are exported only by an account holding users.manage"},
		leaderboard.ErrTooManyRows: {status: http.StatusConflict, code: "results_too_many_rows",
			message: "the contest has more registrations than one report carries"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range leaderboard.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, leaderboardErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, leaderboardErrors, fmt.Errorf("%w: while reading", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

// A registration the monitoring reads do not recognise is the profile's answer
// for a contest that is not the caller's finished one; the queries tab's cursor
// and filter use profile_ codes.
func TestTheProfileAnswersTheMonitorsErrorsUnderItsOwnCodes(t *testing.T) {
	want := map[error]answered{
		monitor.ErrParticipantNotFound: {status: http.StatusNotFound, code: "profile_contest_not_found",
			message: "No finished contest of yours with that identifier"},
		monitor.ErrInvalidCursor: {status: http.StatusBadRequest, code: "profile_invalid_cursor",
			message: "the feed cursor is not valid"},
		monitor.ErrInvalidQueryFilter: {status: http.StatusBadRequest, code: "profile_invalid_filter",
			message: "the query filter is not valid"},
	}
	for err, expected := range want {
		got, ok := answer(t, profileMonitorErrors, err)
		if !ok || got != expected {
			t.Errorf("%v: answered %+v (matched %v), want %+v", err, got, ok, expected)
		}
	}
}

// A refusal of the request's own shape is invalid_request with the error's
// text; the rest have a code each.
func TestEveryContestsErrorHasItsAnswer(t *testing.T) {
	const invalid = "invalid_request"
	want := map[error]answered{
		contests.ErrNotFound: {status: http.StatusNotFound, code: "not_found",
			message: "Contest not found"},
		contests.ErrQuestionNotFound: {status: http.StatusNotFound, code: "question_not_found",
			message: "No such question in this contest"},
		contests.ErrStoryNotFound: {status: http.StatusNotFound, code: "story_not_found",
			message: "This contest has no story yet"},
		contests.ErrParticipantNotFound: {status: http.StatusNotFound, code: "participant_not_found",
			message: "Participant not found"},
		contests.ErrManagerNotFound: {status: http.StatusNotFound, code: "manager_not_found",
			message: "This user does not staff the contest"},
		contests.ErrPackageTooLarge: {status: http.StatusUnprocessableEntity, code: "package_too_large",
			message: "contest carries more questions than one package holds"},
		contests.ErrNotPublishable: {status: http.StatusUnprocessableEntity, code: "not_publishable",
			message: "The contest is not ready to publish"},
		contests.ErrInvalidTransition: {status: http.StatusConflict, code: "invalid_transition",
			message: "contest cannot move to that status"},
		contests.ErrStatusChanged: {status: http.StatusConflict, code: "status_changed",
			message: "contest status changed while the request was being decided"},
		contests.ErrContestChanged: {status: http.StatusConflict, code: "contest_changed",
			message: "contest changed while the request was being decided"},
		contests.ErrNotEditable: {status: http.StatusConflict, code: "not_editable",
			message: "contest can no longer be edited"},
		contests.ErrFreezeAlreadyReached: {status: http.StatusConflict, code: "freeze_already_reached",
			message: "the leaderboard has already frozen, so the end date can only move later"},
		contests.ErrICPCStartLocked: {status: http.StatusConflict, code: "icpc_start_locked",
			message: "the start date cannot change while ICPC scoring is running"},
		contests.ErrBonusNeedsPoints: {status: http.StatusConflict, code: "bonus_needs_points",
			message: "a bonus question needs points scoring"},
		contests.ErrVisibilityNeedsInviteOnly: {status: http.StatusConflict, code: "visibility_needs_invite_only",
			message: "a contest with self-registration is always open"},
		contests.ErrOwnerImmutable: {status: http.StatusConflict, code: "owner_immutable",
			message: "the contest owner cannot be changed here"},
		contests.ErrAlreadyEnrolled: {status: http.StatusConflict, code: "already_enrolled",
			message: "already taking part in this contest"},
		contests.ErrEnrollmentClosed: {status: http.StatusConflict, code: "enrollment_closed",
			message: "this contest is not accepting signups"},
		contests.ErrParticipantStarted: {status: http.StatusConflict, code: "participant_started",
			message: "this participant has a record in this contest; disqualify instead of removing"},
		contests.ErrStaffCannotParticipate: {status: http.StatusConflict, code: "staff_cannot_participate",
			message: "contest staff cannot also register as a participant"},
		contests.ErrParticipantCannotBeStaff: {status: http.StatusConflict, code: "participant_cannot_be_staff",
			message: "a participant cannot be appointed to the contest staff"},
		contests.ErrAddressNotAllowed: {status: http.StatusForbidden, code: "address_not_allowed",
			message: "This contest is only available from the university network"},
		contests.ErrTrustedEmailRequired: {status: http.StatusForbidden, code: "contest_trusted_email_required",
			message: "This contest is open only to people with a verified address in the installation's email domain"},
		contests.ErrTrustedDomainUnset: {status: http.StatusBadRequest, code: "contest_trusted_domain_unset",
			message: "This installation has no trusted email domain, so a contest cannot be limited to it"},
		contests.ErrNotAParticipant: {status: http.StatusForbidden, code: "not_a_participant",
			message: "The caller is not taking part in this contest"},
		contests.ErrContestNotRunning: {status: http.StatusConflict, code: "contest_not_running",
			message: "The contest is not running"},
		contests.ErrContestEnded: {status: http.StatusConflict, code: "contest_ended",
			message: "The contest has ended"},
		contests.ErrParticipantFinished: {status: http.StatusConflict, code: "contest_finished",
			message: "The contest has ended for this participant"},
		contests.ErrGraceNotLonger: {status: http.StatusBadRequest, code: "grace_not_longer",
			message: "the new grace period does not extend the one in force"},
		contests.ErrInvalidContest: {status: http.StatusBadRequest, code: invalid,
			message: "contest is not valid"},
		contests.ErrInvalidQuestion: {status: http.StatusBadRequest, code: invalid,
			message: "question is not valid"},
		contests.ErrInvalidAnswer: {status: http.StatusBadRequest, code: invalid,
			message: "reference answer is not valid"},
		contests.ErrNoReferenceAnswer: {status: http.StatusUnprocessableEntity, code: "no_reference_answer",
			message: "Once the contest has started, a question keeps at least one accepted answer"},
		contests.ErrAnswerPatternTooComplex: {status: http.StatusUnprocessableEntity, code: "answer_pattern_too_complex",
			message: "This pattern is too complex to check answers against quickly; simplify it or split it into several answers"},
		contests.ErrInvalidPolicy: {status: http.StatusBadRequest, code: invalid,
			message: "sql policy is not valid"},
		contests.ErrInvalidRole: {status: http.StatusBadRequest, code: invalid,
			message: "unknown contest role"},
		contests.ErrUnknownLanguage: {status: http.StatusBadRequest, code: invalid,
			message: "language is not available"},
		contests.ErrRosterTooLarge: {status: http.StatusBadRequest, code: invalid,
			message: "too many entries in one roster"},
		contests.ErrQueryTooLong: {status: http.StatusBadRequest, code: invalid,
			message: "search text is too long"},
		contests.ErrAnswerTooLong: {status: http.StatusBadRequest, code: "answer_too_long",
			message: "the answer is too long"},
		contests.ErrNotAChoice: {status: http.StatusBadRequest, code: "answer_not_a_choice",
			message: "A choice question takes one of its own option identifiers"},
		contests.ErrQuestionClosed: {status: http.StatusConflict, code: "question_closed",
			message: "This question is already answered correctly, or every attempt has been used"},
		contests.ErrQuestionNotOpen: {status: http.StatusConflict, code: "question_not_open",
			message: "A question ordered before this one is not closed yet"},
		contests.ErrDeadlinePassed: {status: http.StatusConflict, code: "deadline_passed",
			message: "The deadline for this contest has passed"},
		contests.ErrRegistrationBusy: {status: http.StatusServiceUnavailable, code: "registration_busy",
			message: "The answer could not be recorded just now; try again in a moment", retryAfter: "1"},
		contests.ErrRejudgeBusy: {status: http.StatusServiceUnavailable, code: "rejudge_busy",
			message: "The rejudge could not be carried out just now; try it again in a moment", retryAfter: "1"},
		contests.ErrRejudgeScopeTooLarge: {status: http.StatusUnprocessableEntity, code: "rejudge_scope_too_large",
			message: "The rejudge covers too much at once; rejudge fewer questions or participants at a time"},
		contests.ErrRejudgeLossesUnconfirmed: {status: http.StatusConflict, code: "rejudge_losses_unconfirmed",
			message: "The rejudge takes points away from participants; confirm that to apply it"},
		contests.ErrRejudgeNotAvailable: {status: http.StatusConflict, code: "rejudge_not_available",
			message: "A contest is rejudged only while it runs or once it has finished"},
		contests.ErrRejudgePlanChanged: {status: http.StatusConflict, code: "rejudge_plan_changed",
			message: "The rejudge would no longer do what its preview showed; look at the preview again"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range contests.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, contestsErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, contestsErrors, fmt.Errorf("%w: while deciding", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

func TestEveryClarificationsErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		clarifications.ErrQuestionTooLong: {status: http.StatusBadRequest, code: "clarification_too_long",
			message: "a question is at most 2000 characters"},
		clarifications.ErrAnswerTooLong: {status: http.StatusBadRequest, code: "clarification_answer_too_long",
			message: "an answer is at most 4000 characters"},
		clarifications.ErrAnnouncementTooLong: {status: http.StatusBadRequest, code: "announcement_too_long",
			message: "an announcement is at most 4000 characters"},
		clarifications.ErrEmpty: {status: http.StatusBadRequest, code: "clarification_empty",
			message: "the text is empty"},
		clarifications.ErrTextInvalid: {status: http.StatusBadRequest, code: "clarification_text_invalid",
			message: "the text contains a NUL character or is not valid UTF-8"},
		clarifications.ErrTooManyOpen: {status: http.StatusConflict, code: "clarification_too_many_open",
			message: "a participant may have at most 20 questions waiting for an answer"},
		clarifications.ErrTooOften: {status: http.StatusTooManyRequests, code: "clarification_too_often",
			message: "too many questions asked this minute", retryAfter: "60"},
		clarifications.ErrNotFound: {status: http.StatusNotFound, code: "clarification_not_found",
			message: "no such clarification in this contest"},
		clarifications.ErrQuestionNotFound: {status: http.StatusNotFound, code: "question_not_found",
			message: "No such question in this contest"},
		clarifications.ErrAlreadyAnswered: {status: http.StatusConflict, code: "clarification_already_answered",
			message: "the question is already answered; edit the answer instead"},
		clarifications.ErrNotAnswered: {status: http.StatusConflict, code: "clarification_not_answered",
			message: "the question has no answer to edit yet"},
		clarifications.ErrInvalidVisibility: {status: http.StatusBadRequest, code: "invalid_request",
			message: "an answer's visibility is private or public"},
		clarifications.ErrClosed: {status: http.StatusConflict, code: "clarifications_closed",
			message: "the contest is not running, so nothing can be answered or announced"},
		clarifications.ErrContestNotFound: {status: http.StatusNotFound, code: "not_found",
			message: "Contest not found"},
		clarifications.ErrInvalidCursor: {status: http.StatusBadRequest, code: "clarification_invalid_cursor",
			message: "the cursor is not valid"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range clarifications.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, clarificationsErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, clarificationsErrors, fmt.Errorf("%w: while answering", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

func TestEveryRegistrationsErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		registrations.ErrInvalidName: {status: http.StatusBadRequest, code: "registration_invalid_name",
			message: "a name must be 1 to 100 letters, spaces, hyphens, apostrophes or periods, and the two at most 200 bytes together"},
		registrations.ErrInvalidEmail: {status: http.StatusBadRequest, code: "registration_invalid_email",
			message: "the email must be one address of at most 100 characters, without a name"},
		registrations.ErrFull: {status: http.StatusConflict, code: "registration_full",
			message: "the event has reached its 5000 registrations"},
		registrations.ErrNotFound: {status: http.StatusNotFound, code: "registration_not_found",
			message: "no such registration"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range registrations.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, registrationsErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, registrationsErrors, fmt.Errorf("%w: while registering", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

// Parse is meant to refuse whatever the account would, but a rule added to
// users alone must still reach the person as their own mistake, not a 500.
func TestARegistrationAnswersAnAccountRefusalAsABadRequest(t *testing.T) {
	got, ok := answer(t, registrationsErrors, fmt.Errorf("create the account: %w", users.ErrInvalidAccount))
	if !ok || got.status != http.StatusBadRequest || got.code != "invalid_request" ||
		got.message != "the registration details are not valid" {
		t.Errorf("answered %+v (matched %v), want 400 invalid_request with a fixed message", got, ok)
	}
}

func TestEverySignupErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		signup.ErrNotAvailable: {status: http.StatusNotFound, code: "signup_not_available",
			message: "self-service sign-up is not available"},
		signup.ErrWrongCode: {status: http.StatusBadRequest, code: "signup_wrong_code",
			message: "the code is not the one that was sent"},
		signup.ErrCodeExpired: {status: http.StatusGone, code: "signup_code_expired",
			message: "The code has expired or was tried too often; sign up again"},
		signup.ErrTooSoon: {status: http.StatusTooManyRequests, code: "signup_too_soon",
			message: "a code was sent less than a minute ago", retryAfter: "60"},
		signup.ErrFull: {status: http.StatusServiceUnavailable, code: "signup_full",
			message: "too many sign-ups are waiting for their code; try later"},
		signup.ErrMailBudget: {status: http.StatusTooManyRequests, code: "too_many_attempts",
			message: "this site is sending too many messages just now; wait a few minutes before trying again", retryAfter: "86400"},
		signup.ErrTooManyCodes: {status: http.StatusTooManyRequests, code: "too_many_attempts",
			message: "too many codes were asked for from this address or for this email; wait before trying again", retryAfter: "86400"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range signup.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, signupErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, signupErrors, fmt.Errorf("%w: while signing up", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

func TestEveryRecoveryErrorHasItsAnswer(t *testing.T) {
	want := map[error]answered{
		recovery.ErrInvalidLink: {status: http.StatusGone, code: "reset_link_invalid",
			message: "the reset link is unknown, used or expired"},
		recovery.ErrTooManyLinks: {status: http.StatusTooManyRequests, code: "too_many_attempts",
			message: "too many password reset links were asked for from this address; wait before trying again", retryAfter: "86400"},
		recovery.ErrMailBudget: {status: http.StatusTooManyRequests, code: "too_many_attempts",
			message: "this site is sending too many messages just now; wait a few minutes before trying again", retryAfter: "86400"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	for _, err := range recovery.Errors() {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected answer written for %q: add one beside its row", err)
			}
			got, ok := answer(t, recoveryErrors, err)
			if !ok {
				t.Fatal("the table has no row for it, so it would reach the client as internal_error")
			}
			if got != expected {
				t.Errorf("answered %+v, want %+v", got, expected)
			}
			wrapped, ok := answer(t, recoveryErrors, fmt.Errorf("%w: while resetting", err))
			if !ok || wrapped.status != expected.status || wrapped.code != expected.code {
				t.Errorf("wrapped, answered %+v (matched %v), want status %d and code %q",
					wrapped, ok, expected.status, expected.code)
			}
			if !declared[got.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", got.code)
			}
		})
	}
}

// A spent budget answers under the code and text it was declared with, after
// its window, so no route can leave Retry-After out; a counter that cannot be
// kept is ours.
func TestEveryBudgetErrorHasItsAnswer(t *testing.T) {
	budgets := httpx.NewBudgets(auth.NewLimiter(cache.NewMemory(10)))
	reads := httpx.PerKey("test:user", 1, 10*time.Minute, codeArchiveTooOften, "Asked for too often")
	if err := budgets.Charge(t.Context(), reads.Of("ana")); err != nil {
		t.Fatal(err)
	}
	spent := budgets.Charge(t.Context(), reads.Of("ana"))

	for name, tc := range map[string]struct {
		err  error
		want answered
	}{
		"spent": {err: spent, want: answered{status: http.StatusTooManyRequests, code: "archive_too_often",
			message: "Asked for too often", retryAfter: "600"}},
		"unavailable": {err: fmt.Errorf("%w: cache down", httpx.ErrBudgetUnavailable),
			want: answered{status: http.StatusInternalServerError, code: "internal_error",
				message: "Internal server error", logged: true}},
		"empty typed key": {err: fmt.Errorf("%w: budget forgot:login", httpx.ErrTypedKeyEmpty),
			want: answered{status: http.StatusBadRequest, code: "invalid_request",
				message: "A required field is empty"}},
		// Logged at Warn, not Error (TestAnUnreadableAddressIsLoggedWithItsRoute).
		"unreadable address": {err: fmt.Errorf("%w: budget form:ip", httpx.ErrAddressUnreadable),
			want: answered{status: http.StatusInternalServerError, code: "internal_error",
				message: "Internal server error"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := answerBy(t, answerBudgetError, tc.err)
			if !ok {
				t.Fatal("no answer, so it would reach the client as an empty response")
			}
			if got != tc.want {
				t.Errorf("answered %+v, want %+v", got, tc.want)
			}
		})
	}
	if _, ok := answerBy(t, answerBudgetError, errors.New("something else")); ok {
		t.Error("an error that is not a budget's was answered as one")
	}
}

// A domain refusal that knows when its window ends says so, rounded up, even
// where its row has no wait of its own.
func TestARefusalThatCarriesItsWaitSaysIt(t *testing.T) {
	got, ok := answer(t, signupErrors, retry.After(signup.ErrTooManyCodes, 90*time.Second+time.Millisecond))
	want := answered{status: http.StatusTooManyRequests, code: "too_many_attempts",
		message: signup.ErrTooManyCodes.Error(), retryAfter: "91"}
	if !ok || got != want {
		t.Errorf("answered %+v (matched %v), want %+v", got, ok, want)
	}
}

// The one way to meet it is a listener or proxy handing over a peer address
// that does not parse, so an operator must be able to tell which route.
func TestAnUnreadableAddressIsLoggedWithItsRoute(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	router := chi.NewRouter()
	router.Get("/contests/{contestID}/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		answerBudgetError(w, r, log, fmt.Errorf("%w: budget leaderboard:ip", httpx.ErrAddressUnreadable))
	})

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/contests/c/leaderboard", nil))

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "level=WARN") ||
		!strings.Contains(lines[0], `route="GET /contests/{contestID}/leaderboard"`) {
		t.Errorf("logged %q, want one Warn line naming the route", logs.String())
	}
}

// A path is whatever the client typed; outside a matched route the log says
// so rather than repeat it.
func TestAnUnreadableAddressOutsideARouteLogsNoRawPath(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	req := httptest.NewRequest(http.MethodGet, "/typed/by-the-client", nil)

	answerBudgetError(httptest.NewRecorder(), req, log, fmt.Errorf("%w: budget x", httpx.ErrAddressUnreadable))

	if strings.Contains(logs.String(), "typed/by-the-client") || !strings.Contains(logs.String(), `route="GET an unmatched route"`) {
		t.Errorf("logged %q, want the method and no raw path", logs.String())
	}
}

// A sign-in through a provider is a browser navigation, so each refusal is a
// code on the sign-in page's address rather than a JSON answer.
func TestEveryExternalSignInErrorHasItsRedirect(t *testing.T) {
	type redirect struct {
		code string
		// outage is logged as an error: the installation's problem, not the
		// caller's.
		outage bool
	}
	failed := redirect{code: "external_signin_failed"}
	conflict := redirect{code: "external_signin_conflict"}
	want := map[error]redirect{
		federation.ErrStaffAccount:      {code: "external_signin_staff_account"},
		federation.ErrSignupClosed:      {code: "external_signin_closed"},
		federation.ErrInvalidClaims:     failed,
		federation.ErrIdentityConflict:  conflict,
		federation.ErrUnverifiedAccount: {code: "external_signin_unverified"},
		connector.ErrSignInRefused:      failed,
		connector.ErrExchangeFailed:     failed,
		connector.ErrKeysUnavailable:    {code: "external_signin_failed", outage: true},
		connector.ErrInvalidToken:       failed,
		microsoft.ErrTenantNotAllowed:   conflict,
		connector.ErrStateInvalid:       failed,
		connector.ErrStateExpired:       failed,
		users.ErrAccountBlocked:         {code: "account_blocked"},
		users.ErrAccountDeleted:         {code: "account_blocked"},
		users.ErrNotFound:               failed,
		users.ErrEmailTaken:             failed,
		users.ErrLoginTaken:             failed,
		users.ErrInvalidAccount:         failed,
		users.ErrIdentityUnlinked:       {code: "external_signin_unlinked"},
		auth.ErrAccountBlocked:          {code: "account_blocked"},
		errSignInSwitchedOff:            {code: "external_signin_unavailable"},
	}

	declared := map[string]bool{}
	for _, info := range httpx.Catalog() {
		declared[info.Code] = true
	}

	reached := append(append(append(append(federation.Errors(), federation.PassedThrough()...), connector.Errors()...), microsoft.Errors()...),
		auth.ErrAccountBlocked, errSignInSwitchedOff)
	for _, err := range reached {
		t.Run(err.Error(), func(t *testing.T) {
			expected, known := want[err]
			if !known {
				t.Fatalf("no expected redirect written for %q: add one beside its row", err)
			}
			code, outage, listed := externalSignInCode(err)
			if !listed {
				t.Error("the table has no row for it, so it would be logged as an unexpected failure")
			}
			if got := (redirect{code: code.String(), outage: outage}); got != expected {
				t.Errorf("redirected with %+v, want %+v", got, expected)
			}
			if wrapped, _, _ := externalSignInCode(fmt.Errorf("%w: while signing in", err)); wrapped.String() != expected.code {
				t.Errorf("wrapped, redirected with %q, want %q", wrapped, expected.code)
			}
			if !declared[expected.code] {
				t.Errorf("code %q is not in the catalog, so it is not in error-codes.json", expected.code)
			}
		})
	}

	// Anything else is a failed sign-in an operator hears about, never a raw
	// error.
	if code, outage, listed := externalSignInCode(errors.New("the database is down")); code.String() != "external_signin_failed" || !outage || listed {
		t.Errorf("an unlisted error: redirected with %q (outage %v, listed %v), want external_signin_failed, an outage, unlisted", code, outage, listed)
	}
}
