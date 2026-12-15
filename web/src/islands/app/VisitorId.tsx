import type { Badge } from "@app/api/types";

/**
 * A visitor as the lists and the log show them: the end of their UUID with the part left out a
 * dimmed "…", the whole id on hover, and after it a badge for each value of their data the
 * project shows, their name or their type. Twelve hex digits tell visitors apart; the
 * thirty-six of a UUID are noise.
 */
export function VisitorId({
  id,
  badges,
  inline = false,
}: {
  id: string;
  badges?: Badge[];
  /** The badges after the id on its line, rather than on a line under it. */
  inline?: boolean;
}) {
  const last = id.split("-").at(-1) ?? id;
  const short = (
    <span
      title={id}
      className="inline-flex shrink-0 items-center rounded bg-fill px-1.5 font-mono text-xs leading-5"
    >
      {last !== id ? <span className="text-axis">…</span> : null}
      {last}
    </span>
  );
  if (!badges?.length) return short;
  // The data on a line of its own under the id, so the ids stay one column down a list.
  return (
    <span
      className={`inline-flex gap-1 ${inline ? "items-center" : "max-w-full flex-col items-start"}`}
    >
      {short}
      <span className="flex gap-1 whitespace-nowrap">
        {badges.map((b) => (
          <span
            key={b.key}
            title={`${b.key}: ${b.value}`}
            className="inline-flex max-w-48 items-center rounded border border-line px-1.5 text-xs leading-[18px]"
          >
            <span className="truncate">
              <span className="text-faint">{b.key}:</span>
              {b.value}
            </span>
          </span>
        ))}
      </span>
    </span>
  );
}
