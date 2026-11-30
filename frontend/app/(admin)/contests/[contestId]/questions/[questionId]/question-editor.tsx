"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { ActionFooter, ActionForm } from "@/components/product/action-form";
import { Button, buttonVariants } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip } from "@/components/ui/tooltip";
import { type Question } from "@/lib/api/content";
import { MATCH_KINDS, QUESTION_KINDS } from "@/lib/api/content-terms";
import type { Contest, Scoring } from "@/lib/api/contests";
import {
  answersEditable,
  atVersion,
  contentEditable,
  MAX_PENALTY_PCT,
  MAX_QUESTION_TITLE_CHARS,
  rejudgeHref,
  showsPoints,
} from "@/lib/api/contests-terms";
import type { Dictionary } from "@/lib/i18n/dictionary";
import { fill } from "@/lib/i18n/fill";
import { cn } from "@/lib/utils";

import { ReloadWhenChanged } from "../../reload-when-changed";
import { type QuestionState, saveAnswersAction, saveQuestionAction } from "./actions";

/**
 * One question in one form with one save, so a partial failure cannot leave
 * part of it committed and a change of kind can move with its options and
 * answers. Sections follow the order of the work: what it is, what it says,
 * what counts as right. Once the contest has started, and until it is
 * archived, the same form saves the answers alone and the rest reads as it
 * does when frozen.
 */
export function QuestionEditor({
  contest,
  question,
  languages,
  sequentialActive,
  scoring,
  otherVisibleQuestions,
  otherVisibleFinals,
  dict,
}: {
  contest: Pick<Contest, "id" | "version" | "status">;
  question: Question;
  languages: string[];
  // Whether sequential progression (docs/ARCHITECTURE.md §6.1.1) is in
  // effect, computed by the page so the rule is not restated here.
  sequentialActive: boolean;
  scoring: Scoring;
  // How many of the contest's other questions are shown (and, of those, final
  // ones), counted by the page for the hint beside the visibility switch.
  // Undefined when the page could not count them: no hint then.
  otherVisibleQuestions: number | undefined;
  otherVisibleFinals: number | undefined;
  dict: Dictionary;
}) {
  const editable = contentEditable(contest.status);
  const answersOnly = !editable && answersEditable(contest.status);

  return (
    <ActionForm
      action={editable ? saveQuestionAction : saveAnswersAction}
      {...atVersion(contest, JSON.stringify(question), { questionId: question.id })}
      errors={dict.errors}
      className="flex flex-col gap-12"
    >
      {(state) => (
        <QuestionFields
          question={question}
          languages={languages}
          editable={editable}
          answersOnly={answersOnly}
          state={state}
          rejudgeHref={rejudgeHref(contest.id, question.id)}
          sequentialActive={sequentialActive}
          scoring={scoring}
          otherVisibleQuestions={otherVisibleQuestions}
          otherVisibleFinals={otherVisibleFinals}
          dict={dict}
        />
      )}
    </ActionForm>
  );
}

/** The question being edited, inside the form so a reload starts its kind and options over. */
function QuestionFields({
  question,
  languages,
  editable,
  answersOnly,
  state,
  rejudgeHref,
  sequentialActive,
  scoring,
  otherVisibleQuestions,
  otherVisibleFinals,
  dict,
}: Omit<Parameters<typeof QuestionEditor>[0], "contest"> & {
  editable: boolean;
  /** Started and not archived: the answers alone are saved, by their own action. */
  answersOnly: boolean;
  /** How the last save went. */
  state: QuestionState;
  rejudgeHref: string;
}) {
  // Option ids are edited in one section and labelled in another, so the label
  // rows must follow what is typed before a save.
  const [choiceIds, setChoiceIds] = useState<string[]>(question.choiceIds);
  const [kind, setKind] = useState(question.kind);

  return (
    <>
      <ShapeSection
        question={question}
        editable={editable}
        sequentialActive={sequentialActive}
        scoring={scoring}
        otherVisibleQuestions={otherVisibleQuestions}
        otherVisibleFinals={otherVisibleFinals}
        dict={dict}
        kind={kind}
        onKind={setKind}
        choiceIds={choiceIds}
        onChoiceIds={setChoiceIds}
      />

      <TextsSection
        question={question}
        languages={languages}
        choiceIds={kind === "choice" ? choiceIds : []}
        editable={editable}
        dict={dict}
      />

      <AnswersSection
        question={question}
        kind={kind}
        choiceIds={choiceIds}
        editable={editable || answersOnly}
        afterStart={answersOnly}
        dict={dict}
      />

      <div className="border-t border-line pt-5">
        <ActionFooter labels={dict.workspace.question} disabled={!editable && !answersOnly}>
          <ReloadWhenChanged label={dict.workspace.reload} />
          {state.choiceCapExceeded ? (
            <p role="status" className="max-w-body text-small text-warn">
              {dict.workspace.question.answers.choiceCapExceeded}
            </p>
          ) : null}
          {/* Saved answers regrade nothing until a rejudge. */}
          {answersOnly && state.ok ? (
            <Link
              href={rejudgeHref}
              className={buttonVariants({ variant: "secondary", size: "sm", className: "self-start" })}
            >
              {dict.workspace.question.answers.rejudge}
            </Link>
          ) : null}
        </ActionFooter>
      </div>
    </>
  );
}

