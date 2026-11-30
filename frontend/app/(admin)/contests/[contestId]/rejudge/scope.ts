import { isId } from "@/lib/api/ids";
import type { ResultsRow } from "@/lib/api/results";

import { selectedInOrder } from "../results-selection";

/** What one axis of a rejudge covers, as both rejudge routes take it: every one, or the ones named. */
export type RejudgeAxis = "all" | readonly string[];

/** Whose answers to which questions a rejudge grades again. */
export type RejudgeScope = { registrations: RejudgeAxis; questions: RejudgeAxis };

const ALL = "all";

/** The scope as the form's hidden fields: each axis the one word "all", or one value per id. */
export function scopeFields(scope: RejudgeScope): { registrations: readonly string[]; questions: readonly string[] } {
  return { registrations: valuesOf(scope.registrations), questions: valuesOf(scope.questions) };
}

/**
 * The scope a form sent, or undefined when an axis names nothing or names
 * something other than an identifier: every value is a visitor's.
 */
export function scopeFromForm(form: FormData): RejudgeScope | undefined {
  const registrations = axisOf(form.getAll("registrations"));
  const questions = axisOf(form.getAll("questions"));
  return registrations && questions ? { registrations, questions } : undefined;
}

/**
 * The registrations axis for the ticked rows. Every row ticked is "all", not the list of ids, so a
 * registration that arrives after the table loaded is covered too; otherwise the ticked ids that
 * are listed, in row order.
 */
export function registrationsAxis(selected: ReadonlySet<string>, rows: readonly ResultsRow[]): RejudgeAxis {
  const ticked = selectedInOrder(selected, rows);
  return rows.length > 0 && ticked.length === rows.length ? ALL : ticked;
}

/** Whether two scopes cover the same answers, whatever order each list was chosen in. */
export function sameScope(a: RejudgeScope, b: RejudgeScope): boolean {
  return sameAxis(a.registrations, b.registrations) && sameAxis(a.questions, b.questions);
}

function valuesOf(axis: RejudgeAxis): readonly string[] {
  return axis === ALL ? [ALL] : axis;
}

function axisOf(values: FormDataEntryValue[]): RejudgeAxis | undefined {
  if (values.length === 1 && values[0] === ALL) return ALL;
  if (values.length === 0 || !values.every(isId)) return undefined;
  return values;
}

function sameAxis(a: RejudgeAxis, b: RejudgeAxis): boolean {
  if (a === ALL || b === ALL) return a === b;
  const named = new Set(a);
  return named.size === new Set(b).size && b.every((id) => named.has(id));
}
