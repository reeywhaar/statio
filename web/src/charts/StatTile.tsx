import { Key } from "@app/charts/LineChart";

/**
 * A headline number with its line's color: what it counts, how many, and how many bots there
 * were beside it. Pressing it turns its line off and on, which aria-pressed says, and the number
 * dims with the line it stands for.
 */
export function StatTile({
  label,
  value,
  note,
  color,
  shown,
  onToggle,
}: {
  label: string;
  value: string;
  /** Under the number: how many were bots. */
  note?: string;
  color: string;
  /** Whether its line is drawn. */
  shown: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      aria-pressed={shown}
      title={
        shown ? `Hide ${label} on the chart` : `Show ${label} on the chart`
      }
      onClick={onToggle}
      className="flex min-w-0 flex-col gap-1 rounded-lg border border-line bg-bg px-3 py-2 text-left hover:border-axis sm:px-4 sm:py-3"
    >
      <span className="flex min-w-0 items-center gap-1.5 text-sm text-muted">
        <span className={shown ? "" : "opacity-30"}>
          <Key color={color} />
        </span>
        <span className="truncate">{label}</span>
      </span>
      <span
        className={`text-2xl font-semibold tabular-nums ${shown ? "" : "text-faint"}`}
      >
        {value}
      </span>
      <span className="min-h-4 text-xs text-faint tabular-nums">{note}</span>
    </button>
  );
}