/** A titled part of the question, with help behind a "?". */
function Section({
  title,
  help,
  dict,
  children,
}: {
  title: string;
  help: string;
  dict: Dictionary;
  children: React.ReactNode;
}) {
  return (
    <section className="flex flex-col gap-5 border-t border-line pt-5">
      <div className="flex items-center gap-2">
        <h3 className="text-h3 text-ink">{title}</h3>
        <Tooltip label={dict.chrome.helpLabel}>{help}</Tooltip>
      </div>
      {children}
    </section>
  );
}

function ShapeSection({
  question,
  editable,
  sequentialActive,
  scoring,
  otherVisibleQuestions,
  otherVisibleFinals,
  dict,
  kind,
  onKind,
  choiceIds,
  onChoiceIds,
}: {
  question: Question;
  editable: boolean;
  sequentialActive: boolean;
  scoring: Scoring;
  otherVisibleQuestions: number | undefined;
  otherVisibleFinals: number | undefined;
  dict: Dictionary;
  kind: string;
  onKind: (value: Question["kind"]) => void;
  choiceIds: string[];
  onChoiceIds: (value: string[]) => void;
}) {
  const t = dict.workspace.question;
  // A field the mode ignores is not shown, but its stored value is still
  // resubmitted (hidden input below), so reverting the mode before the start
  // finds it unchanged: ICPC ignores points and penalty, first to solve the
  // penalty.
  const showPoints = showsPoints(scoring);
  const showPenalty = scoring === "points";

  // Mirrored only for the live preview and warning; the inputs stay
  // uncontrolled so a save shows the server's copy.
  const [points, setPoints] = useState(question.points);
  const [penaltyPct, setPenaltyPct] = useState<number | null>(question.penaltyPct);
  const [unlimitedAttempts, setUnlimitedAttempts] = useState(question.maxAttempts == null);
  // Only points scoring has bonus questions; elsewhere the box is disabled,
  // so it is not submitted and a save leaves the question regular, as shown.
  const bonusAllowed = scoring === "points";
  const [bonus, setBonus] = useState(question.isBonus && bonusAllowed);
  // A wrong answer to a bonus question costs nothing, so its penalty field is
  // disabled and the stored value resubmitted.
  const penaltyUnused = bonus;

  const penaltyPerAttempt = Math.floor((points * (penaltyPct ?? 0)) / 100);
  const bonusHintId = useId();

  // Mirrors the publication gate: with nothing else shown it reports only
  // that every question is hidden; otherwise a winner contest needs a shown
  // final.
  const [visible, setVisible] = useState(question.isVisible);
  const hiddenHintId = useId();
  const hiddenHint =
    visible || !editable
      ? undefined
      : otherVisibleQuestions === 0
        ? t.shape.hiddenLastVisible
        : scoring === "winner" && kind === "final" && otherVisibleFinals === 0
          ? t.shape.hiddenWinnerFinal
          : undefined;

  return (
    <>
      <Section title={t.shape.heading} help={t.shape.help} dict={dict}>
        <fieldset className="flex flex-col gap-2.5">
          <legend className="pb-2 font-mono text-label text-ink-3 uppercase">{t.shape.kind}</legend>
          {QUESTION_KINDS.map((value) => (
            <label
              key={value}
              className="flex cursor-pointer items-baseline gap-3 text-control text-ink"
            >
              <input
                type="radio"
                name="kind"
                value={value}
                checked={kind === value}
                disabled={!editable}
                onChange={() => onKind(value)}
                className="size-4 cursor-pointer accent-cta disabled:cursor-not-allowed"
              />
              <span>
                {dict.workspace.questions.kind[value]}
                <span className="ml-2 text-small text-ink-3">{t.shape.kindHint[value]}</span>
              </span>
            </label>
          ))}
        </fieldset>

        <div className="grid gap-6 narrow:grid-cols-2">
          {showPoints ? (
            <Field
              id="points"
              label={t.shape.points}
              help={t.shape.pointsHelp}
              helpLabel={dict.chrome.helpLabel}
            >
              <Input
                name="points"
                type="number"
                min={0}
                step={1}
                defaultValue={question.points}
                onChange={(event) => {
                  const value = Number(event.target.value);
                  setPoints(Number.isFinite(value) && value >= 0 ? value : 0);
                }}
                disabled={!editable}
              />
            </Field>
          ) : (
            <input type="hidden" name="points" value={points} />
          )}

          <Field id="maxAttempts" label={t.shape.attempts} hint={t.shape.attemptsHint}>
            <Input
              name="maxAttempts"
              type="number"
              min={1}
              step={1}
              defaultValue={question.maxAttempts ?? ""}
              placeholder={t.shape.unlimited}
              onChange={(event) => setUnlimitedAttempts(event.target.value.trim() === "")}
              disabled={!editable}
            />
          </Field>
        </div>

        {/* The publish gate refuses unlimited attempts under sequential
           progression (docs/ARCHITECTURE.md §6.1.1): a stuck participant
           could not move on. ICPC is exempt, since a wrong attempt costs
           penalty time there. */}
        {sequentialActive && unlimitedAttempts ? (
          scoring === "icpc" ? (
            <p className="max-w-body text-small text-ink-3">{t.shape.sequentialIcpcUnlimited}</p>
          ) : (
            <p className="max-w-body text-small text-warn">{t.shape.sequentialNeedsAttempts}</p>
          )
        ) : null}
        {/* Likewise for winner scoring: a wrong final answer costs nothing, so
           the gate refuses unlimited attempts. */}
        {scoring === "winner" && kind === "final" && unlimitedAttempts ? (
          <p className="max-w-body text-small text-warn">{t.shape.winnerFinalNeedsAttempts}</p>
        ) : null}

        {showPenalty ? (
          <>
            <Field
              id="penaltyPct"
              label={t.shape.penalty}
              help={t.shape.penaltyHelp}
              helpLabel={dict.chrome.helpLabel}
              hint={bonus ? t.shape.bonusNoPenalty : undefined}
            >
              <Input
                name={penaltyUnused ? undefined : "penaltyPct"}
                type="number"
                min={0}
                max={MAX_PENALTY_PCT}
                step={1}
                defaultValue={question.penaltyPct}
                onChange={(event) => {
                  const raw = event.target.value.trim();
                  if (raw === "") {
                    setPenaltyPct(null);
                    return;
                  }
                  const value = Number(raw);
                  setPenaltyPct(Number.isFinite(value) ? value : null);
                }}
                disabled={!editable || penaltyUnused}
                className="max-w-40"
              />
            </Field>

            {/* The penalty worked out for this question
               (docs/ARCHITECTURE.md §6.1.1); not used for a bonus. */}
            {!penaltyUnused ? (
              <p className="-mt-3 max-w-body text-small text-ink-3">
                {fill(t.shape.penaltyPreview, { n: penaltyPerAttempt, points })}
              </p>
            ) : null}
          </>
        ) : null}
        {/* Disabled or absent inputs are not submitted; without this a save
           would zero the stored penalty. */}
        {!showPenalty || penaltyUnused ? (
          <input type="hidden" name="penaltyPct" value={penaltyPct ?? ""} />
        ) : null}

        {/* The API refuses options on any other kind. */}
        {kind === "choice" ? (
          <Field
            id="choiceIds"
            label={t.shape.choices}
            hint={t.shape.choicesHint}
            help={t.shape.choicesHelp}
            helpLabel={dict.chrome.helpLabel}
          >
            <Input
              name="choiceIds"
              defaultValue={choiceIds.join(", ")}
              onChange={(event) =>
                onChoiceIds(
                  event.target.value
                    .split(/[\s,;]+/)
                    .map((id) => id.trim())
                    .filter(Boolean),
                )
              }
              disabled={!editable}
            />
          </Field>
        ) : null}

        {/* Beside the label, so its name does not join the checkbox's. */}
        <div className="flex flex-col gap-1.5">
          <div className="flex items-center gap-2">
            <label className="flex w-fit cursor-pointer items-center gap-3 text-control text-ink">
              <input
                type="checkbox"
                name="isVisible"
                checked={visible}
                onChange={(event) => setVisible(event.target.checked)}
                disabled={!editable}
                aria-describedby={hiddenHint ? hiddenHintId : undefined}
                className="size-4 cursor-pointer accent-cta disabled:cursor-not-allowed"
              />
              {t.shape.visible}
            </label>
            <Tooltip label={dict.chrome.helpLabel}>{t.shape.visibleHelp}</Tooltip>
          </div>
          {hiddenHint ? (
            <p id={hiddenHintId} role="status" className="max-w-body pl-7 text-small text-warn">
              {hiddenHint}
            </p>
          ) : null}
        </div>

        {/* The rule is spelled out rather than behind a "?": it changes what
           the points mean. */}
        <div className="flex flex-col gap-1.5">
          <label className="flex w-fit cursor-pointer items-center gap-3 text-control text-ink">
            <input
              type="checkbox"
              name="isBonus"
              checked={bonus}
              onChange={(event) => setBonus(event.target.checked)}
              disabled={!editable || !bonusAllowed}
              aria-describedby={bonusHintId}
              className="size-4 cursor-pointer accent-cta disabled:cursor-not-allowed"
            />
            {t.shape.bonus}
          </label>
          <p id={bonusHintId} className="max-w-body pl-7 text-small text-ink-3">
            {t.shape.bonusHint}
          </p>
          {!bonusAllowed ? (
            <p className="max-w-body pl-7 text-small text-warn">{t.shape.bonusPointsOnly}</p>
          ) : null}
        </div>

      </Section>
    </>
  );
}

