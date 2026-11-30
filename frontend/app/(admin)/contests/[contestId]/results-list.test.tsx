import { act, render, renderHook, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, describe, expect, test, vi } from "vitest";

import type { ResultsRow } from "@/lib/api/results";
import { getDictionary, type Dictionary } from "@/lib/i18n/dictionary";

import { results, wireResultsRow } from "./results-test-fixtures";
import { ResultsList, ResultsListRow, rowName, useRowToggle, useVisibleRows } from "./results-list";

let dict: Dictionary;
beforeAll(async () => {
  dict = await getDictionary("en");
});

const rows = results([
  wireResultsRow("r1", "Ana Pop", "apop", { place: 1, solved: 3, points: 30 }),
  wireResultsRow("r2", "Ion Rus", "irus", { place: 2, solved: 2, points: 20 }),
]).rows;

function list(visible: readonly ResultsRow[], trailing?: string, shown: readonly ResultsRow[] = rows) {
  return (
    <ResultsList rows={shown} visible={visible} lead={null} trailingHead={trailing} icpc={false} prizes={false} dict={dict}>
      {visible.map((row) => (
        <ResultsListRow
          key={row.id}
          row={row}
          checked={false}
          onToggle={vi.fn()}
          icpc={false}
          prizes={false}
          withTrailing={trailing !== undefined}
          trailing={row.id === "r1" ? "moved" : null}
          dict={dict}
        />
      ))}
    </ResultsList>
  );
}

describe("rowName", () => {
  test("is the name, else the login, else the address, and a deleted account says so", () => {
    const [named] = rows;
    const l = () => dict.leaderboard;
    expect(rowName(named, l())).toBe("Ana Pop");
    expect(rowName({ ...named, fullName: "" }, l())).toBe("apop");
    expect(rowName({ ...named, fullName: undefined, login: undefined, email: "a@b.md" }, l())).toBe("a@b.md");
    expect(rowName({ ...named, deleted: true }, l())).toBe(l().deleted);
  });
});

describe("useVisibleRows", () => {
  test("shows the rows the search matches", () => {
    const { result } = renderHook(() => useVisibleRows(rows));
    expect(result.current.visible).toHaveLength(2);

    act(() => result.current.setQuery("ion"));

    expect(result.current.visible.map((row) => row.id)).toEqual(["r2"]);
  });
});

describe("useRowToggle", () => {
  test("keeps one toggle across selections and flips the id in the latest one", () => {
    const onChange = vi.fn();
    const { result, rerender } = renderHook(({ selected }) => useRowToggle(selected, onChange), {
      initialProps: { selected: new Set<string>(["r1"]) },
    });
    const first = result.current;

    rerender({ selected: new Set(["r1", "r2"]) });
    expect(result.current).toBe(first);

    result.current("r2");
    expect(onChange).toHaveBeenLastCalledWith(new Set(["r1"]));
  });
});

describe("ResultsList", () => {
  test("says so when nobody is registered", () => {
    render(list([], undefined, []));

    expect(screen.getByText(dict.leaderboard.export.empty)).toBeInTheDocument();
  });

  test("says so when the search shows nobody", () => {
    render(list([]));

    expect(screen.getByText(dict.leaderboard.export.noMatch)).toBeInTheDocument();
  });

  test("names each row's checkbox after the participant", async () => {
    const onToggle = vi.fn();
    render(
      <ResultsList rows={rows} visible={rows} lead={null} icpc={false} prizes={false} dict={dict}>
        <ResultsListRow row={rows[1]} checked={false} onToggle={onToggle} icpc={false} prizes={false} dict={dict} />
      </ResultsList>,
    );

    await userEvent.click(screen.getByRole("checkbox", { name: "Ion Rus" }));

    expect(onToggle).toHaveBeenCalledWith("r2");
  });

  test("has a trailing column only when it is named", () => {
    const { unmount } = render(list(rows));
    expect(screen.queryByTestId("trailing")).not.toBeInTheDocument();
    unmount();

    render(list(rows, "After"));
    expect(screen.getByText("After")).toBeInTheDocument();
    const cells = screen.getAllByTestId("trailing");
    expect(cells.map((cell) => cell.textContent)).toEqual(["moved", ""]);
  });

  test("on a narrow list the heads keep the numbers beside the name, below it only with a trailing column", () => {
    const c = dict.leaderboard.columns;
    // No rows shown, so the column names are the only place these words appear.
    const { unmount } = render(list([]));
    expect(screen.getByText(c.solved).parentElement?.className).toContain("@max-md:row-start-1");
    unmount();

    render(list([], "After"));
    expect(screen.getByText(c.solved).parentElement?.className).not.toContain("@max-md:row-start-1");
  });
});
