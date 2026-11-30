/** The vocabulary of a contest's settings, apart from the wire schemas (see content-terms.ts for why). */

import type { Contest, ContestStatus, Scoring } from "./contests";

export const ENROLLMENTS = ["open", "invite_only"] as const;

/** What a finished contest is to everyone but its staff and participants. */
export const VISIBILITIES = ["open", "closed"] as const;

export const QUESTION_MODES = ["multi", "single"] as const;

export const TIMINGS = ["fixed", "individual"] as const;

/**
 * The order questions may be answered in (docs/ARCHITECTURE.md §6.1.1);
 * meaningful only under `question_mode = multi`.
 */
export const PROGRESSIONS = ["free", "sequential"] as const;

/**
 * How a result is derived (docs/ARCHITECTURE.md §6.1.1). Under ICPC, place
 * is solved count then penalty time; question points and percentage
 * penalties stay in the data but are disabled in the editor and never shown
 * to participants.
 */
export const SCORINGS = ["points", "winner", "icpc"] as const;

/**
 * Whether the contest keeps points to show: every mode but ICPC, which ranks
 * by solves and penalty time. Wider than Go's `Contest.ScoresPoints`, which
 * also leaves out winner mode because only points scoring has bonus
 * questions; winner mode still awards a question's points.
 */
export function showsPoints(scoring: Scoring): boolean {
  return scoring !== "icpc";
}

/**
 * The ActionForm props of a form that saves the contest or its content: the
 * contest and the form's other hidden `fields`, the version of the page's one
 * contest, which ActionForm sends as `expectedVersion` for the action to read
 * back with `versionFromForm`, and the `revision` naming the server copy the
 * form shows. The copy is required: an untouched form takes each re-read's
 * version, and must take the copy with it, or it would send an old copy at a
 * fresh version. ActionForm keeps both for an edited draft.
 */
export function atVersion<F extends Record<string, string | number | readonly string[]>>(
  contest: Pick<Contest, "id" | "version">,
  revision: string | number,
  fields?: F,
): { fields: { contestId: string } & F; version: number; revision: string | number } {
  return { fields: { contestId: contest.id, ...(fields as F) }, version: contest.version, revision };
}

/**
 * The revision of a guarded form that holds no draft, only a button and
 * hidden fields that follow every render: nothing it shows can be stale, and
 * a revision that moved would remount it and take the keyboard's focus away.
 */
export const NO_DRAFT = "";

/** The tag tone of each status; the accent is spent only on what is happening now. */
export const CONTEST_STATUS_TONE: Record<ContestStatus, "live" | "good" | "mute"> = {
  draft: "mute",
  published: "good",
  running: "live",
  finished: "mute",
  archived: "mute",
};

/** Whether the contest is over: finished, or archived since. */
export function hasEnded(status: ContestStatus): boolean {
  return status === "finished" || status === "archived";
}

/**
 * Whether the story and the questions may still change; a question's
 * reference answers stay open longer (`answersEditable`). The line is the
 * start, not publication: once running, a change would alter the task
 * under people answering it. The question mode, timing model and session
 * length freeze with it. Mirrored from Go so controls can be disabled up
 * front; the API refuses regardless.
 */
export function contentEditable(status: ContestStatus): boolean {
  return status === "draft" || status === "published";
}

/**
 * Whether the stored answers may be graded again by the reference answers as
 * they are now: once the contest has started, and until it is archived
 * (`Contest.Rejudgeable`).
 */
export function rejudgeable(status: ContestStatus): boolean {
  return status === "running" || status === "finished";
}

/** The rejudge screen, with `questionId` preselected when it is given. */
export function rejudgeHref(contestId: string, questionId?: string): string {
  const screen = `/contests/${contestId}/rejudge`;
  return questionId === undefined ? screen : `${screen}?question=${questionId}`;
}

/**
 * Whether a question's reference answers may still change: wider than the
 * content line, so a missing spelling found during or after the contest can be
 * corrected for a rejudge to apply (`Contest.AnswersEditable`).
 */
export function answersEditable(status: ContestStatus): boolean {
  return contentEditable(status) || rejudgeable(status);
}

/**
 * Whether the contest's own fields may still change. Wider than the content
 * line: a running contest may need its window extended or a network range fixed.
 */
export function settingsEditable(status: ContestStatus): boolean {
  return !hasEnded(status);
}

/**
 * Whether the prize counts may change. They alter only what the standings
 * display, so they stay open after the finish and close with the archive.
 */
export function prizePlacesEditable(status: ContestStatus): boolean {
  return status !== "archived";
}

/** Whether the roster and the activity feed may still move: published, and until the contest ends. */
export function isLiveActivity(status: ContestStatus): boolean {
  return status === "published" || status === "running";
}

/**
 * `covers.MaxAttributionLen`, so the field stops at the limit instead
 * of being refused after the fact.
 */
export const MAX_COVER_ATTRIBUTION = 200;

/**
 * The public address of a cover rendition. The path names the contest, not
 * the file, so the hash in `v` is what busts the cache when the cover is
 * replaced (the API caches a hashed address for a year, a plain one for a
 * minute). 800 is the card; 1600 is the picture above a story.
 */
export function coverHref(contestId: string, hash: string, size: 800 | 1600 = 800): string {
  return `/api/v1/public/contests/${contestId}/cover?size=${size}&v=${hash}`;
}

/**
 * The same rendition read as staff. The public address refuses a draft, which
 * is when a cover is chosen; this one sits behind the session and is answered
 * `private`. The hash still busts its half-minute cache after a replacement.
 */
export function coverStaffHref(contestId: string, hash: string, size: 800 | 1600 = 800): string {
  return `/api/v1/contests/${contestId}/cover/file?size=${size}&v=${hash}`;
}

/** `contests.MaxGracePeriodMin`: 90 days. */
export const MAX_GRACE_PERIOD_MIN = 129_600;

/** `contests.MaxPrizePlaces`: the most places one prize may cover. */
export const MAX_PRIZE_PLACES = 1000;

/** `contests.MaxICPCPenaltyMin`: the most minutes one wrong attempt may cost. */
export const MAX_ICPC_PENALTY_MIN = 240;

/** `contests.MaxQuestionTitleRunes`, in characters. */
export const MAX_QUESTION_TITLE_CHARS = 200;

/** `contests.MaxPenaltyPct`: a question's penalty is a percentage. */
export const MAX_PENALTY_PCT = 100;

/** `contests.MaxRejudgeRegistrations`: the most participants one rejudge names; all of them is asked for as such. */
export const REJUDGE_MAX_REGISTRATIONS = 1000;

/** `contests.MaxRejudgeQuestions`: the most questions one rejudge names. */
export const REJUDGE_MAX_QUESTIONS = 500;

/** `contests.MaxRejudgeSubmissions`: the most stored answers one rejudge reads. */
export const REJUDGE_MAX_SUBMISSIONS = 100_000;

/** `contests.MaxRejudgeChanges`: the most stored answers one rejudge rewrites. */
export const REJUDGE_MAX_CHANGES = 20_000;

/** `covers.MaxUploadBytes`: the largest cover file taken. */
export const COVER_MAX_BYTES = 8 * 1024 * 1024;

/** `covers.MaxSourcePixels`: the most pixels on each side of a cover. */
export const COVER_MAX_PIXELS = 8000;
