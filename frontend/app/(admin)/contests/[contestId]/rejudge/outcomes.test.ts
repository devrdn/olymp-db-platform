import { describe, expect, test } from "vitest";

import { rowOutcomes, signedDelta } from "./outcomes";
import { plan, QUESTION_2, REGISTRATION, wireChange } from "./test-fixtures";

const OTHER = "55555555-5555-5555-5555-555555555555";

describe("rowOutcomes", () => {
  test("a participant with a losing pair loses, even when another pair gains", () => {
    const outcomes = rowOutcomes(
      plan({ losers: 1, gainers: 1, changes: [wireChange("Ion", 80, 0), wireChange("Ion", 0, 60, QUESTION_2)] }),
    );
    expect(outcomes.get(REGISTRATION)?.mark).toBe("loses");
  });

  test("a participant with only gaining pairs gains", () => {
    const outcomes = rowOutcomes(plan({ losers: 0, gainers: 1, changes: [wireChange("Ana", 0, 60)] }));
    expect(outcomes.get(REGISTRATION)?.mark).toBe("gains");
  });

  test("a participant in neither slice only changes", () => {
    const outcomes = rowOutcomes(plan({ losers: 0, gainers: 0, changes: [wireChange("Ana", 10, 10)] }));
    expect(outcomes.get(REGISTRATION)?.mark).toBe("changes");
  });

  test("the totals are the participant's, from any listed pair", () => {
    const outcomes = rowOutcomes(plan({ losers: 0, gainers: 1, changes: [wireChange("Ana", 0, 60)] }));
    expect(outcomes.get(REGISTRATION)).toMatchObject({ totalBefore: 100, totalAfter: 160 });
  });

  test("a registration the list does not reach has no outcome", () => {
    const outcomes = rowOutcomes(plan({ changes_truncated: true }));
    expect(outcomes.has(OTHER)).toBe(false);
  });
});

describe("signedDelta", () => {
  test("writes a fall with a true minus, a rise with a plus and no change as nothing", () => {
    expect(signedDelta(42, 38)).toBe("−4");
    expect(signedDelta(38, 42)).toBe("+4");
    expect(signedDelta(5, 5)).toBe("");
  });
});
