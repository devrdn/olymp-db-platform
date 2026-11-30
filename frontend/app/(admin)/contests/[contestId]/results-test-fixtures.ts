import type { Scoring } from "@/lib/api/contests";
import { resultsReportSchema, type ResultsReport } from "@/lib/api/results";

/** A registration's results row as the API writes it: unplaced, no prize, scoring points unless told otherwise. */
export function wireResultsRow(id: string, name: string, login: string, overrides: Record<string, unknown> = {}) {
  return {
    registration_id: id,
    place: null,
    prize: null,
    full_name: name,
    login,
    disqualified: false,
    solved: 0,
    penalty: null,
    points: 0,
    last_solved_at: null,
    bonus_credit: null,
    ...overrides,
  };
}

/** The contest's results as the API writes them, around the given wire rows. */
export function wireResults(rows: ReturnType<typeof wireResultsRow>[], scoring: Scoring = "points") {
  return {
    contest: {
      id: "f767af3b-f135-40d2-a3a6-82d368de1004",
      titles: { en: "Olympiad" },
      default_language: "en",
      status: "finished",
      scoring,
      icpc_penalty_min: 20,
      prize_places: { first: 1, second: 1, third: 1 },
    },
    status: "final",
    hidden_by_freeze: false,
    generated_at: "2026-11-30T10:00:00Z",
    registered: rows.length,
    detail: "summary",
    fields: ["full_name", "login"],
    bonus_credit: false,
    questions: [],
    rows,
    fingerprint: "0a1b2c3d",
  };
}

/** The same results as a results screen reads them. */
export function results(rows: ReturnType<typeof wireResultsRow>[], scoring: Scoring = "points"): ResultsReport {
  return resultsReportSchema.parse(wireResults(rows, scoring));
}
