import { beforeEach, describe, expect, test, vi } from "vitest";

const { revalidatePath, serverRequest } = vi.hoisted(() => ({
  revalidatePath: vi.fn(),
  serverRequest: vi.fn(),
}));
vi.mock("next/cache", () => ({ revalidatePath }));
vi.mock("@/lib/api/server", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/server")>()),
  serverRequest,
}));

import { ApiError } from "@/lib/api/client";

import { rejudgeAction } from "./actions";
import { CONTEST, QUESTION_1, REGISTRATION, wirePlan } from "./test-fixtures";

function form(fields: [string, string][]): FormData {
  const data = new FormData();
  for (const [key, value] of fields) data.append(key, value);
  return data;
}

const previewing = (...more: [string, string][]) =>
  form([["contestId", CONTEST], ["intent", "preview"], ["registrations", "all"], ["questions", QUESTION_1], ...more]);

const applying = (...more: [string, string][]) =>
  form([
    ["contestId", CONTEST],
    ["intent", "apply"],
    ["registrations", REGISTRATION],
    ["questions", "all"],
    ["expectedVersion", "7"],
    ["planDigest", "9f2c"],
    ...more,
  ]);

beforeEach(() => {
  serverRequest.mockReset();
  revalidatePath.mockReset();
});

describe("a preview", () => {
  test("sends the scope as the API takes it, and shows the plan with the scope it is of", async () => {
    serverRequest.mockResolvedValueOnce(wirePlan());

    const state = await rejudgeAction({}, previewing());

    expect(serverRequest).toHaveBeenCalledWith(`/contests/${CONTEST}/rejudge/preview`, {
      method: "POST",
      body: { registrations: "all", questions: [QUESTION_1] },
    });
    expect(state).toMatchObject({ ok: true, scope: { registrations: "all", questions: [QUESTION_1] } });
    expect(state.plan?.planDigest).toBe("9f2c");
    expect(state.applied).toBeUndefined();
    // It writes nothing, so nothing is read again.
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  test("answers a refusal with its code", async () => {
    serverRequest.mockRejectedValueOnce(new ApiError("rejudge_busy", 503, "busy"));

    expect(await rejudgeAction({}, previewing())).toEqual({ code: "rejudge_busy" });
  });
});

describe("an apply", () => {
  test("sends what the preview answered and the confirmation, then reads the contest again", async () => {
    serverRequest.mockResolvedValueOnce(wirePlan());

    const state = await rejudgeAction({}, applying(["confirmLosses", "true"]));

    expect(serverRequest).toHaveBeenCalledWith(`/contests/${CONTEST}/rejudge`, {
      method: "POST",
      body: {
        registrations: [REGISTRATION],
        questions: "all",
        expected_version: 7,
        plan_digest: "9f2c",
        confirm_losses: true,
      },
    });
    expect(state).toMatchObject({ ok: true, applied: true });
    expect(revalidatePath).toHaveBeenCalledWith(`/contests/${CONTEST}`, "layout");
  });

  test("confirms no losses unless the box was ticked", async () => {
    serverRequest.mockResolvedValueOnce(wirePlan());

    await rejudgeAction({}, applying());

    expect(serverRequest.mock.calls[0][1].body.confirm_losses).toBe(false);
  });

  test("refused because the plan changed, shows the plan as it is now", async () => {
    serverRequest.mockRejectedValueOnce(
      new ApiError("rejudge_plan_changed", 409, "changed", undefined, undefined, undefined, undefined, {
        preview: wirePlan({ plan_digest: "77aa", losers: 2 }),
      }),
    );

    const state = await rejudgeAction({}, applying());

    expect(state).toMatchObject({
      code: "rejudge_plan_changed",
      scope: { registrations: [REGISTRATION], questions: "all" },
    });
    expect(state.plan).toMatchObject({ planDigest: "77aa", losers: 2 });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  test("refused otherwise, carries the code alone", async () => {
    serverRequest.mockRejectedValueOnce(new ApiError("contest_changed", 409, "changed"));

    expect(await rejudgeAction({}, applying())).toEqual({ code: "contest_changed" });
  });

  test("sends nothing without the preview's version and digest", async () => {
    const bare = form([
      ["contestId", CONTEST],
      ["intent", "apply"],
      ["registrations", "all"],
      ["questions", "all"],
    ]);

    expect(await rejudgeAction({}, bare)).toEqual({ code: "invalid_request" });
    expect(serverRequest).not.toHaveBeenCalled();
  });
});

describe("what never reaches the API", () => {
  test.each<[string, FormData, string]>([
    ["a contest that is not an id", form([["contestId", "../auth/logout"], ["intent", "preview"], ["registrations", "all"], ["questions", "all"]]), "invalid_contest_id"],
    ["a participant that is not an id", form([["contestId", CONTEST], ["intent", "preview"], ["registrations", "x"], ["questions", "all"]]), "invalid_request"],
    ["an axis that names nothing", form([["contestId", CONTEST], ["intent", "preview"], ["registrations", "all"]]), "invalid_request"],
    ["an intent of neither kind", form([["contestId", CONTEST], ["intent", "drop"], ["registrations", "all"], ["questions", "all"]]), "invalid_request"],
  ])("%s", async (_name, data, code) => {
    expect(await rejudgeAction({}, data)).toEqual({ code });
    expect(serverRequest).not.toHaveBeenCalled();
  });
});
