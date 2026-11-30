import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeAll, describe, expect, test, vi } from "vitest";

import type { Scoring } from "@/lib/api/contests";
import type { ResultsRow } from "@/lib/api/results";
import { getDictionary, type Dictionary } from "@/lib/i18n/dictionary";
import { fill } from "@/lib/i18n/fill";

// The medal is drawn once per row render, which makes it a render counter.
const { prizeBadgeRenders } = vi.hoisted(() => ({ prizeBadgeRenders: { count: 0 } }));
vi.mock(import("@/components/product/standings"), async (original) => {
  const actual = await original();
  return {
    ...actual,
    PrizeBadge: (props: Parameters<typeof actual.PrizeBadge>[0]) => {
      prizeBadgeRenders.count += 1;
      return actual.PrizeBadge(props);
    },
  };
});

import type { RowOutcome } from "./outcomes";
import { RejudgeTable } from "./rejudge-table";
import { results, wireResultsRow } from "../results-test-fixtures";

let dict: Dictionary;
beforeAll(async () => {
  dict = await getDictionary("en");
});

const t = () => dict.leaderboard.export;
const p = () => dict.workspace.rejudge.participants;

function pointsRows(): ResultsRow[] {
  return results([
    wireResultsRow("r1", "Ivan Ivanov", "ivanov", { place: 1, prize: 1, solved: 5, points: 42 }),
    wireResultsRow("r2", "Ana Popescu", "apopescu", { place: 2, prize: 2, solved: 5, points: 40 }),
    wireResultsRow("r3", "Maria Ceban", "mceban", { place: 3, solved: 2, points: 12 }),
    wireResultsRow("r4", "Petr Petrov", "petrov", { disqualified: true, solved: 1, points: 6 }),
  ]).rows;
}

function rowOf(name: string): HTMLElement {
  return screen.getByText(name).closest("li") as HTMLElement;
}

function show({
  rows = pointsRows(),
  scoring = "points",
  selected = new Set<string>(),
  outcomes,
  showPoints = true,
}: {
  rows?: ResultsRow[];
  scoring?: Scoring;
  selected?: ReadonlySet<string>;
  outcomes?: ReadonlyMap<string, RowOutcome>;
  showPoints?: boolean;
} = {}) {
  const onChange = vi.fn();
  const view = render(
    <RejudgeTable
      rows={rows}
      scoring={scoring}
      selected={selected}
      onChange={onChange}
      outcomes={outcomes}
      showPoints={showPoints}
      dict={dict}
    />,
  );
  return { onChange, ...view };
}

function Stateful({ initial }: { initial: ReadonlySet<string> }) {
  const [rows] = useState(pointsRows);
  const [selected, setSelected] = useState<ReadonlySet<string>>(initial);
  return (
    <>
      <RejudgeTable
        rows={rows}
        scoring="points"
        selected={selected}
        onChange={setSelected}
        showPoints
        dict={dict}
      />
      <output data-testid="ticks">{[...selected].sort().join(",")}</output>
    </>
  );
}