function TextsSection({
  question,
  languages,
  choiceIds,
  editable,
  dict,
}: {
  question: Question;
  languages: string[];
  choiceIds: string[];
  editable: boolean;
  dict: Dictionary;
}) {
  const t = dict.workspace.question;
  return (
    <>
      <Section title={t.texts.heading} help={t.texts.help} dict={dict}>
        {languages.length === 0 ? (
          <p className="max-w-body text-body text-ink-3">{dict.workspace.story.noLanguages}</p>
        ) : (
          <div className="grid gap-8 narrow:grid-cols-2">
            {languages.map((lang) => (
              <fieldset key={lang} className="flex min-w-0 flex-col gap-3">
                <legend className="pb-2 font-mono text-label text-ink uppercase">{lang}</legend>

                <TitleField
                  lang={lang}
                  initial={question.texts[lang]?.title ?? ""}
                  editable={editable}
                  dict={dict}
                />

                <label htmlFor={`body-${lang}`} className="text-small text-ink-2">
                  {t.texts.body}
                </label>
                <Textarea
                  id={`body-${lang}`}
                  name={`body.${lang}`}
                  defaultValue={question.texts[lang]?.bodyMd ?? ""}
                  disabled={!editable}
                  className="min-h-28"
                  placeholder={t.texts.placeholder}
                />

                {/* One label per option per language; the id stays fixed, which
                   keeps checking language-independent. */}
                {choiceIds.map((choiceId) => (
                  <div key={choiceId} className="flex items-center gap-3">
                    <span className="w-10 shrink-0 font-mono text-data text-ink-3">{choiceId}</span>
                    <Input
                      name={`choice.${lang}.${choiceId}`}
                      defaultValue={question.texts[lang]?.choices?.[choiceId] ?? ""}
                      disabled={!editable}
                      aria-label={`${t.texts.choiceLabel} ${choiceId} (${lang})`}
                    />
                  </div>
                ))}
              </fieldset>
            ))}
          </div>
        )}

      </Section>
    </>
  );
}

