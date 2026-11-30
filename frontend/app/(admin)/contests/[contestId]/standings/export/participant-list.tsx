"use client";

import { hasPrize } from "@/components/product/standings";
import type { Scoring } from "@/lib/api/contests";
import type { ResultsRow } from "@/lib/api/results";
import type { Dictionary } from "@/lib/i18n/dictionary";

import { ResultsList, ResultsListRow, useRowToggle, useVisibleRows } from "../../results-list";
import { allSelection, prizeSelection } from "../../results-selection";
import { ResultsToolbar } from "../../results-toolbar";

/**
 * Who a results export carries: a place range, quick picks, a search and a
 * checkbox per row. The places are the export's own, counted without the
 * disqualified, so "from 1 to 10" ticks the rows the file calls 1 to 10.
 */
export function ParticipantList({
  rows,
  scoring,
  selected,
  onChange,
  dict,
}: {
  rows: ResultsRow[];
  scoring: Scoring;
  selected: ReadonlySet<string>;
  onChange(next: Set<string>): void;
  dict: Dictionary;
}) {
  const t = dict.leaderboard.export;
  const { query, setQuery, visible } = useVisibleRows(rows);
  const toggle = useRowToggle(selected, onChange);
  const prizes = hasPrize(rows);
  const icpc = scoring === "icpc";

  return (
    <div className="@container flex min-w-0 flex-col gap-3">
      <ResultsToolbar
        rows={rows}
        selected={selected}
        onChange={onChange}
        picks={[
          { label: t.prizeWinners, pick: prizeSelection },
          { label: t.all, pick: allSelection },
          { label: t.none, pick: () => new Set() },
        ]}
        query={query}
        onQueryChange={setQuery}
        heading={t.whom}
        dict={dict}
      />
      <ResultsList
        rows={rows}
        visible={visible}
        lead={<span className="size-4 shrink-0" />}
        icpc={icpc}
        prizes={prizes}
        dict={dict}
      >
        {visible.map((row) => (
          <ResultsListRow
            key={row.id}
            row={row}
            checked={selected.has(row.id)}
            onToggle={toggle}
            icpc={icpc}
            prizes={prizes}
            // Focused from the keyboard, a row stops above the download bar the form pins while it is one column.
            checkboxClassName="@max-3xl/export:scroll-mb-36"
            dict={dict}
          />
        ))}
      </ResultsList>
    </div>
  );
}
