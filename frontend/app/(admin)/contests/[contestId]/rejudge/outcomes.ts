import type { RejudgePlan } from "@/lib/api/rejudge";

export type RowMark = "loses" | "gains" | "changes";

export type RowOutcome = { mark: RowMark; totalBefore: number; totalAfter: number };

/**
 * What a plan does to each registration it lists. A change's slice follows from its index (the
 * order `lib/api/rejudge.ts` documents: losers, gainers, then the rest), and a participant who
 * loses anywhere loses. A registration the cut-off list does not reach is absent, not unchanged:
 * the plan does not say.
 */
export function rowOutcomes(plan: RejudgePlan): ReadonlyMap<string, RowOutcome> {
  const outcomes = new Map<string, RowOutcome>();
  plan.changes.forEach((change, index) => {
    const mark: RowMark = index < plan.losers ? "loses" : index < plan.losers + plan.gainers ? "gains" : "changes";
    const known = outcomes.get(change.registrationId);
    if (known === undefined) {
      outcomes.set(change.registrationId, { mark, totalBefore: change.totalBefore, totalAfter: change.totalAfter });
    } else if (mark === "loses") {
      known.mark = mark;
    } else if (mark === "gains" && known.mark === "changes") {
      known.mark = mark;
    }
  });
  return outcomes;
}

/** The move from one total to another with its sign (a true minus for a fall), empty when it did not move. */
export function signedDelta(before: number, after: number): string {
  const delta = after - before;
  if (delta === 0) return "";
  return delta > 0 ? `+${delta}` : `−${-delta}`;
}
