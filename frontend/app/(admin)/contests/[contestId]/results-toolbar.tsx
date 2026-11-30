"use client";

import { type KeyboardEvent, type ReactNode, useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { ResultsRow } from "@/lib/api/results";
import type { Dictionary } from "@/lib/i18n/dictionary";
import { fill } from "@/lib/i18n/fill";

import { parsePlace, rangeSelection } from "./results-selection";

/** A button that replaces the ticks with the rows it picks. */
export type QuickPick = { label: string; pick(rows: readonly ResultsRow[]): Set<string> };

/**
 * The controls above a results list: how many are ticked, a place range, the
 * quick picks the screen offers and the search. The search text is the
 * caller's, since the caller filters its rows by it.
 */
export function ResultsToolbar({
  rows,
  selected,
  onChange,
  picks,
  query,
  onQueryChange,
  heading,
  note,
  dict,
}: {
  rows: readonly ResultsRow[];
  selected: ReadonlySet<string>;
  onChange(next: Set<string>): void;
  picks: readonly QuickPick[];
  query: string;
  onQueryChange(query: string): void;
  heading?: string;
  /** Said under the counter, and announced with it. */
  note?: ReactNode;
  dict: Dictionary;
}) {
  const t = dict.leaderboard.export;
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const ids = useId();

  const rangeTyped = (from.trim() === "" || parsePlace(from) !== null) && (to.trim() === "" || parsePlace(to) !== null);
  function tickRange() {
    if (rangeTyped) onChange(rangeSelection(rows, parsePlace(from), parsePlace(to)));
  }

  return (
    <>
      <div className="flex flex-col gap-1" aria-live="polite">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          {heading ? <h3 className="font-mono text-label text-ink-3 uppercase">{heading}</h3> : null}
          <p className="font-mono text-data text-ink-3">
            {fill(t.ticked, { selected: selected.size, total: rows.length })}
          </p>
        </div>
        {note ? <p className="max-w-body text-small text-ink-2">{note}</p> : null}
      </div>

      <div className="flex flex-wrap items-center gap-2 text-small text-ink-2">
        <label htmlFor={`${ids}-from`}>{t.from}</label>
        <Input
          id={`${ids}-from`}
          inputMode="numeric"
          autoComplete="off"
          value={from}
          onChange={(event) => setFrom(event.target.value)}
          onKeyDown={onEnter(tickRange)}
          className="h-7 w-14 px-2 font-mono text-data"
        />
        <label htmlFor={`${ids}-to`}>{t.to}</label>
        <Input
          id={`${ids}-to`}
          inputMode="numeric"
          autoComplete="off"
          value={to}
          onChange={(event) => setTo(event.target.value)}
          onKeyDown={onEnter(tickRange)}
          className="h-7 w-14 px-2 font-mono text-data"
        />
        <Button type="button" variant="secondary" size="sm" disabled={!rangeTyped} onClick={tickRange}>
          {t.tick}
        </Button>
        <span aria-hidden className="mx-1 h-5 w-px bg-line-2" />
        {picks.map((quick) => (
          <Button key={quick.label} type="button" variant="quiet" size="sm" onClick={() => onChange(quick.pick(rows))}>
            {quick.label}
          </Button>
        ))}
      </div>

      <Input
        type="search"
        aria-label={t.search}
        placeholder={t.search}
        autoComplete="off"
        value={query}
        onChange={(event) => onQueryChange(event.target.value)}
        onKeyDown={onEnter()}
      />
    </>
  );
}

/** Enter in a field runs its own step, if any, and never submits a form the list sits in. */
function onEnter(run?: () => void) {
  return (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    run?.();
  };
}
