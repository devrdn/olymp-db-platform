import { readFileSync } from "node:fs";

import { describe, expect, test } from "vitest";

import { getDictionary } from "@/lib/i18n/dictionary";

import { NAMED_CODES, isClosed, isReadRateLimit, refusalKind, showsReference } from "./refusals";

/** The codes the API declares, read from the contract it generates. */
function contractCodes(): Set<string> {
  const path = "../docs/api/error-codes.json";
  let contract: { codes?: { code: string }[] };
  try {
    contract = JSON.parse(readFileSync(path, "utf8"));
  } catch (cause) {
    throw new Error(`Cannot read ${path}. Regenerate it with \`make api-contract\`.`, { cause });
  }
  return new Set((contract.codes ?? []).map((entry) => entry.code));
}

describe("refusalKind", () => {
  test.each([
    ["contest_finished", "closed"],
    ["contest_ended", "closed"],
    ["deadline_passed", "closed"],
    ["contest_not_running", "dormant"],
    ["not_a_participant", "excluded"],
    ["address_not_allowed", "elsewhere"],
    ["query_too_often", "passing"],
    ["play_read_too_often", "passing"],
    ["query_busy", "passing"],
    ["query_already_running", "passing"],
    ["no_game_yet", "passing"],
    ["answer_too_often", "passing"],
    ["registration_busy", "passing"],
    ["reset_too_often", "passing"],
    ["internal_error", "fault"],
    ["query_service_down", "fault"],
    ["game_cluster_full", "fault"],
    ["unreachable", "fault"],
    ["query_database_error", "refused"],
    ["answer_too_long", "refused"],
  ])("%s is %s", (code, kind) => {
    expect(refusalKind(code)).toBe(kind);
  });

  // Most codes: the dictionary's sentence says what to change.
  test("any code it does not name is an ordinary refusal", () => {
    expect(refusalKind("something_new")).toBe("refused");
  });

  // A renamed or removed server code would otherwise silently stop being
  // recognised.
  test("every code it names is one the API declares, or the one the client invents", () => {
    const declared = contractCodes();
    const unknown = NAMED_CODES.filter(
      (code) => code !== "unreachable" && !declared.has(code),
    );
    expect(unknown).toEqual([]);
  });
});

describe("isReadRateLimit", () => {
  test("is true for the read budget", () => {
    expect(isReadRateLimit("play_read_too_often")).toBe(true);
  });

  // The console's budget is not spent by a read, so it never takes the screen.
  test("is false for every other self-lifting refusal, the query budget's included", () => {
    expect(isReadRateLimit("query_too_often")).toBe(false);
    expect(isReadRateLimit("answer_too_often")).toBe(false);
    expect(isReadRateLimit("reset_too_often")).toBe(false);
    expect(isReadRateLimit("query_busy")).toBe(false);
  });
});

describe("isClosed", () => {
  test("is true only for the contest being over for this participant", () => {
    expect(isClosed("contest_finished")).toBe(true);
    expect(isClosed("contest_ended")).toBe(true);
    expect(isClosed("deadline_passed")).toBe(true);
    // Not open now is not over: a contest taken back to draft may be
    // published again.
    expect(isClosed("contest_not_running")).toBe(false);
    expect(isClosed("not_a_participant")).toBe(false);
    expect(isClosed("query_too_often")).toBe(false);
  });
});

describe("showsReference", () => {
  test("only a fault, or a code this build has no sentence for, carries a reference", async () => {
    const { errors } = await getDictionary("en");
    expect(showsReference("internal_error", errors)).toBe(true);
    expect(showsReference("answer_too_long", errors)).toBe(false);
    expect(showsReference("query_too_often", errors)).toBe(false);
    expect(showsReference("something_new", errors)).toBe(true);
    // A key every object has is still not a dictionary sentence.
    expect(showsReference("constructor", errors)).toBe(true);
  });
});
