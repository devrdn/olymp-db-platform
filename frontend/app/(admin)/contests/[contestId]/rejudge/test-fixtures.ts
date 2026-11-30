import { rejudgePlanSchema, type RejudgePlan } from "@/lib/api/rejudge";

export const CONTEST = "f767af3b-f135-40d2-a3a6-82d368de1004";
export const REGISTRATION = "11111111-1111-1111-1111-111111111111";
export const QUESTION_1 = "22222222-2222-2222-2222-222222222222";
export const QUESTION_2 = "33333333-3333-3333-3333-333333333333";

type WireChange = {
  registration_id: string;
  participant_name: string;
  question_id: string;
  correct_before: boolean;
  correct_after: boolean;
  points_before: number;
  points_after: number;
  total_before: number;
  total_after: number;
};

/** A changed pair as the API writes it. */
export function wireChange(
  name: string,
  before: number,
  after: number,
  question = QUESTION_1,
  registration = REGISTRATION,
): WireChange {
  return {
    registration_id: registration,
    participant_name: name,
    question_id: question,
    correct_before: before > 0,
    correct_after: after > 0,
    points_before: before,
    points_after: after,
    total_before: 100 + before,
    total_after: 100 + after,
  };
}

/** A plan as the API writes it: one participant losing, one gaining, losers first. */
export function wirePlan(overrides: Record<string, unknown> = {}) {
  return {
    contest_version: 7,
    plan_digest: "9f2c",
    pairs_examined: 40,
    pairs_changed: 2,
    gainers: 1,
    losers: 1,
    gaining_participants: 1,
    losing_participants: 1,
    reopened: 1,
    net_points: -20,
    changes: [wireChange("Ion Popescu", 80, 0), wireChange("Ana Rusu", 0, 60, QUESTION_2)],
    changes_truncated: false,
    ...overrides,
  };
}

/** The same plan as the screen reads it. */
export function plan(overrides: Record<string, unknown> = {}): RejudgePlan {
  return rejudgePlanSchema.parse(wirePlan(overrides));
}