describe("the rejudge table", () => {
  test("lists every registration with its place, name, login, solved and points", () => {
    show();

    const ivan = rowOf("Ivan Ivanov");
    expect(within(ivan).getByTestId("place")).toHaveTextContent("1");
    expect(within(ivan).getByTestId("prize")).toHaveAttribute("data-medal", "gold");
    expect(within(ivan).getByText("ivanov")).toBeInTheDocument();
    expect(within(ivan).getByText("5")).toBeInTheDocument();
    expect(within(ivan).getByText("42")).toBeInTheDocument();
    expect(within(ivan).getByRole("checkbox", { name: "Ivan Ivanov" })).not.toBeChecked();
    expect(screen.getAllByRole("listitem")).toHaveLength(4);
  });

  test("under ICPC the score column is the penalty", () => {
    show({
      rows: results(
        [wireResultsRow("c1", "Ana Pop", "apop", { place: 1, solved: 3, penalty: 95, points: null })],
        "icpc",
      ).rows,
      scoring: "icpc",
      showPoints: false,
    });

    expect(within(rowOf("Ana Pop")).getByText("95")).toBeInTheDocument();
    expect(screen.getAllByText(dict.leaderboard.columns.penalty).length).toBeGreaterThan(0);
    expect(screen.queryByText(dict.leaderboard.columns.points)).not.toBeInTheDocument();
  });

  test("a disqualified row is marked, unplaced, and can be ticked", async () => {
    const { onChange } = show();

    const petr = rowOf("Petr Petrov");
    expect(within(petr).getByText(dict.leaderboard.staff.disqualified)).toBeInTheDocument();
    expect(within(petr).getByTestId("place")).toHaveTextContent(dict.leaderboard.unplaced);

    await userEvent.click(within(petr).getByRole("checkbox", { name: "Petr Petrov" }));
    expect(onChange).toHaveBeenLastCalledWith(new Set(["r4"]));
  });

  test("Everyone ticks every row, the disqualified included", async () => {
    const { onChange } = show();

    await userEvent.click(screen.getByRole("button", { name: p().everyone }));

    expect(onChange).toHaveBeenLastCalledWith(new Set(["r1", "r2", "r3", "r4"]));
  });

  test("None clears every tick", async () => {
    const { onChange } = show({ selected: new Set(["r1", "r4"]) });

    await userEvent.click(screen.getByRole("button", { name: t().none }));

    expect(onChange).toHaveBeenLastCalledWith(new Set());
  });

  test("Prize winners ticks the prize rows", async () => {
    const { onChange } = show({ selected: new Set(["r3"]) });

    await userEvent.click(screen.getByRole("button", { name: t().prizeWinners }));

    expect(onChange).toHaveBeenLastCalledWith(new Set(["r1", "r2"]));
  });

  test("a place range ticks the placed rows in it", async () => {
    const { onChange } = show();

    await userEvent.type(screen.getByRole("textbox", { name: t().from }), "2");
    await userEvent.type(screen.getByRole("textbox", { name: t().to }), "3");
    await userEvent.click(screen.getByRole("button", { name: t().tick }));

    expect(onChange).toHaveBeenLastCalledWith(new Set(["r2", "r3"]));
  });

  test("ticking a row changes that row alone and re-renders no other", async () => {
    render(<Stateful initial={new Set(["r1"])} />);
    const before = prizeBadgeRenders.count;

    await userEvent.click(screen.getByRole("checkbox", { name: "Ana Popescu" }));

    expect(screen.getByTestId("ticks")).toHaveTextContent("r1,r2");
    expect(prizeBadgeRenders.count - before).toBe(1);
  });

  test("the header checkbox ticks only the rows the search shows", async () => {
    render(<Stateful initial={new Set(["r1"])} />);
    const header = screen.getByRole("checkbox", { name: p().tickShown });
    expect(header).toHaveAttribute("aria-checked", "mixed");

    await userEvent.type(screen.getByRole("searchbox", { name: t().search }), "ceban");
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(header).not.toBeChecked();

    await userEvent.click(header);
    expect(screen.getByTestId("ticks")).toHaveTextContent("r1,r3");
    expect(header).toBeChecked();

    await userEvent.click(header);
    expect(screen.getByTestId("ticks")).toHaveTextContent("r1");
  });

  test("the counter says how many are ticked", () => {
    show({ selected: new Set(["r1", "r2"]) });

    expect(screen.getByText(fill(t().ticked, { selected: "2", total: "4" }))).toBeInTheDocument();
  });

  test("while every row is ticked, the note says late registrations are covered", () => {
    const { rerender } = show({ selected: new Set(["r1", "r2", "r3", "r4"]) });
    expect(screen.getByText(p().everyoneNote)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: p().tickShown })).toBeChecked();

    rerender(
      <RejudgeTable
        rows={pointsRows()}
        scoring="points"
        selected={new Set(["r1", "r2", "r3"])}
        onChange={vi.fn()}
        showPoints
        dict={dict}
      />,
    );
    expect(screen.queryByText(p().everyoneNote)).not.toBeInTheDocument();
  });

  test("the after column is absent without outcomes", () => {
    show();

    expect(screen.queryByText(p().after)).not.toBeInTheDocument();
  });

  test("with outcomes, a losing row shows its total after, the difference and the mark", () => {
    show({ outcomes: new Map([["r1", { mark: "loses", totalBefore: 42, totalAfter: 38 } satisfies RowOutcome]]) });

    expect(screen.getAllByText(p().after).length).toBeGreaterThan(0);
    const ivan = rowOf("Ivan Ivanov");
    expect(within(ivan).getByText("38")).toBeInTheDocument();
    expect(within(ivan).getByText("−4")).toBeInTheDocument();
    expect(within(ivan).getByText(p().marks.loses)).toHaveClass("text-bad");
    // jsdom draws nothing: what keeps the longest locale's mark inside its track is the wrap.
    expect(within(ivan).getByTestId("trailing")).toHaveClass("flex-wrap");
    expect(within(ivan).getByText(p().marks.loses)).toHaveClass("whitespace-nowrap");

    const ana = rowOf("Ana Popescu");
    expect(within(ana).queryByText(p().marks.loses)).not.toBeInTheDocument();
    expect(within(ana).queryByText(p().marks.gains)).not.toBeInTheDocument();
    expect(within(ana).queryByText(p().marks.changes)).not.toBeInTheDocument();
    expect(within(ana).queryByTestId("trailing")).toBeEmptyDOMElement();
  });

  test("under ICPC a row shows the mark alone", () => {
    show({
      outcomes: new Map([["r1", { mark: "loses", totalBefore: 0, totalAfter: 0 } satisfies RowOutcome]]),
      showPoints: false,
    });

    const after = within(rowOf("Ivan Ivanov")).getByTestId("trailing");
    expect(after).toHaveTextContent(p().marks.loses);
    expect(after.textContent).not.toMatch(/\d/);
  });

  test("a gaining row and a changing row carry their own marks", () => {
    show({
      outcomes: new Map<string, RowOutcome>([
        ["r2", { mark: "gains", totalBefore: 40, totalAfter: 45 }],
        ["r3", { mark: "changes", totalBefore: 12, totalAfter: 12 }],
      ]),
    });

    expect(within(rowOf("Ana Popescu")).getByText("+5")).toBeInTheDocument();
    expect(within(rowOf("Ana Popescu")).getByText(p().marks.gains)).toHaveClass("text-good");
    expect(within(rowOf("Maria Ceban")).getByText(p().marks.changes)).toHaveClass("text-ink-3");
  });

  test("carries no named input, so the rejudge form it sits in submits none of it", () => {
    const { container } = show({ selected: new Set(["r1"]) });

    expect(container.querySelectorAll("[name]")).toHaveLength(0);
  });
});
