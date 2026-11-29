package contests

// Errors is every error this package hands to the HTTP layer (CLAUDE.md
// rule 1). internal/api answers each from its error table; tests keep the
// source, this list and the table in step.
//
// ErrNotPublishable arrives wrapped in *NotPublishableError and
// ErrRejudgePlanChanged in *RejudgePlanChangedError; the table answers the
// sentinels. ErrAttemptConflict is an invariant broken and left off, as
// TestEveryExportedErrorIsListed records.
func Errors() []error {
	return []error{
		ErrNotFound, ErrQuestionNotFound, ErrStoryNotFound,
		ErrParticipantNotFound, ErrManagerNotFound,
		ErrPackageTooLarge, ErrNotPublishable,
		ErrInvalidTransition, ErrStatusChanged, ErrContestChanged, ErrNotEditable,
		ErrFreezeAlreadyReached, ErrICPCStartLocked, ErrOwnerImmutable,
		ErrAlreadyEnrolled, ErrEnrollmentClosed, ErrParticipantStarted,
		ErrStaffCannotParticipate, ErrParticipantCannotBeStaff,
		ErrAddressNotAllowed, ErrTrustedEmailRequired, ErrTrustedDomainUnset,
		ErrNotAParticipant, ErrContestNotRunning, ErrContestEnded, ErrParticipantFinished, ErrDeadlinePassed,
		ErrInvalidContest, ErrGraceNotLonger, ErrInvalidQuestion, ErrInvalidAnswer, ErrNoReferenceAnswer, ErrAnswerPatternTooComplex,
		ErrInvalidPolicy, ErrInvalidRole, ErrUnknownLanguage,
		ErrRosterTooLarge, ErrQueryTooLong,
		ErrAnswerTooLong, ErrNotAChoice, ErrQuestionClosed,
		ErrQuestionNotOpen, ErrRegistrationBusy, ErrRejudgeBusy,
		ErrRejudgeScopeTooLarge, ErrRejudgeLossesUnconfirmed, ErrRejudgeNotAvailable, ErrRejudgePlanChanged,
		ErrBonusNeedsPoints, ErrVisibilityNeedsInviteOnly,
	}
}
