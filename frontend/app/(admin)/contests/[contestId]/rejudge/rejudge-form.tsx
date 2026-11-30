"use client";

import { type ReactNode, useId, useMemo, useState } from "react";

import { ActionButton, ActionForm, ActionOutcome, FailureAlert } from "@/components/product/action-form";
import { Checkbox } from "@/components/ui/checkbox";
import { Choices } from "@/components/ui/choices";
import { InlineLink } from "@/components/ui/inline-link";
import { ScrollBox } from "@/components/ui/scroll-box";
import { TABLE_HEAD, tableCell } from "@/components/ui/table";
import { ToggleChip } from "@/components/ui/toggle-chip";
import { REJUDGE_MAX_REGISTRATIONS } from "@/lib/api/contests-terms";
import type { RejudgeChange, RejudgePlan } from "@/lib/api/rejudge";
import type { Locale } from "@/lib/i18n/config";
import type { Dictionary } from "@/lib/i18n/dictionary";
import type { ErrorSentences } from "@/lib/i18n/errors";
import { fill } from "@/lib/i18n/fill";
import { plural } from "@/lib/i18n/plural";
import { cn } from "@/lib/utils";

import { ReloadWhenChanged } from "../reload-when-changed";
import type { ResultsPreviewResult } from "../results";
import { everyoneKeptOnRefresh, everyoneSelection } from "../results-selection";
import { rejudgeAction, type RejudgeState } from "./actions";
import { rowOutcomes, type RowOutcome } from "./outcomes";
import { RejudgeTable, type RejudgeTableDict } from "./rejudge-table";
import { registrationsAxis, sameScope, scopeFields, type RejudgeAxis, type RejudgeScope } from "./scope";

export type RejudgeDict = RejudgeTableDict & {
  workspace: Pick<Dictionary["workspace"], "rejudge" | "reload">;
  errors: ErrorSentences;
};

/** A question as the screen names it: by its number in the contest. */
export type RejudgeQuestion = { id: string; ord: number };

type Labels = Dictionary["workspace"]["rejudge"];

const AXES = ["all", "chosen"] as const;

const CELL = tableCell();

/**
 * Sends the form without the state on screen: React hands a server action
 * the previous state with every call, and a plan lists up to a thousand
 * changes the action never reads.
 */
function send(_previous: RejudgeState, form: FormData): Promise<RejudgeState> {
  return rejudgeAction({}, form);
}

/**
 * Whose answers to which questions a rejudge grades again, its preview and its
 * apply. The participants are ticked in a table of their scores inside the
 * form, which shows a preview's effect on each row; the ticks and the
 * questions are held here, outside the form's state, so a preview that worked
 * does not reset them, and the form's hidden fields carry the scope. A table
 * the API refused leaves a rejudge of everyone.
 */
