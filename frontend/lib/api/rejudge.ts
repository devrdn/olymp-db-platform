/** The wire shape of a rejudge's plan: what a preview shows and an apply wrote. */

import { z } from "zod";

const changeSchema = z
  .object({
    registration_id: z.string(),
    participant_name: z.string(),
    question_id: z.string(),
    correct_before: z.boolean(),
    correct_after: z.boolean(),
    points_before: z.number(),
    points_after: z.number(),
    total_before: z.number(),
    total_after: z.number(),
  })
  .transform((raw) => ({
    registrationId: raw.registration_id,
    participantName: raw.participant_name,
    questionId: raw.question_id,
    correctBefore: raw.correct_before,
    correctAfter: raw.correct_after,
    /** The pair's own points; the totals are the participant's, bonus credit included. */
    pointsBefore: raw.points_before,
    pointsAfter: raw.points_after,
    totalBefore: raw.total_before,
    totalAfter: raw.total_after,
  }));

export type RejudgeChange = z.infer<typeof changeSchema>;

export const rejudgePlanSchema = z
  .object({
    contest_version: z.number(),
    plan_digest: z.string(),
    pairs_examined: z.number(),
    pairs_changed: z.number(),
    gainers: z.number(),
    losers: z.number(),
    gaining_participants: z.number(),
    losing_participants: z.number(),
    reopened: z.number(),
    net_points: z.number(),
    changes: z.array(changeSchema),
    changes_truncated: z.boolean(),
  })
  .transform((raw) => ({
    /** What an apply sends back as `expected_version`. */
    contestVersion: raw.contest_version,
    planDigest: raw.plan_digest,
    pairsExamined: raw.pairs_examined,
    /** Every changed pair, listed or not. */
    pairsChanged: raw.pairs_changed,
    /** Changed pairs that gain and that lose; the rest of the changes do neither. */
    gainers: raw.gainers,
    losers: raw.losers,
    /** Participants with a gaining pair and with a losing one; one with both is in both. */
    gainingParticipants: raw.gaining_participants,
    losingParticipants: raw.losing_participants,
    reopened: raw.reopened,
    netPoints: raw.net_points,
    /**
     * The first changes, at most `MaxRejudgeChangesShown`: the losers first,
     * then the gainers, then the pairs that do neither, so the counts split
     * the list where the API ranked it.
     */
    changes: raw.changes,
    changesTruncated: raw.changes_truncated,
  }));

export type RejudgePlan = z.infer<typeof rejudgePlanSchema>;

/**
 * The plan as it is now, carried by an apply refused as
 * `rejudge_plan_changed` under `preview`; undefined when the refusal carries
 * none this build can read.
 */
export function changedPlanOf(data: Record<string, unknown> | undefined): RejudgePlan | undefined {
  const plan = rejudgePlanSchema.safeParse(data?.preview);
  return plan.success ? plan.data : undefined;
}