/**
 * One language's title with a counter. `maxLength` counts UTF-16 code units,
 * never fewer than the API's characters, so the field stops first.
 */
function TitleField({
  lang,
  initial,
  editable,
  dict,
}: {
  lang: string;
  initial: string;
  editable: boolean;
  dict: Dictionary;
}) {
  const t = dict.workspace.question.texts;
  const [count, setCount] = useState(initial.length);
  const id = `title-${lang}`;

  return (
    <div className="flex flex-col gap-2">
      <label htmlFor={id} className="text-small text-ink-2">
        {t.title}
      </label>
      <Input
        id={id}
        name={`title.${lang}`}
        defaultValue={initial}
        maxLength={MAX_QUESTION_TITLE_CHARS}
        disabled={!editable}
        aria-describedby={`${id}-hint ${id}-counter`}
        onChange={(event) => setCount(event.currentTarget.value.length)}
      />
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <p id={`${id}-hint`} className="text-small text-ink-3">
          {t.titleHint}
        </p>
        <p
          id={`${id}-counter`}
          className={cn(
            "shrink-0 text-small tabular-nums",
            count >= MAX_QUESTION_TITLE_CHARS ? "text-bad" : "text-ink-3",
          )}
        >
          {fill(t.titleCounter, { n: count, max: MAX_QUESTION_TITLE_CHARS })}
        </p>
      </div>
    </div>
  );
}

