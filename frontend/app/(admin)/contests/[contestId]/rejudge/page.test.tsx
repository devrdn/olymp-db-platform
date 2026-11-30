import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

import type { ContestStatus } from "@/lib/api/contests";
import { getDictionary } from "@/lib/i18n/dictionary";

// A Server Component: the API is faked, and the contest's wire format is
// `contests.test.ts`'s business.
const { serverRequest } = vi.hoisted(() => ({ serverRequest: vi.fn() }));
vi.mock("@/lib/api/server", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/server")>()),
  serverRequest,
}));
vi.mock("@/lib/api/contests", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/contests")>()),
  contestSchema: { parse: (payload: unknown) => payload },
}));
vi.mock("@/lib/i18n/server", async () => {
  const { getDictionary } = await import("@/lib/i18n/dictionary");
  return { activeLocale: async () => "en", activeDictionary: async () => getDictionary("en") };
});
// The form is a client component with its own tests; this one records what it is handed.
const { RejudgeForm } = vi.hoisted(() => ({ RejudgeForm: vi.fn<(props: Record<string, unknown>) => null>(() => null) }));
vi.mock("./rejudge-form", () => ({ RejudgeForm }));

import { ApiError } from "@/lib/api/client";

import { wireResults, wireResultsRow } from "../results-test-fixtures";
import RejudgePage from "./page";
import { CONTEST, QUESTION_1, QUESTION_2, REGISTRATION } from "./test-fixtures";

const question = (id: string, ord: number) => ({
  id,
  ord,
  kind: "text",
  points: 10,
  penalty_pct: 0,
  is_visible: true,
  choice_ids: [],
  texts: {},
});

beforeEach(() => {
  serverRequest.mockReset();
  RejudgeForm.mockClear();
});

async function renderAt(
  status: ContestStatus,
  search: Record<string, string> = {},
  table: () => unknown = () => wireResults([wireResultsRow(REGISTRATION, "Ion Popescu", "ion")]),
) {
  serverRequest.mockImplementation(async (path: string) => {
    if (path === `/contests/${CONTEST}/questions`) return { items: [question(QUESTION_1, 1), question(QUESTION_2, 2)] };
    if (path === `/contests/${CONTEST}/results`) return table();
    return { id: CONTEST, version: 1, status, languages: [], questionMode: "multi", scoring: "points" };
  });
  render(
    await RejudgePage({
      params: Promise.resolve({ contestId: CONTEST }),
      searchParams: Promise.resolve(search),
    } as unknown as PageProps<"/contests/[contestId]/rejudge">),
  );
}

/** What the page handed the form. */
const handed = () => RejudgeForm.mock.calls.at(-1)![0];

describe("the rejudge screen", () => {
  test.each(["running", "finished"] as const)("on a %s contest offers the rejudge of every question", async (status) => {
    await renderAt(status);

    expect(handed()).toMatchObject({
      contestId: CONTEST,
      questions: [
        { id: QUESTION_1, ord: 1 },
        { id: QUESTION_2, ord: 2 },
      ],
      showPoints: true,
      initialQuestion: undefined,
      running: status === "running",
    });
  });

  test("hands the form the results table", async () => {
    await renderAt("running");

    expect(handed()).toMatchObject({ results: { kind: "ok", report: { rows: [{ id: REGISTRATION }] } } });
  });

  test("a refused table is handed as refused", async () => {
    await renderAt("finished", {}, () => {
      throw new ApiError("results_too_many_rows", 409, "too many");
    });

    expect(handed().results).toEqual({ kind: "refused", code: "results_too_many_rows" });
  });

  test("preselects the question the editor's link names", async () => {
    await renderAt("running", { question: QUESTION_2 });

    expect(handed().initialQuestion).toBe(QUESTION_2);
  });

  test("ignores a question that is not the contest's", async () => {
    await renderAt("running", { question: "77777777-7777-7777-7777-777777777777" });

    expect(handed().initialQuestion).toBeUndefined();
  });

  test.each(["draft", "published", "archived"] as const)("on a %s contest says why there is nothing to rejudge", async (status) => {
    const { errors } = await getDictionary("en");
    await renderAt(status);

    expect(screen.getByText(errors.rejudge_not_available)).toBeInTheDocument();
    expect(RejudgeForm).not.toHaveBeenCalled();
  });
});
