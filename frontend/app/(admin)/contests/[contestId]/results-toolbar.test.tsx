import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { FormEvent } from "react";
import { beforeAll, describe, expect, test, vi } from "vitest";

import { getDictionary, type Dictionary } from "@/lib/i18n/dictionary";
import { fill } from "@/lib/i18n/fill";

import { results, wireResultsRow } from "./results-test-fixtures";
import { type QuickPick, ResultsToolbar } from "./results-toolbar";

let dict: Dictionary;
beforeAll(async () => {
  dict = await getDictionary("en");
});

const t = () => dict.leaderboard.export;

const rows = results([
  wireResultsRow("r1", "Ana Pop", "apop", { place: 1 }),
  wireResultsRow("r2", "Ion Rus", "irus", { place: 2 }),
  wireResultsRow("r3", "Maria Ceban", "mceban", { place: 3 }),
]).rows;

function show({
  picks = [],
  heading,
  note,
}: { picks?: QuickPick[]; heading?: string; note?: string | null } = {}) {
  const onChange = vi.fn();
  const onQueryChange = vi.fn();
  const onSubmit = vi.fn((event: FormEvent) => event.preventDefault());
  const view = render(
    <form onSubmit={onSubmit}>
      <ResultsToolbar
        rows={rows}
        selected={new Set(["r1"])}
        onChange={onChange}
        picks={picks}
        query=""
        onQueryChange={onQueryChange}
        heading={heading}
        note={note}
        dict={dict}
      />
      <button type="submit">Submit</button>
    </form>,
  );
  return { onChange, onQueryChange, onSubmit, ...view };
}

describe("the results toolbar", () => {
  test("counts the ticks under its heading, with the note beside the count", () => {
    show({ heading: "Whom", note: "Everyone is in." });

    expect(screen.getByRole("heading", { name: "Whom" })).toBeInTheDocument();
    expect(screen.getByText(fill(t().ticked, { selected: "1", total: "3" }))).toBeInTheDocument();
    expect(screen.getByText("Everyone is in.")).toBeInTheDocument();
  });

  test("Tick replaces the ticks with the typed place range", async () => {
    const { onChange } = show();

    await userEvent.type(screen.getByRole("textbox", { name: t().from }), "2");
    await userEvent.type(screen.getByRole("textbox", { name: t().to }), "3");
    await userEvent.click(screen.getByRole("button", { name: t().tick }));

    expect(onChange).toHaveBeenLastCalledWith(new Set(["r2", "r3"]));
  });

  test("a range that is not a place cannot be ticked", async () => {
    show();

    await userEvent.type(screen.getByRole("textbox", { name: t().from }), "x");

    expect(screen.getByRole("button", { name: t().tick })).toBeDisabled();
  });

  test("each quick pick replaces the ticks with the rows it picks", async () => {
    const { onChange } = show({ picks: [{ label: "Last", pick: (all) => new Set([all[all.length - 1].id]) }] });

    await userEvent.click(screen.getByRole("button", { name: "Last" }));

    expect(onChange).toHaveBeenLastCalledWith(new Set(["r3"]));
  });

  test("the search text goes to the caller", async () => {
    const { onQueryChange } = show();

    await userEvent.type(screen.getByRole("searchbox", { name: t().search }), "a");

    expect(onQueryChange).toHaveBeenLastCalledWith("a");
  });

  test("Enter in the range runs Tick and Enter in the search does nothing, never submitting a form", async () => {
    const { onChange, onSubmit } = show();

    await userEvent.type(screen.getByRole("searchbox", { name: t().search }), "{Enter}");
    expect(onChange).not.toHaveBeenCalled();

    await userEvent.type(screen.getByRole("textbox", { name: t().to }), "2{Enter}");
    expect(onChange).toHaveBeenLastCalledWith(new Set(["r1", "r2"]));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  test("carries no named input", () => {
    const { container } = show();

    expect(container.querySelectorAll("[name]")).toHaveLength(0);
  });
});
