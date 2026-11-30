"use client";

import { memo, useId, useState } from "react";

import type { Answers, Attempt } from "@/lib/api/journal";
import { formatMoment, formatSeconds } from "@/lib/format/datetime";
import { cn } from "@/lib/utils";

import { QueryRow, type QueryRowLabels } from "./query-row";
import { fill } from "@/lib/i18n/fill";

export type AnswerAttemptsLabels = {
  empty: string;
  truncated: string;
  question: string;
  attempt: string;
  correct: string;
  wrong: string;
  /** An attempt a rejudge found after the pair's solve, which counts for nothing. */
  afterSolve: string;
  points: string;
  queriesToggle: string;
  noQueries: string;
  moreQueries: string;
  window: string;
};

/**
 * Every attempt by question, each opening to the queries since the previous
 * attempt on any question. The API caps queries per attempt and counts the rest
 * (`moreQueries`). Shared by staff monitoring and the participant's report.
 */
export function AnswerAttempts({
  answers,
  labels,
  queryLabels,
  statuses,
  locale,
  address = false,
}: {
  answers: Answers;
  labels: AnswerAttemptsLabels;
  /** Labels for the queries under an attempt. */
  queryLabels: QueryRowLabels;
  statuses: Record<string, string>;
  locale: string;
  address?: boolean;
}) {
  const total = answers.questions.reduce((sum, question) => sum + question.attempts.length, 0);

  if (answers.questions.length === 0) return <p className="text-body text-ink-2">{labels.empty}</p>;

  return (
    <div className="flex min-w-0 flex-col gap-8">
      <div className="flex flex-col gap-1">
        <p className="text-small text-ink-3">{labels.window}</p>
        {answers.truncated ? (
          <p className="text-small text-warn">{fill(labels.truncated, { n: total })}</p>
        ) : null}
      </div>
      {answers.questions.map((question) => (
        <QuestionAttempts
          key={question.questionId}
          ord={question.questionOrd}
          attempts={question.attempts}
          labels={labels}
          queryLabels={queryLabels}
          statuses={statuses}
          locale={locale}
          address={address}
        />
      ))}
    </div>
  );
}

function QuestionAttempts({
  ord,
  attempts,
  labels,
  queryLabels,
  statuses,
  locale,
  address,
}: {
  ord: number;
  attempts: Attempt[];
  labels: AnswerAttemptsLabels;
  queryLabels: QueryRowLabels;
  statuses: Record<string, string>;
  locale: string;
  address: boolean;
}) {
  const headingId = useId();
  return (
    <section aria-labelledby={headingId} className="flex min-w-0 flex-col gap-2">
      <h3 id={headingId} className="text-h3 text-ink">
        {fill(labels.question, { n: ord })}
      </h3>
      <ol className="flex min-w-0 flex-col border-t border-line">
        {attempts.map((attempt) => (
          <AttemptRow
            key={attempt.id}
            attempt={attempt}
            labels={labels}
            queryLabels={queryLabels}
            statuses={statuses}
            locale={locale}
            address={address}
          />
        ))}
      </ol>
    </section>
  );
}

const AttemptRow = memo(function AttemptRow({
  attempt,
  labels,
  queryLabels,
  statuses,
  locale,
  address,
}: {
  attempt: Attempt;
  labels: AnswerAttemptsLabels;
  queryLabels: QueryRowLabels;
  statuses: Record<string, string>;
  locale: string;
  address: boolean;
}) {
  const [open, setOpen] = useState(false);
  const listId = useId();
  const count = attempt.queries.length + attempt.moreQueries;

  return (
    <li className="flex min-w-0 flex-col gap-2 border-b border-line py-3">
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-4 gap-y-1">
        <span className="font-mono text-label text-ink-3 uppercase">
          {fill(labels.attempt, { n: attempt.attemptNo })}
        </span>
        <time
          dateTime={attempt.submittedAt}
          title={formatMoment(attempt.submittedAt, { locale })}
          className="font-mono text-label text-ink-3 tabular-nums"
        >
          {formatSeconds(attempt.submittedAt, { locale })}
        </time>
        {attempt.afterSolve ? (
          <span className="font-mono text-label text-ink-3 uppercase">{labels.afterSolve}</span>
        ) : (
          <>
            <span className={cn("font-mono text-label uppercase", attempt.correct ? "text-good" : "text-bad")}>
              {attempt.correct ? labels.correct : labels.wrong}
            </span>
            <span className="font-mono text-label text-ink-2 tabular-nums">
              {fill(labels.points, { n: attempt.points })}
            </span>
          </>
        )}
      </div>
      <p className="min-w-0 font-mono text-data break-words whitespace-pre-wrap text-ink">{attempt.value}</p>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen((current) => !current)}
        className="self-start text-small text-ink-2 underline-offset-4 hover:text-ink hover:underline"
      >
        {fill(labels.queriesToggle, { n: count })}
      </button>
      <div id={listId} className="flex min-w-0 flex-col gap-2 border-l-2 border-line pl-3 empty:hidden max-narrow:pl-2">
        {open ? (
          attempt.queries.length === 0 && attempt.moreQueries === 0 ? (
            <p className="text-small text-ink-3">{labels.noQueries}</p>
          ) : (
            <>
              {/* Oldest first; the API keeps the first ones and counts the rest. */}
              <ol className="flex min-w-0 flex-col">
                {attempt.queries.map((query) => (
                  <QueryRow
                    key={query.cursor}
                    query={query}
                    labels={queryLabels}
                    statuses={statuses}
                    locale={locale}
                    address={address}
                  />
                ))}
              </ol>
              {attempt.moreQueries > 0 ? (
                <p className="text-small text-ink-3">{fill(labels.moreQueries, { n: attempt.moreQueries })}</p>
              ) : null}
            </>
          )
        ) : null}
      </div>
    </li>
  );
});