export function RejudgeForm({
  contestId,
  running,
  questions,
  showPoints,
  initialQuestion,
  results,
  locale,
  dict,
}: {
  contestId: string;
  /** The contest still runs, so a pair that loses its solve can be answered again. */
  running: boolean;
  questions: RejudgeQuestion[];
  /** False under ICPC, which keeps no points: the screen speaks of solves alone. */
  showPoints: boolean;
  /** Preselected, from the question editor's link. */
  initialQuestion?: string;
  /** Every registration with its standing, the rows to tick. */
  results: ResultsPreviewResult;
  locale: Locale;
  dict: RejudgeDict;
}) {
  const t = dict.workspace.rejudge;
  const ids = useId();
  const rows = results.kind === "ok" ? results.report.rows : undefined;
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => everyoneSelection(rows ?? []));
  // The page reloads the rows after every apply and on a reload of a changed
  // contest; the ticks follow them in the same render.
  const [ticksOf, setTicksOf] = useState(rows);
  if (rows !== ticksOf) {
    setTicksOf(rows);
    setSelected(everyoneKeptOnRefresh(selected, ticksOf ?? [], rows ?? []));
  }
  const [everyQuestion, setEveryQuestion] = useState(initialQuestion === undefined);
  const [chosenQuestions, setChosenQuestions] = useState<string[]>(initialQuestion ? [initialQuestion] : []);

  const scope: RejudgeScope = {
    registrations: rows ? registrationsAxis(selected, rows) : "all",
    questions: everyQuestion ? "all" : chosenQuestions,
  };
  const ready = namedIssue(scope.registrations) === undefined && (everyQuestion || chosenQuestions.length > 0);

  return (
    <div className="flex flex-col gap-8">
      <fieldset className="flex flex-col gap-3">
        <legend className="pb-2 font-mono text-label text-ink-3 uppercase">{t.questions.legend}</legend>
        <Choices
          name={`${ids}-questions`}
          values={AXES}
          labels={t.questions.axis}
          initial={everyQuestion ? "all" : "chosen"}
          onPick={(axis) => setEveryQuestion(axis === "all")}
        />
        {everyQuestion ? null : (
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap gap-1.5">
              {questions.map((question) => {
                const pressed = chosenQuestions.includes(question.id);
                return (
                  <ToggleChip
                    key={question.id}
                    pressed={pressed}
                    onClick={() =>
                      setChosenQuestions((chosen) =>
                        pressed ? chosen.filter((id) => id !== question.id) : [...chosen, question.id],
                      )
                    }
                  >
                    {fill(t.questions.chip, { n: question.ord })}
                  </ToggleChip>
                );
              })}
            </div>
            {chosenQuestions.length === 0 ? <p className="text-small text-ink-3">{t.questions.none}</p> : null}
          </div>
        )}
      </fieldset>

      <ActionForm
        action={send}
        fields={{ contestId, ...scopeFields(scope) }}
        errors={dict.errors}
        className="flex flex-col gap-6 border-t border-line pt-6"
      >
        {(state) => (
          <PlanPanel
            state={state}
            scope={scope}
            ready={ready}
            contestId={contestId}
            running={running}
            questions={questions}
            showPoints={showPoints}
            locale={locale}
            dict={dict}
          >
            {(outcomes) => (
              <fieldset className="flex flex-col gap-3">
                <legend className="pb-2 font-mono text-label text-ink-3 uppercase">{t.participants.legend}</legend>
                {results.kind === "refused" ? (
                  <FailureAlert code={results.code} errors={dict.errors}>
                    <p className="text-ink-2">{t.participants.allOnly}</p>
                  </FailureAlert>
                ) : (
                  <>
                    <RejudgeTable
                      rows={results.report.rows}
                      scoring={results.report.contest.scoring}
                      selected={selected}
                      onChange={setSelected}
                      outcomes={outcomes}
                      showPoints={showPoints}
                      dict={dict}
                    />
                    <NamedIssue axis={scope.registrations} listed={results.report.rows.length} t={t} />
                  </>
                )}
              </fieldset>
            )}
          </PlanPanel>
        )}
      </ActionForm>
    </div>
  );
}

/**
 * Why the ticked rows cannot be previewed: nothing ticked, or more named than
 * one rejudge may name. Every row ticked is "all", which has no cap.
 */
function namedIssue(axis: RejudgeAxis): "nobody" | "full" | undefined {
  if (axis === "all") return undefined;
  if (axis.length === 0) return "nobody";
  return axis.length > REJUDGE_MAX_REGISTRATIONS ? "full" : undefined;
}

/** The sentence under the table for `namedIssue`; a table with no rows says it is empty itself. */
function NamedIssue({ axis, listed, t }: { axis: RejudgeAxis; listed: number; t: Labels }) {
  const issue = namedIssue(axis);
  if (issue === "full") return <p className="max-w-body text-small text-warn">{t.participants.full}</p>;
  if (issue === "nobody" && listed > 0) return <p className="text-small text-ink-3">{t.participants.nobody}</p>;
  return null;
}

