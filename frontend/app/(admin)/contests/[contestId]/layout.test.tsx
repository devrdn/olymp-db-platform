import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

import type { Contest } from "@/lib/api/contests";
import { getDictionary } from "@/lib/i18n/dictionary";

// The layout's request-bound reads are faked; the test covers which sections it
// offers.
const { loadContest, loadContestResource } = vi.hoisted(() => ({
  loadContest: vi.fn(),
  loadContestResource: vi.fn(),
}));
vi.mock("./contest", () => ({ loadContest, loadContestResource }));
vi.mock("@/lib/i18n/server", async () => {
  const { getDictionary } = await import("@/lib/i18n/dictionary");
  return { activeLocale: async () => "en", activeDictionary: async () => getDictionary("en") };
});
vi.mock("next/navigation", () => ({
  usePathname: () => "/contests/c1",
  useSelectedLayoutSegment: () => null,
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
// The title editor carries a Server Action, irrelevant here.
vi.mock("./title-editor", () => ({ TitleEditor: () => null }));

import ContestLayout from "./layout";

const CONTEST_ID = "f767af3b-f135-40d2-a3a6-82d368de1004";

const contest = {
  id: CONTEST_ID,
  status: "running",
  enrollment: "invite_only",
  questionMode: "multi",
  timing: "fixed",
  startsAt: "2026-11-08T17:00:00Z",
  endsAt: "2026-11-08T21:30:00Z",
  allowedCidrs: [],
  settings: { queryRateLimitPerMin: 0, gracePeriodMin: 0 },
  languages: [{ code: "en", isDefault: true }],
  translations: { en: { title: "Night in the archive" } },
  createdAt: "2026-08-01T10:00:00Z",
  updatedAt: "2026-08-31T17:00:00Z",
} as unknown as Contest;

async function renderLayout() {
  render(
    await ContestLayout({
      params: Promise.resolve({ contestId: CONTEST_ID }),
      children: null,
    } as unknown as Parameters<typeof ContestLayout>[0]),
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  loadContestResource.mockResolvedValue(null);
});

/** The monitoring tab follows the API's `may_monitor`; the layout adds no rule of its own. */
describe("the monitoring tab", () => {
  test("is offered when the API says the viewer may monitor", async () => {
    loadContest.mockResolvedValue({ ...contest, mayMonitor: true });
    await renderLayout();

    expect(screen.getByRole("link", { name: "Monitoring" })).toHaveAttribute(
      "href",
      `/contests/${CONTEST_ID}/monitor`,
    );
  });

  test("is not offered otherwise", async () => {
    loadContest.mockResolvedValue({ ...contest, mayMonitor: false });
    await renderLayout();

    expect(screen.queryByRole("link", { name: "Monitoring" })).not.toBeInTheDocument();
    // The rest of the navigation remains.
    expect(screen.getByRole("link", { name: "Leaderboard" })).toBeInTheDocument();
  });

  test("reads no staff list to decide it", async () => {
    loadContest.mockResolvedValue({ ...contest, mayMonitor: true });
    await renderLayout();

    expect(askedPaths()).not.toContain("/managers");
  });
});

/** Every path the layout read beneath the contest, whatever policy each read declared. */
function askedPaths(): unknown[] {
  return loadContestResource.mock.calls.map(([, path]) => path);
}

/** The questions to the organisers follow the API's `may_clarify`, and say how many wait. */
describe("the participant questions tab", () => {
  const label = /^Participant questions/;

  test("is offered when the API says the viewer may answer, with the count still waiting", async () => {
    loadContest.mockResolvedValue({ ...contest, mayClarify: true });
    loadContestResource.mockImplementation(async (_id: string, path: string, parse: (payload: unknown) => unknown) =>
      path.startsWith("/clarifications") ? parse({ items: [], counts: { open: 3, answered: 1 } }) : null,
    );
    await renderLayout();

    const link = screen.getByRole("link", { name: label });
    expect(link).toHaveAttribute("href", `/contests/${CONTEST_ID}/clarifications`);
    expect(link).toHaveTextContent("3");
    expect(loadContestResource).toHaveBeenCalledWith(
      CONTEST_ID,
      "/clarifications?state=open&limit=1",
      expect.anything(),
      { bestEffort: true },
    );
  });

  test("carries no count when nothing waits, and asks for none once the contest is over", async () => {
    loadContest.mockResolvedValue({ ...contest, status: "finished", mayClarify: true });
    await renderLayout();

    expect(screen.getByRole("link", { name: "Participant questions" })).toBeInTheDocument();
    expect(askedPaths()).not.toContainEqual(expect.stringContaining("/clarifications"));
  });

  test("is not offered otherwise", async () => {
    loadContest.mockResolvedValue({ ...contest, mayClarify: false });
    await renderLayout();

    expect(screen.queryByRole("link", { name: label })).not.toBeInTheDocument();
  });
});

/** The rejudge follows the contest's status, as the API's `Contest.Rejudgeable` does. */
describe("the rejudge tab", () => {
  test.each(["running", "finished"] as const)("is offered on a %s contest, after the leaderboard", async (status) => {
    loadContest.mockResolvedValue({ ...contest, status, mayMonitor: false });
    await renderLayout();

    const { tabs } = (await getDictionary("en")).workspace;
    const names = screen.getAllByRole("link").map((link) => link.textContent);
    expect(screen.getByRole("link", { name: tabs.rejudge })).toHaveAttribute("href", `/contests/${CONTEST_ID}/rejudge`);
    expect(names.indexOf(tabs.rejudge)).toBe(names.indexOf(tabs.leaderboard) + 1);
  });

  test.each(["draft", "published", "archived"] as const)("is not offered on a %s contest", async (status) => {
    loadContest.mockResolvedValue({ ...contest, status, mayMonitor: false });
    await renderLayout();

    const { tabs } = (await getDictionary("en")).workspace;
    expect(screen.queryByRole("link", { name: tabs.rejudge })).toBeNull();
  });
});

describe("the section list", () => {
  test("is named from the dictionary", async () => {
    loadContest.mockResolvedValue({ ...contest, mayMonitor: false });
    await renderLayout();

    const { sections } = (await getDictionary("en")).workspace;
    expect(sections).toBeTruthy();
    expect(screen.getByRole("navigation", { name: sections })).toBeInTheDocument();
  });
});

describe("the workspace grid", () => {
  test("is a column and a rule from wide up, and one stack below it", async () => {
    loadContest.mockResolvedValue({ ...contest, mayMonitor: false });
    await renderLayout();

    const grid = screen.getByRole("navigation", { name: (await getDictionary("en")).workspace.sections })
      .parentElement as HTMLElement;
    expect(grid).toHaveClass("wide:grid-cols-[13rem_1px_minmax(0,1fr)]");
    expect(grid).not.toHaveClass("narrow:grid-cols-[13rem_1px_minmax(0,1fr)]");
    expect(grid.querySelector("[aria-hidden].bg-line")).toHaveClass("hidden", "wide:block");
  });
});