function AnswersSection({
  question,
  kind,
  choiceIds,
  editable,
  afterStart,
  dict,
}: {
  question: Question;
  kind: string;
  choiceIds: string[];
  editable: boolean;
  /** Only the answers are open, and answers already given are graded by the old ones until a rejudge. */
  afterStart: boolean;
  dict: Dictionary;
}) {
  const t = dict.workspace.question;
  // One spare row, so adding an answer needs no button or client state.
  const rows = [...question.answers, { id: undefined, matchKind: "exact" as const, value: "" }];
  const [extra, setExtra] = useState(0);

  return (
    <>
      <Section title={t.answers.heading} help={t.answers.help} dict={dict}>
        {afterStart ? <p className="max-w-body text-small text-ink-2">{t.answers.afterStart}</p> : null}
        <div className="flex flex-col gap-3">
          {[...rows, ...Array.from({ length: extra }, () => null)].map((answer, index) => (
            <div key={index} className="flex flex-wrap items-center gap-3">
              {/* A choice answer must be one of the option ids, so the field offers them. */}
              {kind === "choice" && choiceIds.length > 0 ? (
                <select
                  name="answerValue"
                  defaultValue={answer?.value ?? ""}
                  disabled={!editable}
                  className={cn(
                    "h-(--control-h) min-w-40 rounded-none border border-edge bg-transparent px-3",
                    "text-control text-ink transition-colors duration-(--t-input) ease-standard",
                    "hover:border-ink-2 focus-visible:border-ink",
                    "disabled:cursor-not-allowed disabled:bg-sunk disabled:text-ink-3",
                  )}
                  aria-label={t.answers.value}
                >
                  <option value="">{t.answers.pick}</option>
                  {choiceIds.map((choiceId) => (
                    <option key={choiceId} value={choiceId}>
                      {choiceId}
                    </option>
                  ))}
                </select>
              ) : (
                <Input
                  name="answerValue"
                  defaultValue={answer?.value ?? ""}
                  disabled={!editable}
                  placeholder={t.answers.value}
                  aria-label={t.answers.value}
                  className="max-w-80"
                />
              )}

              <select
                name="answerKind"
                defaultValue={answer?.matchKind ?? "exact"}
                disabled={!editable}
                className={cn(
                  "h-(--control-h) rounded-none border border-edge bg-transparent px-3",
                  "text-control text-ink transition-colors duration-(--t-input) ease-standard",
                  "hover:border-ink-2 focus-visible:border-ink",
                  "disabled:cursor-not-allowed disabled:bg-sunk disabled:text-ink-3",
                )}
                aria-label={t.answers.matchKind}
              >
                {MATCH_KINDS.map((value) => (
                  <option key={value} value={value}>
                    {t.answers.match[value]}
                  </option>
                ))}
              </select>
            </div>
          ))}
        </div>

        {editable ? (
          <Button
            type="button"
            variant="quiet"
            size="sm"
            className="self-start"
            onClick={() => setExtra((n) => n + 1)}
          >
            {t.answers.addRow}
          </Button>
        ) : null}

        {/* The action drops blank rows, so clearing a field removes the answer. */}
        <p className="max-w-body text-small text-ink-3">{t.answers.removeHint}</p>
        {/* Patterns are anchored to the whole answer (backend
           `compileAnswerPattern`), unlike substring matching. */}
        <p className="max-w-body text-small text-ink-3">{t.answers.regexHint}</p>

      </Section>
    </>
  );
}
