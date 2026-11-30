import { describe, expect, test } from "vitest";

import { sameScope, scopeFields, scopeFromForm, type RejudgeScope } from "./scope";

const A = "11111111-1111-1111-1111-111111111111";
const B = "22222222-2222-2222-2222-222222222222";

function sent(scope: RejudgeScope): FormData {
  const form = new FormData();
  for (const [name, values] of Object.entries(scopeFields(scope))) {
    for (const value of values) form.append(name, value);
  }
  return form;
}

describe("a scope through the form", () => {
  test.each<RejudgeScope>([
    { registrations: "all", questions: "all" },
    { registrations: [A, B], questions: "all" },
    { registrations: "all", questions: [B] },
  ])("arrives as it was sent: %j", (scope) => {
    expect(scopeFromForm(sent(scope))).toEqual(scope);
  });

  test("is refused when an axis names nobody, or names something other than an id", () => {
    expect(scopeFromForm(sent({ registrations: [], questions: "all" }))).toBeUndefined();
    expect(scopeFromForm(sent({ registrations: "all", questions: [A, "../logout"] }))).toBeUndefined();
    // "all" beside an id is neither.
    expect(scopeFromForm(sent({ registrations: ["all", A], questions: "all" }))).toBeUndefined();
  });
});

describe("sameScope", () => {
  test("compares what each axis names, whatever the order it was chosen in", () => {
    expect(sameScope({ registrations: [A, B], questions: "all" }, { registrations: [B, A], questions: "all" })).toBe(true);
    expect(sameScope({ registrations: [A], questions: "all" }, { registrations: [A, B], questions: "all" })).toBe(false);
    expect(sameScope({ registrations: "all", questions: [A] }, { registrations: "all", questions: "all" })).toBe(false);
  });
});
