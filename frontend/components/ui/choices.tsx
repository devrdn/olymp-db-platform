"use client";

import { useState } from "react";

import { cn } from "@/lib/utils";

/**
 * A group of radios, one per value, holding the one picked. The caller gives
 * the group its legend; `onPick` hears each new pick.
 */
export function Choices<T extends string>({
  name,
  values,
  labels,
  initial,
  disabled,
  onPick,
  unavailable,
}: {
  name: string;
  values: readonly T[];
  labels: Record<string, string>;
  initial: T;
  disabled?: boolean;
  onPick?: (value: T) => void;
  /** Values that cannot be chosen now, each with the id of the text saying why. */
  unavailable?: Partial<Record<T, string>>;
}) {
  const [picked, setPicked] = useState<T>(initial);

  return (
    <div className="flex flex-col gap-2.5">
      {values.map((value) => {
        const reasonId = unavailable?.[value];
        const off = disabled || reasonId !== undefined;
        return (
          <label
            key={value}
            className={cn(
              "flex items-center gap-3 text-control",
              off ? "cursor-not-allowed text-ink-3" : "cursor-pointer text-ink",
            )}
          >
            <input
              type="radio"
              name={name}
              value={value}
              checked={picked === value}
              disabled={off}
              aria-describedby={reasonId}
              onChange={() => {
                setPicked(value);
                onPick?.(value);
              }}
              className="size-4 cursor-pointer accent-cta disabled:cursor-not-allowed"
            />
            {labels[value]}
          </label>
        );
      })}
    </div>
  );
}
