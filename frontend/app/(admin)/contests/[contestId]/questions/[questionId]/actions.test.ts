import { beforeEach, describe, expect, test, vi } from "vitest";

// `vi.mock` factories are hoisted, so their mocks are built with `vi.hoisted`.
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

import { saveAnswersAction, saveQuestionAction } from "./actions";

const contestId = "11111111-1111-1111-1111-111111111111";
const questionId = "22222222-2222-2222-2222-222222222222";

function form(fields: [string, string][]): FormData {
  const data = new FormData();
  for (const [key, value] of fields) data.append(key, value);
  return data;
}

beforeEach(() => {
  serverRequest.mockReset();
  revalidatePath.mockReset();
});

/** What the editor rendered at contest version 7 submits for a plain question. */
function questionForm(): FormData {
  return form([
    ["contestId", contestId],
    ["questionId", questionId],
    ["expectedVersion", "7"],
    ["kind", "text"],
    ["points", "5"],
    ["body.en", "Who did it?"],
    ["answerValue", "the butler"],
    ["answerKind", "exact_ci"],
  ]);
}

describe("saveQuestionAction", () => {
  // A question moves the contest's version, and every form of the contest
  // sends the version back: the workspace must be read again.
  test("sends the version it was rendered at, then re-reads the contest's pages", async () => {
    serverRequest.mockResolvedValueOnce(undefined);

    expect(await saveQuestionAction({}, questionForm())).toEqual({ ok: true });

    expect(serverRequest).toHaveBeenCalledWith(
      `/contests/${contestId}/questions/${questionId}`,
      expect.objectContaining({ method: "PUT", body: expect.objectContaining({ expected_version: 7 }) }),
    );
    expect(revalidatePath).toHaveBeenCalledWith(`/contests/${contestId}`, "layout");
  });

  test("refuses a form with no version without asking the server", async () => {
    const data = questionForm();
    data.delete("expectedVersion");

    expect(await saveQuestionAction({}, data)).toEqual({ code: "invalid_request" });
    expect(serverRequest).not.toHaveBeenCalled();
  });

  test("hands back the server's refusal of a contest that moved since", async () => {
    serverRequest.mockRejectedValueOnce(new ApiError("contest_changed", 409, "changed"));

    expect(await saveQuestionAction({}, questionForm())).toEqual({ code: "contest_changed" });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  test("never sends a request for an identifier that would move the path", async () => {
    const state = await saveQuestionAction({}, form([["contestId", contestId], ["questionId", ".."]]));

    expect(state).toEqual({ code: "invalid_question_id" });
    expect(serverRequest).not.toHaveBeenCalled();
  });
});

/** What the editor of a running contest submits: the frozen fields are disabled, so only the answers and the hidden fields. */
function answersForm(): FormData {
  return form([
    ["contestId", contestId],
    ["questionId", questionId],
    ["expectedVersion", "7"],
    ["points", "5"],
    ["answerValue", "the butler"],
    ["answerKind", "exact_ci"],
    ["answerValue", ""],
    ["answerKind", "exact"],
  ]);
}

describe("saveAnswersAction", () => {
  test("sends the answers alone at the version it was rendered at, then re-reads the contest's pages", async () => {
    serverRequest.mockResolvedValueOnce({ choice_cap_exceeded: false });

    expect(await saveAnswersAction({}, answersForm())).toEqual({ ok: true, choiceCapExceeded: false });

    expect(serverRequest).toHaveBeenCalledWith(`/contests/${contestId}/questions/${questionId}/answers`, {
      method: "PUT",
      body: { answers: [{ match_kind: "exact_ci", value: "the butler" }], expected_version: 7 },
      onHeaders: expect.any(Function),
    });
    expect(revalidatePath).toHaveBeenCalledWith(`/contests/${contestId}`, "layout");
  });

  // The attempt limit is frozen after the start, so the API warns rather than refuses.
  test("hands on the warning that the attempt limit no longer stops anybody trying every option", async () => {
    serverRequest.mockResolvedValueOnce({ choice_cap_exceeded: true });

    expect(await saveAnswersAction({}, answersForm())).toEqual({ ok: true, choiceCapExceeded: true });
  });

  test("hands back the server's refusal", async () => {
    serverRequest.mockRejectedValueOnce(new ApiError("no_reference_answer", 422, "none left"));

    expect(await saveAnswersAction({}, answersForm())).toEqual({ code: "no_reference_answer" });
  });

  test("never sends a request for an identifier that would move the path", async () => {
    const data = answersForm();
    data.set("questionId", "../../status");

    expect(await saveAnswersAction({}, data)).toEqual({ code: "invalid_question_id" });
    expect(serverRequest).not.toHaveBeenCalled();
  });

  test("refuses a match it has no wording for without asking the server", async () => {
    const data = answersForm();
    data.set("answerKind", "vibes");

    expect(await saveAnswersAction({}, data)).toEqual({ code: "invalid_request" });
    expect(serverRequest).not.toHaveBeenCalled();
  });
});
