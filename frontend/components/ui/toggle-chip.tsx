import { cn } from "@/lib/utils";

/** A pill that is pressed or not: a filter, or one of a set to choose from. */
export function ToggleChip({
  pressed,
  onClick,
  children,
}: {
  pressed: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onClick}
      className={cn(
        "rounded-full border px-2.5 py-0.5 font-mono text-label uppercase transition-colors duration-(--t-input) ease-standard",
        pressed ? "border-cta bg-cta text-cta-fg" : "border-edge text-ink-2 hover:border-ink-2 hover:text-ink",
      )}
    >
      {children}
    </button>
  );
}
