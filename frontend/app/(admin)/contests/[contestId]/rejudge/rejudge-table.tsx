"use client";

import { type ComponentProps, memo } from "react";

import { hasPrize } from "@/components/product/standings";
import { Checkbox } from "@/components/ui/checkbox";
import type { Scoring } from "@/lib/api/contests";
import type { ResultsRow } from "@/lib/api/results";
import type { Dictionary } from "@/lib/i18n/dictionary";
import { cn } from "@/lib/utils";

import { ResultsList, ResultsListRow, useRowToggle, useVisibleRows, type ResultsDict } from "../results-list";
import { everyoneSelection, everyRowTicked, prizeSelection } from "../results-selection";
import { ResultsToolbar } from "../results-toolbar";
import { signedDelta, type RowMark, type RowOutcome } from "./outcomes";

/** The words the table reads: the results list's and the rejudge screen's. */
export type RejudgeTableDict = ResultsDict & { workspace: Pick<Dictionary["workspace"], "rejudge"> };

const MARK_TONE: Record<RowMark, string> = { loses: "text-bad", gains: "text-good", changes: "text-ink-3" };

/**
 * Whom a rejudge covers: every registration with its standing, ticked by a
 * place range, a quick pick, a search and a checkbox per row, and after a
 * preview what the plan does to each row it lists. None of its inputs is
 * named, so the form it sits in submits only what that form derives from
 * the ticks.
 */
export function RejudgeTable({
  rows,
  scoring,
  selected,
  onChange,
  outcomes,
  showPoints,
  dict,
}: {
  rows: ResultsRow[];
  scoring: Scoring;
  selected: ReadonlySet<string>;
  onChange(next: Set<string>): void;
  /** Present only while a preview of this very selection is on screen and not applied. */
  outcomes?: ReadonlyMap<string, RowOutcome>;
  /** False under ICPC: the after column shows the mark alone. */
  showPoints: boolean;
  dict: RejudgeTableDict;
}) {
  const t = dict.leaderboard.export;
  const p = dict.workspace.rejudge.participants;
  const { query, setQuery, visible } = useVisibleRows(rows);
  const toggle = useRowToggle(selected, onChange);
  const prizes = hasPrize(rows);
  const icpc = scoring === "icpc";

  const shownTicked = visible.filter((row) => selected.has(row.id)).length;
  const allShown = visible.length > 0 && shownTicked === visible.length;
  const everyoneTicked = everyRowTicked(selected, rows);

  function tickShown() {
    const next = new Set(selected);
    for (const row of visible) {
      if (allShown) next.delete(row.id);
      else next.add(row.id);
    }
    onChange(next);
  }

  return (
    <div className="@container flex min-w-0 flex-col gap-3">
      <ResultsToolbar
        rows={rows}
        selected={selected}
        onChange={onChange}
        picks={[
          { label: t.prizeWinners, pick: prizeSelection },
          { label: p.everyone, pick: everyoneSelection },
          { label: t.none, pick: () => new Set() },
        ]}
        query={query}
        onQueryChange={setQuery}
        note={everyoneTicked ? p.everyoneNote : null}
        dict={dict}
      />
      <ResultsList
        rows={rows}
        visible={visible}
        lead={
          <Checkbox
            checked={allShown}
            indeterminate={shownTicked > 0 && !allShown}
            disabled={visible.length === 0}
            onCheckedChange={tickShown}
            aria-label={p.tickShown}
          />
        }
        trailingHead={outcomes ? p.after : undefined}
        icpc={icpc}
        prizes={prizes}
        dict={dict}
      >
        {visible.map((row) => (
          <RejudgeRow
            key={row.id}
            row={row}
            checked={selected.has(row.id)}
            onToggle={toggle}
            icpc={icpc}
            prizes={prizes}
            withAfter={outcomes !== undefined}
            outcome={outcomes?.get(row.id)}
            showPoints={showPoints}
            dict={dict}
          />
        ))}
      </ResultsList>
    </div>
  );
}

/** A results row with the plan's effect on it, under points the total after and the move, then the mark. */
const RejudgeRow = memo(function RejudgeRow({
  outcome,
  showPoints,
  withAfter,
  dict,
  ...rest
}: Omit<ComponentProps<typeof ResultsListRow>, "withTrailing" | "trailing" | "checkboxClassName" | "dict"> & {
  dict: RejudgeTableDict;
  withAfter: boolean;
  outcome: RowOutcome | undefined;
  showPoints: boolean;
}) {
  const p = dict.workspace.rejudge.participants;
  const delta = outcome ? signedDelta(outcome.totalBefore, outcome.totalAfter) : "";
  return (
    <ResultsListRow
      {...rest}
      dict={dict}
      withTrailing={withAfter}
      trailing={
        outcome ? (
          <>
            <span className="sr-only">{p.after} </span>
            {showPoints ? <span className="text-ink">{outcome.totalAfter}</span> : null}
            {showPoints && delta !== "" ? <span className="text-ink-2">{delta}</span> : null}
            <span className={cn("whitespace-nowrap", MARK_TONE[outcome.mark])}>{p.marks[outcome.mark]}</span>
          </>
        ) : null
      }
    />
  );
});
