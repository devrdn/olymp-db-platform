/** The classes every register's table is drawn with, so its rows read alike on every screen. */

/** A column heading: the label type, above the heavier rule. */
export const TABLE_HEAD =
  "border-b border-line-2 px-(--row-px) py-2.5 font-mono text-label font-medium text-ink-3 uppercase";

// Whole class names, so Tailwind finds each one in the source.
const ALIGN = { baseline: "align-baseline", top: "align-top", middle: "align-middle" } as const;

/**
 * A cell, its content aligned in the row: `baseline` for rows of text, `top`
 * for a cell that grows taller than the rest, `middle` for one beside a
 * control.
 */
export function tableCell(align: keyof typeof ALIGN = "baseline"): string {
  return `border-b border-line px-(--row-px) py-(--row-py) ${ALIGN[align]}`;
}
