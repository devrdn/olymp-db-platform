import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, beforeEach, describe, expect, test, vi } from "vitest";

// The real action imports `next/headers`; the form is tested against what it answers.
const { rejudgeAction } = vi.hoisted(() => ({ rejudgeAction: vi.fn() }));
vi.mock("./actions", () => ({ rejudgeAction }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

import type { ResultsRow } from "@/lib/api/results";
import { getDictionary, type Dictionary } from "@/lib/i18n/dictionary";
import { fill } from "@/lib/i18n/fill";

import type { ResultsPreviewResult } from "../results";
import { results as report, wireResultsRow } from "../results-test-fixtures";
import { RejudgeForm } from "./rejudge-form";
import { CONTEST, QUESTION_1, QUESTION_2, REGISTRATION, plan, wireChange } from "./test-fixtures";

let dict: Dictionary;
beforeAll(async () => {
  dict = await getDictionary("en");
});

beforeEach(() => {
  rejudgeAction.mockReset();
});

const t = () => dict.workspace.rejudge;
const p = () => dict.workspace.rejudge.participants;
const ALL = { registrations: "all", questions: "all" } as const;

const SECOND = "44444444-4444-4444-4444-444444444444";
const THIRD = "55555555-5555-5555-5555-555555555555";
const NEWCOMER = "66666666-6666-6666-6666-666666666666";

/** Three registrations; the plan's changes are all of the first one's. */
function threeRows(): ResultsRow[] {
  return report([
    wireResultsRow(REGISTRATION, "Maria Ceban", "mceban", { place: 1, points: 180 }),
    wireResultsRow(SECOND, "Petr Petrov", "petrov", { place: 2, points: 120 }),
    wireResultsRow(THIRD, "Elena Cojocaru", "ecojocaru", { place: 3, points: 90 }),
  ]).rows;
}

function ok(rows: ResultsRow[] = threeRows()): ResultsPreviewResult {
  return { kind: "ok", report: { ...report([]), rows } };
}

/** Renders the form; `reload` hands it new results, as the page does after a revalidation. */
function renderForm(
  initialQuestion?: string,
  { running = true, results = ok() }: { running?: boolean; results?: ResultsPreviewResult } = {},
) {
  const form = (results: ResultsPreviewResult) => (
    <RejudgeForm
      contestId={CONTEST}
      running={running}
      questions={[
        { id: QUESTION_1, ord: 1 },
        { id: QUESTION_2, ord: 2 },
      ]}
      showPoints
      initialQuestion={initialQuestion}
      results={results}
      locale="en"
      dict={{
        leaderboard: dict.leaderboard,
        workspace: { rejudge: dict.workspace.rejudge, reload: dict.workspace.reload },
        errors: dict.errors,
      }}
    />
  );
  const { rerender } = render(form(results));
  return { reload: (next: ResultsPreviewResult) => rerender(form(next)) };
}

/** What the last call to the action sent, by field. */
function lastSent(): FormData {
  return rejudgeAction.mock.calls.at(-1)![1] as FormData;
}

const preview = () => screen.getByRole("button", { name: t().preview });
const apply = () => screen.getByRole("button", { name: t().apply });
const confirmName = (n: number) => fill(n === 1 ? t().confirm.one : t().confirm.other, { n });
const confirmation = (n: number) => screen.getByRole("checkbox", { name: confirmName(n) });
const rowOf = (name: string) => screen.getByText(name).closest("li") as HTMLElement;

async function previewed(user: ReturnType<typeof userEvent.setup>, answer: object) {
  rejudgeAction.mockResolvedValueOnce(answer);
  await user.click(preview());
}

describe("the preview", () => {
  test("lists the participants who lose first, then those who gain", async () => {
    const user = userEvent.setup();
    renderForm();

    await previewed(user, { ok: true, plan: plan(), scope: ALL });

    const losing = await screen.findByRole("heading", { name: fill(t().losing.one, { n: 1 }) });
    const gaining = screen.getByRole("heading", { name: fill(t().gaining.one, { n: 1 }) });
    expect(losing.compareDocumentPosition(gaining) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const rows = screen.getAllByRole("row").map((row) => row.textContent);
    expect(rows.findIndex((row) => row?.includes("Ion Popescu"))).toBeLessThan(
      rows.findIndex((row) => row?.includes("Ana Rusu")),
    );
    expect(screen.getByText(fill(t().total, { from: 180, to: 100 }))).toBeInTheDocument();
  });

  test("sends the scope, and none of the plan already on screen", async () => {
    const user = userEvent.setup();
    renderForm();

    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await screen.findByRole("button", { name: t().apply });
    await previewed(user, { ok: true, plan: plan(), scope: ALL });

    await waitFor(() => expect(rejudgeAction).toHaveBeenCalledTimes(2));
    expect(rejudgeAction.mock.calls[1][0]).toEqual({});
    expect(lastSent().get("intent")).toBe("preview");
    expect(lastSent().getAll("registrations")).toEqual(["all"]);
    expect(lastSent().getAll("questions")).toEqual(["all"]);
  });

  test("says when the list is cut short, with every count still whole", async () => {
    const user = userEvent.setup();
    renderForm();

    await previewed(user, { ok: true, plan: plan({ pairs_changed: 1500, changes_truncated: true }), scope: ALL });

    expect(await screen.findByText(fill(t().truncated, { shown: 2, total: 1500 }))).toBeInTheDocument();
  });

  test("says nothing would change, and offers no apply, when nothing does", async () => {
    const user = userEvent.setup();
    renderForm();

    await previewed(user, {
      ok: true,
      plan: plan({ pairs_changed: 0, gainers: 0, losers: 0, gaining_participants: 0, losing_participants: 0, changes: [] }),
      scope: ALL,
    });

    expect(await screen.findByText(t().nothing)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();
  });
});

describe("what the preview counts", () => {
  test("names the questions it reopens while the contest runs, and not once it has finished", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(await screen.findByText(t().facts.reopened)).toBeInTheDocument();
  });

  test("leaves out the reopened count on a finished contest, where nobody can answer again", async () => {
    const user = userEvent.setup();
    renderForm(undefined, { running: false });
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await screen.findByText(t().facts.changed);
    expect(screen.queryByText(t().facts.reopened)).toBeNull();
  });

  test("says why a pair whose grade reads the same on both sides gains or loses", async () => {
    const user = userEvent.setup();
    renderForm();
    // Under ICPC a solve that moves to a later attempt loses, with the same grade either side.
    const later = { ...wireChange("Ion Popescu", 0, 0), correct_before: true, correct_after: true };
    await previewed(user, {
      ok: true,
      plan: plan({ changes: [later, wireChange("Ana Rusu", 0, 60, QUESTION_2)] }),
      scope: ALL,
    });

    expect(await screen.findByText(t().movedSolve.losing)).toBeInTheDocument();
    // The gainers' row changes its grade, so their table needs no such note.
    expect(screen.queryByText(t().movedSolve.gaining)).toBeNull();
  });
});

describe("the apply", () => {
  test("waits for the confirmation when anybody loses, and sends it with the preview's version and digest", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan({ losing_participants: 2 }), scope: ALL });

    expect(await screen.findByRole("button", { name: t().apply })).toBeDisabled();
    await user.click(confirmation(2));
    expect(apply()).toBeEnabled();

    rejudgeAction.mockResolvedValueOnce({ ok: true, plan: plan(), scope: ALL, applied: true });
    await user.click(apply());

    expect(lastSent().get("intent")).toBe("apply");
    expect(lastSent().get("expectedVersion")).toBe("7");
    expect(lastSent().get("planDigest")).toBe("9f2c");
    expect(lastSent().get("confirmLosses")).toBe("true");
  });

  test("asks for no confirmation when nobody loses", async () => {
    const user = userEvent.setup();
    renderForm();

    await previewed(user, {
      ok: true,
      plan: plan({ losers: 0, losing_participants: 0, pairs_changed: 1, changes: [wireChange("Ana Rusu", 0, 60)] }),
      scope: ALL,
    });

    expect(await screen.findByRole("button", { name: t().apply })).toBeEnabled();
    expect(screen.queryByRole("checkbox", { name: confirmName(1) })).toBeNull();
  });

  test("refused because the plan changed, swaps in the plan as it is now and asks again", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({
      code: "rejudge_plan_changed",
      plan: plan({
        plan_digest: "77aa",
        losers: 1,
        gainers: 0,
        pairs_changed: 1,
        gaining_participants: 0,
        changes: [wireChange("Petru Lungu", 50, 0)],
      }),
      scope: ALL,
    });
    await user.click(apply());

    expect(await screen.findByText(dict.errors.rejudge_plan_changed)).toBeInTheDocument();
    expect(screen.getByText("Petru Lungu")).toBeInTheDocument();
    expect(screen.queryByText("Ion Popescu")).toBeNull();
    // A yes was given for the old plan, not this one.
    expect(confirmation(1)).not.toBeChecked();
    expect(apply()).toBeDisabled();
    await user.click(confirmation(1));
    rejudgeAction.mockResolvedValueOnce({ code: "rejudge_busy" });
    await user.click(apply());
    expect(lastSent().get("planDigest")).toBe("77aa");
  });

  test("refused as busy, keeps the plan so the organiser can press again", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ code: "rejudge_busy" });
    await user.click(apply());

    expect(await screen.findByText(dict.errors.rejudge_busy)).toBeInTheDocument();
    expect(screen.getByText("Ion Popescu")).toBeInTheDocument();
    expect(apply()).toBeEnabled();
    expect(rejudgeAction).toHaveBeenCalledTimes(2);
  });

  test("refused because the contest changed, drops the plan and asks to preview again", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ code: "contest_changed" });
    await user.click(apply());

    expect(await screen.findByText(dict.errors.contest_changed)).toBeInTheDocument();
    expect(screen.getByText(t().previewAgain)).toBeInTheDocument();
    expect(screen.queryByText("Ion Popescu")).toBeNull();
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();
    expect(preview()).toBeEnabled();
  });

  test("refused because the plan changed, with no plan it can read, drops the old one and asks to preview again", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ code: "rejudge_plan_changed" });
    await user.click(apply());

    expect(await screen.findByText(dict.errors.rejudge_plan_changed)).toBeInTheDocument();
    expect(screen.getByText(t().previewAgain)).toBeInTheDocument();
    expect(screen.queryByText("Ion Popescu")).toBeNull();
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();
  });

  test("refused because the contest can no longer be rejudged, drops the plan", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ code: "rejudge_not_available" });
    await user.click(apply());

    expect(await screen.findByText(dict.errors.rejudge_not_available)).toBeInTheDocument();
    expect(screen.queryByText("Ion Popescu")).toBeNull();
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();
    expect(screen.queryByText(t().previewAgain)).toBeNull();
  });

  test("once applied, sums up what changed and leads to the leaderboard", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ ok: true, plan: plan(), scope: ALL, applied: true });
    await user.click(apply());

    expect(await screen.findByText(t().applied)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: t().standings })).toHaveAttribute("href", `/contests/${CONTEST}/standings`);
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();
  });
});

