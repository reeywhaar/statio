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
  wrap = false,
}: {
  id: string;
  badges?: Badge[];
  /** The badges after the id on its line, rather than on a line under it. */
  inline?: boolean;
  /**
   * With inline: what does not fit goes on to the next line, for a box with room to spare
   * rather than a row that scrolls sideways.
   */
  wrap?: boolean;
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
  // Unless inline, the data on a line of its own under the id, so the ids stay one column down a list.
  return (
    <span
      className={`inline-flex gap-1 ${inline ? `items-center ${wrap ? "max-w-full flex-wrap" : ""}` : "max-w-full flex-col items-start"}`}
    >
      {short}
      <span
        // To wrap, each badge is one of the line's own, and goes to the next on its own.
        className={wrap ? "contents" : "flex gap-1 whitespace-nowrap"}
      >
        {badges.map((b) =>
          b.value ? (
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
          ) : (
            // No value, which only the badges' preview has, for a key not sent yet: the key in
            // a dashed box, where its value will be.
            <span
              key={b.key}
              title={`${b.key}: not sent yet`}
              className="inline-flex max-w-48 items-center rounded border border-dashed border-faint/60 px-1.5 text-xs leading-[18px] text-faint"
            >
              <span className="truncate">{b.key}</span>
            </span>
          ),
        )}
      </span>
    </span>
  );
}
