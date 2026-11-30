import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, test } from "vitest";

import { Checkbox } from "./checkbox";
import { expectTouchTarget } from "./touch-target-test-support";

/** A box that mounts ticked inside a form and records each change it is told of. */
function InForm({ changes }: { changes: boolean[] }) {
  const [checked, setChecked] = useState(true);
  return (
    <form aria-label="Form">
      <Checkbox
        aria-label="Pick"
        checked={checked}
        onCheckedChange={(value) => {
          changes.push(value);
          setChecked(value);
        }}
      />
    </form>
  );
}

describe("Checkbox", () => {
  test("takes a finger-sized press around the box on a coarse pointer, leaving the box its size", () => {
    render(<Checkbox aria-label="Pick" checked={false} />);

    expectTouchTarget(
      screen.getByRole("checkbox"),
      "relative",
      "size-4",
      "pointer-coarse:after:absolute",
      "pointer-coarse:after:-inset-4",
    );
  });

  test("a reset of its form keeps the value it shows, so the next click is a change", async () => {
    const user = userEvent.setup();
    const changes: boolean[] = [];
    render(<InForm changes={changes} />);
    await user.click(screen.getByRole("checkbox", { name: "Pick" }));

    (screen.getByRole("form", { name: "Form" }) as HTMLFormElement).reset();
    await user.click(screen.getByRole("checkbox", { name: "Pick" }));

    expect(changes).toEqual([false, true]);
    expect(screen.getByRole("checkbox", { name: "Pick" })).toBeChecked();
  });
});