/** A plan on screen, and the scope it is of. */
type Shown = { plan: RejudgePlan; scope: RejudgeScope; applied: boolean };

/** Refusals of a plan that has moved since its preview: only a new preview can be applied. */
const MOVED = ["contest_changed", "rejudge_plan_changed"];

/** Refusals after which the plan on screen can never be applied: the moved ones, and a contest no longer rejudgeable. */
const PLAN_GONE = [...MOVED, "rejudge_not_available"];

/**
 * The plan to show for the form's state. A state that carries one shows it,
 * the fresh plan of a `rejudge_plan_changed` included; a refusal in
 * `PLAN_GONE` that carries none drops it; any other refusal keeps the one on
 * screen, so a busy server is answered by pressing again.
 */
function useShown(state: RejudgeState): Shown | undefined {
  const [seen, setSeen] = useState(state);
  const [shown, setShown] = useState<Shown | undefined>(undefined);
  if (state !== seen) {
    setSeen(state);
    if (state.plan && state.scope) {
      setShown({ plan: state.plan, scope: state.scope, applied: state.applied === true });
    } else if (state.code !== undefined && PLAN_GONE.includes(state.code)) {
      setShown(undefined);
    }
  }
  return shown;
}

/**
 * The form's contents: the participants, the preview and the plan it shows.
 * `participants` is handed what the plan on screen does to each row, only
 * while that plan is a preview of this very scope: once applied, the table's
 * scores are already the new ones.
 */
function PlanPanel({
  state,
  scope,
  ready,
  contestId,
  running,
  questions,
  showPoints,
  locale,
  dict,
  children: participants,
}: {
  state: RejudgeState;
  scope: RejudgeScope;
  ready: boolean;
  contestId: string;
  running: boolean;
  questions: RejudgeQuestion[];
  showPoints: boolean;
  locale: Locale;
  dict: RejudgeDict;
  children: (outcomes: ReadonlyMap<string, RowOutcome> | undefined) => ReactNode;
}) {
  const t = dict.workspace.rejudge;
  const shown = useShown(state);
  // An applied plan stays as the record of what was written; any other is
  // shown only for the scope it was previewed for.
  const current = shown && (shown.applied || sameScope(shown.scope, scope)) ? shown : undefined;
  const [pressed, setPressed] = useState<"preview" | "apply">("preview");
  // Kept between renders, or every memoized row of the table would render on every tick.
  const outcomes = useMemo(() => (current && !current.applied ? rowOutcomes(current.plan) : undefined), [current]);

  return (
    <>
      {participants(outcomes)}

      <div className="flex flex-col gap-2">
        <ActionButton
          name="intent"
          value="preview"
          variant={current && !current.applied ? "secondary" : "primary"}
          className="self-start"
          disabled={!ready}
          pendingLabel={pressed === "preview" ? t.previewing : undefined}
          onClick={() => setPressed("preview")}
        >
          {t.preview}
        </ActionButton>
        <ActionOutcome>
          {state.code !== undefined && MOVED.includes(state.code) && !state.plan ? (
            <p className="text-ink-2">{t.previewAgain}</p>
          ) : null}
        </ActionOutcome>
        <ReloadWhenChanged label={dict.workspace.reload} />
        {shown && !current ? <p className="max-w-body text-small text-warn">{t.scopeChanged}</p> : null}
      </div>

      {current?.applied ? (
        <div role="status" className="flex flex-col gap-4">
          <p className="max-w-body text-body text-good">{t.applied}</p>
          <Facts plan={current.plan} running={running} showPoints={showPoints} t={t} />
          <InlineLink href={`/contests/${contestId}/standings`} className="self-start">
            {t.standings}
          </InlineLink>
        </div>
      ) : current ? (
        <PlanView
          key={current.plan.planDigest}
          plan={current.plan}
          running={running}
          questions={questions}
          showPoints={showPoints}
          locale={locale}
          applying={pressed === "apply"}
          onApply={() => setPressed("apply")}
          t={t}
        />
      ) : null}
    </>
  );
}

