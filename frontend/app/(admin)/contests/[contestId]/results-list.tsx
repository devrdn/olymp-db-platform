"use client";

import {
  memo,
  type ReactNode,
  useCallback,
  useDeferredValue,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";

import { PlaceBadge, PrizeBadge } from "@/components/product/standings";
import { Checkbox } from "@/components/ui/checkbox";
import { Tag } from "@/components/ui/tag";
import type { ResultsRow } from "@/lib/api/results";
import type { Dictionary } from "@/lib/i18n/dictionary";
import { cn } from "@/lib/utils";

import { matchesSearch, toggled } from "./results-selection";

/** The words a results list and its toolbar read, so a screen can hand them that slice alone. */
export type ResultsDict = Pick<Dictionary, "leaderboard">;

/** What a row is called: its name, else its login or address; a deleted account says so. */
export function rowName(row: ResultsRow, names: Dictionary["leaderboard"]): string {
  return row.deleted ? names.deleted : row.fullName || row.login || row.email || names.deleted;
}

/** The search text and the rows it shows. */
export function useVisibleRows(rows: readonly ResultsRow[]) {
  const [query, setQuery] = useState("");
  // Two thousand rows are filtered behind the keystroke, not in front of it.
  const search = useDeferredValue(query);
  const visible = useMemo(() => rows.filter((row) => matchesSearch(row, search)), [rows, search]);
  return { query, setQuery, visible };
}

/**
 * A row's toggle that never changes with the selection, or every memoized row
 * would re-render on every tick.
 */
export function useRowToggle(selected: ReadonlySet<string>, onChange: (next: Set<string>) => void) {
  const latest = useRef({ selected, onChange });
  useLayoutEffect(() => {
    latest.current = { selected, onChange };
  });
  return useCallback((id: string) => {
    latest.current.onChange(toggled(latest.current.selected, id));
  }, []);
}

/**
 * The cells after a row's checkbox, place and medal. In a list 28rem wide or
 * more the two numbers, and the trailing column, are columns of their own; in
 * a narrower one (a phone, or the column beside the contest's sections on a
 * small laptop) the numbers share the login's line and the trailing column
 * the name's, so nothing scrolls sideways. The list's own width decides, not
 * the viewport's.
 */
function whoGrid(trailing: boolean): string {
  return cn(
    "grid min-w-0 flex-1 items-center gap-x-3 @max-md:grid-cols-[minmax(0,1fr)_auto]",
    trailing ? "grid-cols-[minmax(0,1fr)_3.5rem_4.5rem_8rem]" : "grid-cols-[minmax(0,1fr)_3.5rem_4.5rem]",
  );
}
const PLACE = "w-12 shrink-0 @max-md:w-7";
const MEDAL = "w-7 shrink-0";
const NUMBERS =
  "contents @max-md:col-start-2 @max-md:row-start-2 @max-md:flex @max-md:items-baseline @max-md:justify-end @max-md:gap-1.5";
const SOLVED = "col-start-2 row-span-2 row-start-1 text-right";
const SCORE = "col-start-3 row-span-2 row-start-1 text-right";
// The cell spans the row's two lines, so what does not fit its track wraps
// onto the second: an 8rem track cannot hold every locale's longest content.
const TRAILING =
  "col-start-4 row-span-2 row-start-1 flex flex-wrap items-baseline justify-end gap-x-1.5 @max-md:col-start-2 @max-md:row-span-1";

/**
 * The list a results screen ticks rows in, the export's and the rejudge's:
 * the column names, then the rows, or a sentence when there are none or the
 * search shows none. `lead` stands where a row's checkbox does;
 * `trailingHead` names the trailing column, which exists only when named.
 */
export function ResultsList({
  rows,
  visible,
  lead,
  trailingHead,
  icpc,
  prizes,
  dict,
  children,
}: {
  rows: readonly ResultsRow[];
  visible: readonly ResultsRow[];
  lead: ReactNode;
  trailingHead?: string;
  icpc: boolean;
  prizes: boolean;
  dict: ResultsDict;
  children: ReactNode;
}) {
  const t = dict.leaderboard.export;
  const c = dict.leaderboard.columns;
  if (rows.length === 0) return <p className="text-body text-ink-2">{t.empty}</p>;

  return (
    <div className="flex flex-col">
      <div className="flex items-center gap-3 border-b border-line-2 py-2 @max-md:gap-2">
        {lead}
        {/* A reader hears each number's name from the row itself. */}
        <span aria-hidden className="flex min-w-0 flex-1 items-center gap-3 font-mono text-label text-ink-3 uppercase @max-md:gap-2">
          <span className={cn(PLACE, "truncate @max-md:invisible")}>{c.place}</span>
          {prizes ? <span className={MEDAL} /> : null}
          <span className={whoGrid(trailingHead !== undefined)}>
            <span className="col-start-1 row-start-1 truncate">{c.participant}</span>
            {/* Without a trailing column the narrow heads stay on one line, the numbers beside the name. */}
            <span className={cn(NUMBERS, trailingHead === undefined && "@max-md:row-start-1")}>
              <span className={cn(SOLVED, "truncate")}>{c.solved}</span>
              <span className="@md:hidden">·</span>
              <span className={cn(SCORE, "truncate")}>{icpc ? c.penalty : c.points}</span>
            </span>
            {trailingHead !== undefined ? <span className={cn(TRAILING, "truncate")}>{trailingHead}</span> : null}
          </span>
        </span>
      </div>
      {visible.length === 0 ? <p className="py-3 text-small text-ink-3">{t.noMatch}</p> : <ul>{children}</ul>}
    </div>
  );
}

export const ResultsListRow = memo(function ResultsListRow({
  row,
  checked,
  onToggle,
  icpc,
  prizes,
  withTrailing = false,
  trailing,
  checkboxClassName,
  dict,
}: {
  row: ResultsRow;
  checked: boolean;
  onToggle(id: string): void;
  icpc: boolean;
  prizes: boolean;
  /** Whether the list has a trailing column; `trailing` is this row's cell in it, empty when absent. */
  withTrailing?: boolean;
  trailing?: ReactNode;
  checkboxClassName?: string;
  dict: ResultsDict;
}) {
  const l = dict.leaderboard;
  const score = icpc ? row.penalty : row.points;
  const nameId = useId();

  return (
    // Off screen, a row costs no layout: two thousand of them stay cheap.
    <li className="border-b border-line [contain-intrinsic-size:auto_4.3125rem] [content-visibility:auto]">
      <label
        className={cn(
          "flex cursor-pointer items-center gap-3 py-2 @max-md:gap-2",
          row.disqualified && "text-ink-3",
        )}
      >
        <Checkbox
          checked={checked}
          onCheckedChange={() => onToggle(row.id)}
          aria-labelledby={nameId}
          className={checkboxClassName}
        />
        <span className={PLACE}>
          <PlaceBadge place={row.disqualified ? null : row.place} unplaced={l.unplaced} />
        </span>
        {prizes ? (
          <span className={MEDAL}>
            <PrizeBadge prize={row.prize} names={l.prizes} compact />
          </span>
        ) : null}
        <span className={whoGrid(withTrailing)}>
          <span
            className={cn(
              "col-start-1 row-start-1 flex min-w-0 items-center gap-2",
              !withTrailing && "@max-md:col-span-2",
            )}
          >
            <span
              id={nameId}
              className={cn(
                "min-w-0 truncate text-body",
                row.deleted ? "text-ink-3 italic" : row.disqualified ? "text-ink-3" : "text-ink",
              )}
            >
              {rowName(row, l)}
            </span>
            {row.disqualified ? (
              <Tag tone="bad" className="shrink-0">
                {l.staff.disqualified}
              </Tag>
            ) : null}
          </span>
          <span className="col-start-1 row-start-2 min-w-0 truncate font-mono text-data text-ink-3">{row.login}</span>
          <span className={NUMBERS}>
            <span className={cn(SOLVED, "font-mono text-data tabular-nums")}>
              <span className="sr-only">{l.columns.solved} </span>
              <span>{row.solved}</span>
            </span>
            <span aria-hidden className="font-mono text-data text-ink-3 @md:hidden">
              ·
            </span>
            <span className={cn(SCORE, "font-mono text-data tabular-nums")}>
              <span className="sr-only">{icpc ? l.columns.penalty : l.columns.points} </span>
              <span>{score ?? "—"}</span>
            </span>
          </span>
          {withTrailing ? (
            <span data-testid="trailing" className={cn(TRAILING, "font-mono text-data tabular-nums")}>
              {trailing}
            </span>
          ) : null}
        </span>
      </label>
    </li>
  );
});