describe("the questions", () => {
  test("preselects the question the editor linked to", async () => {
    const user = userEvent.setup();
    renderForm(QUESTION_2);

    expect(screen.getByRole("radio", { name: t().questions.axis.chosen })).toBeChecked();
    expect(screen.getByRole("button", { name: fill(t().questions.chip, { n: 2 }) })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.getByRole("button", { name: fill(t().questions.chip, { n: 1 }) })).toHaveAttribute(
      "aria-pressed",
      "false",
    );

    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(lastSent().getAll("questions")).toEqual([QUESTION_2]);
  });

  test("cannot be previewed while the chosen questions name nothing", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByRole("radio", { name: t().questions.axis.chosen }));
    expect(preview()).toBeDisabled();
    expect(screen.getByText(t().questions.none)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: fill(t().questions.chip, { n: 1 }) }));
    expect(preview()).toBeEnabled();
  });

  test("changed after a preview, hides the plan until it is previewed again", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await screen.findByText("Ion Popescu");

    await user.click(screen.getByRole("radio", { name: t().questions.axis.chosen }));
    await user.click(screen.getByRole("button", { name: fill(t().questions.chip, { n: 1 }) }));

    expect(screen.getByText(t().scopeChanged)).toBeInTheDocument();
    expect(screen.queryByText("Ion Popescu")).toBeNull();
    expect(screen.queryByRole("button", { name: t().apply })).toBeNull();

    // Back to what was previewed, the plan is the one on screen again.
    await user.click(screen.getByRole("radio", { name: t().questions.axis.all }));
    expect(within(screen.getAllByRole("table")[0]).getByText("Ion Popescu")).toBeInTheDocument();
  });
});