/**
 * The counts of a plan, each whole even when its list is cut short. The
 * reopened count only while the contest runs: once it has finished, nobody
 * can answer a reopened question.
 */
function Facts({
  plan,
  running,
  showPoints,
  t,
}: {
  plan: RejudgePlan;
  running: boolean;
  showPoints: boolean;
  t: Labels;
}) {
  const facts: [string, number][] = [
    [t.facts.examined, plan.pairsExamined],
    [t.facts.changed, plan.pairsChanged],
    ...(running ? [[t.facts.reopened, plan.reopened] as [string, number]] : []),
    ...(showPoints ? [[t.facts.net, plan.netPoints] as [string, number]] : []),
  ];
  return (
    <dl className="flex flex-wrap gap-x-8 gap-y-3">
      {facts.map(([label, value]) => (
        <div key={label} className="flex flex-col gap-0.5">
          <dt className="font-mono text-label text-ink-3 uppercase">{label}</dt>
          <dd className="font-mono text-data text-ink tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/**
 * A previewed plan: its counts, its changes in the API's order (the losers,
 * then the gainers, then the pairs that do neither, split by the counts), and
 * the apply, which waits for the organiser to accept the losses when anybody
 * loses. Keyed by the plan's digest, so a new plan asks again.
 */
function PlanView({
  plan,
  running,
  questions,
  showPoints,
  locale,
  applying,
  onApply,
  t,
}: {
  plan: RejudgePlan;
  running: boolean;
  questions: RejudgeQuestion[];
  showPoints: boolean;
  locale: Locale;
  applying: boolean;
  onApply: () => void;
  t: Labels;
}) {
  const [accepted, setAccepted] = useState(false);
  const confirmId = useId();
  const losers = plan.changes.slice(0, plan.losers);
  const gainers = plan.changes.slice(plan.losers, plan.losers + plan.gainers);
  const neither = plan.changes.slice(plan.losers + plan.gainers);
  const mustAccept = plan.losingParticipants > 0;
  // Where the contest ranks by when a question was solved, a pair can gain or
  // lose with the same grade either side, its solve moved to another attempt;
  // the plan carries no attempt numbers to show.
  const groups: [string, RejudgeChange[], string | undefined][] = [
    [plural(t.losing, plan.losingParticipants, locale), losers, t.movedSolve.losing],
    [plural(t.gaining, plan.gainingParticipants, locale), gainers, t.movedSolve.gaining],
    [t.neither, neither, undefined],
  ];

  return (
    <div className="flex flex-col gap-6">
      <Facts plan={plan} running={running} showPoints={showPoints} t={t} />

      {plan.pairsChanged === 0 ? (
        <p className="max-w-body text-body text-ink-2">{t.nothing}</p>
      ) : (
        <>
          {plan.changesTruncated ? (
            <p className="max-w-body text-small text-warn">
              {fill(t.truncated, { shown: plan.changes.length, total: plan.pairsChanged })}
            </p>
          ) : null}

          {groups.map(([heading, changes, moved]) =>
            changes.length === 0 ? null : (
              <ChangeTable
                key={heading}
                heading={heading}
                note={changes.some(sameGrade) ? moved : undefined}
                changes={changes}
                questions={questions}
                showPoints={showPoints}
                t={t}
              />
            ),
          )}

          <input type="hidden" name="expectedVersion" value={plan.contestVersion} />
          <input type="hidden" name="planDigest" value={plan.planDigest} />
          {mustAccept ? (
            <label htmlFor={confirmId} className="flex cursor-pointer items-center gap-2 text-body text-ink">
              <Checkbox id={confirmId} checked={accepted} onCheckedChange={(value) => setAccepted(value === true)} />
              {plural(t.confirm, plan.losingParticipants, locale)}
            </label>
          ) : null}
          {mustAccept && accepted ? <input type="hidden" name="confirmLosses" value="true" /> : null}

          <ActionButton
            name="intent"
            value="apply"
            variant={mustAccept ? "danger" : "primary"}
            className="self-start"
            disabled={mustAccept && !accepted}
            pendingLabel={applying ? t.applying : undefined}
            onClick={onApply}
          >
            {t.apply}
          </ActionButton>
        </>
      )}
    </div>
  );
}

/** Whether a change reads the same before and after: the solve itself moved. */
function sameGrade(change: RejudgeChange): boolean {
  return change.correctBefore === change.correctAfter && change.pointsBefore === change.pointsAfter;
}

/** One group of changed pairs, with what the screen adds under its heading. */
function ChangeTable({
  heading,
  note,
  changes,
  questions,
  showPoints,
  t,
}: {
  heading: string;
  note?: string;
  changes: RejudgeChange[];
  questions: RejudgeQuestion[];
  showPoints: boolean;
  t: Labels;
}) {
  const headingId = useId();
  const ord = new Map(questions.map((question) => [question.id, question.ord]));

  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-3">
      <h3 id={headingId} className="text-h3 text-ink">
        {heading}
      </h3>
      {note ? <p className="max-w-body text-small text-ink-3">{note}</p> : null}
      <ScrollBox>
        <table className="w-full min-w-xl border-collapse text-left">
          <thead>
            <tr>
              <th scope="col" className={TABLE_HEAD}>
                {t.columns.participant}
              </th>
              <th scope="col" className={cn(TABLE_HEAD, "w-20")}>
                {t.columns.question}
              </th>
              <th scope="col" className={cn(TABLE_HEAD, "w-28")}>
                {t.columns.before}
              </th>
              <th scope="col" className={cn(TABLE_HEAD, "w-28")}>
                {t.columns.after}
              </th>
              {showPoints ? (
                <th scope="col" className={cn(TABLE_HEAD, "w-32 text-right")}>
                  {t.columns.total}
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>
            {changes.map((change) => {
              const n = ord.get(change.questionId);
              return (
                <tr key={`${change.registrationId} ${change.questionId}`}>
                  <th scope="row" className={cn(CELL, "text-left font-normal text-row text-ink")}>
                    {change.participantName || <span className="text-ink-3">{t.unnamed}</span>}
                  </th>
                  <td className={cn(CELL, "font-mono text-data text-ink-2")}>
                    {n === undefined ? "—" : fill(t.questions.chip, { n })}
                  </td>
                  <td className={CELL}>
                    <Grade correct={change.correctBefore} points={change.pointsBefore} showPoints={showPoints} t={t} />
                  </td>
                  <td className={CELL}>
                    <Grade correct={change.correctAfter} points={change.pointsAfter} showPoints={showPoints} t={t} />
                  </td>
                  {showPoints ? (
                    <td className={cn(CELL, "text-right font-mono text-data text-ink-2 tabular-nums")}>
                      {fill(t.total, { from: change.totalBefore, to: change.totalAfter })}
                    </td>
                  ) : null}
                </tr>
              );
            })}
          </tbody>
        </table>
      </ScrollBox>
    </section>
  );
}

function Grade({
  correct,
  points,
  showPoints,
  t,
}: {
  correct: boolean;
  points: number;
  showPoints: boolean;
  t: Labels;
}) {
  return (
    <span className="flex items-baseline gap-2 font-mono text-data">
      <span className={cn("text-label uppercase", correct ? "text-good" : "text-bad")}>
        {correct ? t.correct : t.wrong}
      </span>
      {showPoints ? <span className="text-ink-2 tabular-nums">{points}</span> : null}
    </span>
  );
}
