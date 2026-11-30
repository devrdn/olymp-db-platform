import { describe, expect, test } from "vitest";

import { changedPlanOf, rejudgePlanSchema } from "./rejudge";

const REG = "11111111-1111-1111-1111-111111111111";
const QUESTION = "22222222-2222-2222-2222-222222222222";

/** A plan as `toRejudgePlanResponse` writes it. */
const wirePlan = {
  contest_version: 7,
  plan_digest: "9f2c",
  pairs_examined: 40,
  pairs_changed: 3,
  gainers: 1,
  losers: 1,
  gaining_participants: 1,
  losing_participants: 1,
  reopened: 1,
  net_points: -20,
  changes: [
    {
      registration_id: REG,
      participant_name: "Ion Popescu",
      question_id: QUESTION,
      correct_before: true,
      correct_after: false,
      points_before: 80,
      points_after: 0,
      total_before: 240,
      total_after: 160,
    },
  ],
  changes_truncated: false,
};

describe("rejudgePlanSchema", () => {
  test("reads a plan in the screen's names", () => {
    const plan = rejudgePlanSchema.parse(wirePlan);

    expect(plan).toMatchObject({
      contestVersion: 7,
      planDigest: "9f2c",
      pairsExamined: 40,
      pairsChanged: 3,
      gainers: 1,
      losers: 1,
      gainingParticipants: 1,
      losingParticipants: 1,
      reopened: 1,
      netPoints: -20,
      changesTruncated: false,
    });
    expect(plan.changes[0]).toEqual({
      registrationId: REG,
      participantName: "Ion Popescu",
      questionId: QUESTION,
      correctBefore: true,
      correctAfter: false,
      pointsBefore: 80,
      pointsAfter: 0,
      totalBefore: 240,
      totalAfter: 160,
    });
  });
});

describe("changedPlanOf", () => {
  test("reads the plan a changed apply was refused with", () => {
    expect(changedPlanOf({ preview: wirePlan })?.planDigest).toBe("9f2c");
  });

  test("is undefined for a refusal that carries no plan, or one it cannot read", () => {
    expect(changedPlanOf(undefined)).toBeUndefined();
    expect(changedPlanOf({ preview: { plan_digest: 4 } })).toBeUndefined();
  });
});