describe("the participants", () => {
  test("everyone ticked previews with every registration", async () => {
    const user = userEvent.setup();
    renderForm();

    expect(screen.getByText(p().everyoneNote)).toBeInTheDocument();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });

    expect(lastSent().getAll("registrations")).toEqual(["all"]);
  });

  test("some rows ticked preview those registrations", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByRole("checkbox", { name: "Petr Petrov" }));
    await previewed(user, { ok: true, plan: plan(), scope: ALL });

    expect(lastSent().getAll("registrations")).toEqual([REGISTRATION, THIRD]);
  });

  test("nothing ticked disables the preview", async () => {
    const user = userEvent.setup();
    renderForm();

    await user.click(screen.getByRole("button", { name: dict.leaderboard.export.none }));

    expect(preview()).toBeDisabled();
    expect(screen.getByText(p().nobody)).toBeInTheDocument();
  });

  test("a contest nobody registered for leaves nothing to preview", () => {
    renderForm(undefined, { results: ok([]) });

    expect(screen.getByText(dict.leaderboard.export.empty)).toBeInTheDocument();
    expect(preview()).toBeDisabled();
    expect(screen.queryByText(p().nobody)).toBeNull();
  });

  test("more than the cap disables the preview", async () => {
    const user = userEvent.setup();
    const many = report(
      Array.from({ length: 1002 }, (_, i) => wireResultsRow(`r${i}`, `Participant ${i}`, `p${i}`)),
    ).rows;
    renderForm(undefined, { results: ok(many) });
    expect(preview()).toBeEnabled();

    await user.click(screen.getByRole("checkbox", { name: "Participant 7" }));

    expect(preview()).toBeDisabled();
    expect(screen.getByText(p().full)).toBeInTheDocument();
  }, 20_000);

  test("a preview fills the after column", async () => {
    const user = userEvent.setup();
    renderForm();
    expect(screen.queryByText(p().after)).toBeNull();

    await previewed(user, { ok: true, plan: plan(), scope: ALL });

    expect(await within(rowOf("Maria Ceban")).findByText(p().marks.loses)).toBeInTheDocument();
    expect(within(rowOf("Petr Petrov")).queryByText(p().marks.loses)).toBeNull();
  });

  test("changing the ticks after a preview clears the after column", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await within(rowOf("Maria Ceban")).findByText(p().marks.loses);

    await user.click(screen.getByRole("checkbox", { name: "Petr Petrov" }));

    expect(screen.getByText(t().scopeChanged)).toBeInTheDocument();
    expect(screen.queryAllByText(p().after)).toHaveLength(0);
    expect(within(rowOf("Maria Ceban")).queryByText(p().marks.loses)).toBeNull();
  });

  test("a row unticked for a preview ticks again with one click", async () => {
    const user = userEvent.setup();
    renderForm();
    const petr = () => screen.getByRole("checkbox", { name: "Petr Petrov" });
    await user.click(petr());
    await previewed(user, {
      ok: true,
      plan: plan(),
      scope: { registrations: [REGISTRATION, THIRD], questions: "all" },
    });
    await within(rowOf("Maria Ceban")).findByText(p().marks.loses);

    await user.click(petr());

    expect(petr()).toBeChecked();
    expect(screen.getByText(p().everyoneNote)).toBeInTheDocument();
  });

  test("an applied plan clears the after column", async () => {
    const user = userEvent.setup();
    renderForm();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    await user.click(await screen.findByRole("checkbox", { name: confirmName(1) }));

    rejudgeAction.mockResolvedValueOnce({ ok: true, plan: plan(), scope: ALL, applied: true });
    await user.click(apply());

    expect(await screen.findByText(t().applied)).toBeInTheDocument();
    expect(screen.queryAllByText(p().after)).toHaveLength(0);
    expect(within(rowOf("Maria Ceban")).queryByText(p().marks.loses)).toBeNull();
  });

  test("a reload with a newcomer keeps everyone ticked", async () => {
    const user = userEvent.setup();
    const { reload } = renderForm();

    reload(ok([...threeRows(), ...report([wireResultsRow(NEWCOMER, "Ion Rotaru", "irotaru")]).rows]));

    expect(screen.getByRole("checkbox", { name: "Ion Rotaru" })).toBeChecked();
    expect(screen.getByText(p().everyoneNote)).toBeInTheDocument();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(lastSent().getAll("registrations")).toEqual(["all"]);
  });

  test("a reload without a ticked row keeps the other ticks", async () => {
    const user = userEvent.setup();
    const { reload } = renderForm();
    await user.click(screen.getByRole("checkbox", { name: "Petr Petrov" }));

    reload(ok(threeRows().filter((row) => row.id !== THIRD)));

    expect(
      screen.getByText(fill(dict.leaderboard.export.ticked, { selected: "1", total: "2" })),
    ).toBeInTheDocument();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(lastSent().getAll("registrations")).toEqual([REGISTRATION]);
  });

  test("a refused table that then loads ticks everyone", async () => {
    const user = userEvent.setup();
    const { reload } = renderForm(undefined, { results: { kind: "refused", code: "results_too_many_rows" } });

    reload(ok());

    expect(screen.getByText(p().everyoneNote)).toBeInTheDocument();
    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(lastSent().getAll("registrations")).toEqual(["all"]);
  });

  test("a refused table leaves a rejudge of everyone", async () => {
    const user = userEvent.setup();
    renderForm(undefined, { results: { kind: "refused", code: "results_too_many_rows" } });

    expect(screen.getByRole("alert")).toHaveTextContent(dict.errors.results_too_many_rows);
    expect(screen.getByText(p().allOnly)).toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).toBeNull();

    await previewed(user, { ok: true, plan: plan(), scope: ALL });
    expect(lastSent().getAll("registrations")).toEqual(["all"]);
  });
});
