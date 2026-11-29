import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

import type { ContestStatus } from "@/lib/api/contests";
import { getDictionary } from "@/lib/i18n/dictionary";

// A Server Component: the API is faked, and the contest's wire format is
// `contests.test.ts`'s business.
const { serverRequest } = vi.hoisted(() => ({ serverRequest: vi.fn() }));
vi.mock("@/lib/api/server", () => ({ serverRequest }));
vi.mock("@/lib/api/contests", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/contests")>()),
  contestSchema: { parse: (payload: unknown) => payload },
}));
vi.mock("@/lib/i18n/server", async () => {
  const { getDictionary } = await import("@/lib/i18n/dictionary");
  return { activeLocale: async () => "en", activeDictionary: async () => getDictionary("en") };
});
// The list is a client component with its own tests.
vi.mock("./question-list", () => ({ QuestionList: () => null }));

import QuestionsPage from "./page";

const CONTEST = "f767af3b-f135-40d2-a3a6-82d368de1004";

beforeEach(() => {
  serverRequest.mockReset();
});

async function renderAt(status: ContestStatus) {
  serverRequest.mockImplementation(async (path: string) => {
    if (path === `/contests/${CONTEST}/questions`) return { items: [] };
    return { id: CONTEST, version: 1, status, languages: [], questionMode: "multi", scoring: "points" };
  });
  render(
    await QuestionsPage({
      params: Promise.resolve({ contestId: CONTEST }),
    } as unknown as PageProps<"/contests/[contestId]/questions">),
  );
}

describe("the question list after the start", () => {
  test.each(["running", "finished"] as const)(
    "on a %s contest says the reference answers can still be corrected",
    async (status) => {
      const t = (await getDictionary("en")).workspace.questions;
      await renderAt(status);

      expect(screen.getByText(t.frozenAnswersOpen)).toBeInTheDocument();
      expect(screen.queryByText(t.frozen)).toBeNull();
    },
  );

  test("on an archived contest says nothing can change", async () => {
    const t = (await getDictionary("en")).workspace.questions;
    await renderAt("archived");

    expect(screen.getByText(t.frozen)).toBeInTheDocument();
    expect(screen.queryByText(t.frozenAnswersOpen)).toBeNull();
  });

  test("says neither before the start", async () => {
    const t = (await getDictionary("en")).workspace.questions;
    await renderAt("published");

    expect(screen.queryByText(t.frozen)).toBeNull();
    expect(screen.queryByText(t.frozenAnswersOpen)).toBeNull();
  });
});
