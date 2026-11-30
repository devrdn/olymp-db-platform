import { describe, expect, test } from "vitest";

import {
  answersEditable,
  contentEditable,
  coverHref,
  hasEnded,
  isLiveActivity,
  prizePlacesEditable,
  rejudgeable,
  rejudgeHref,
  SCORINGS,
  settingsEditable,
  showsPoints,
} from "./contests-terms";
import { CONTEST_STATUSES } from "./contests";

describe("coverHref", () => {
  const contestId = "f767af3b-f135-40d2-a3a6-82d368de1004";
  const hash = "9f2c1ab4d5e6f70819a2b3c4d5e6f7081920a2b3c4d5e6f70819a2b3c4d5e6f7";

  test("carries the hash, so a replaced cover is a different address", () => {
    expect(coverHref(contestId, hash)).toBe(
      `/api/v1/public/contests/${contestId}/cover?size=800&v=${hash}`,
    );
  });

  test("asks for the card's rendition unless the caller wants the large one", () => {
    expect(coverHref(contestId, hash)).toContain("size=800");
    expect(coverHref(contestId, hash, 1600)).toContain("size=1600");
  });
});

describe("the status predicates", () => {
  // draft, published, running, finished, archived
  test.each([
    ["contentEditable", contentEditable, [true, true, false, false, false]],
    ["answersEditable", answersEditable, [true, true, true, true, false]],
    ["rejudgeable", rejudgeable, [false, false, true, true, false]],
    ["settingsEditable", settingsEditable, [true, true, true, false, false]],
    ["prizePlacesEditable", prizePlacesEditable, [true, true, true, true, false]],
    ["isLiveActivity", isLiveActivity, [false, true, true, false, false]],
    ["hasEnded", hasEnded, [false, false, false, true, true]],
  ] as const)("%s", (_name, predicate, expected) => {
    expect(CONTEST_STATUSES.map((status) => predicate(status))).toEqual(expected);
  });
});

describe("rejudgeHref", () => {
  const contestId = "f767af3b-f135-40d2-a3a6-82d368de1004";
  const questionId = "9f1a8c22-1b4e-4a77-9f0d-2c5b8e91a4d6";

  test("is the contest's rejudge screen, with a question preselected when one is named", () => {
    expect(rejudgeHref(contestId)).toBe(`/contests/${contestId}/rejudge`);
    expect(rejudgeHref(contestId, questionId)).toBe(`/contests/${contestId}/rejudge?question=${questionId}`);
  });
});

describe("showsPoints", () => {
  // points, winner, icpc: winner mode still awards points, ICPC keeps none.
  test("is true wherever the contest keeps points", () => {
    expect(SCORINGS.map((scoring) => showsPoints(scoring))).toEqual([true, true, false]);
  });
});
