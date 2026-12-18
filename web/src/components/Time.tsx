import { dayIn, timeIn } from "@app/format";
import { useZone, zoneName } from "@app/zone";

/** How much of a moment is written: all of it, to the second; its day; or its time of day. */
export type TimeFormat = "moment" | "day" | "time";

/**
 * A moment in the zone the user reads the dashboard's times in, UTC or their browser's own, drawn
 * again when they switch: 2026-11-15 22:05:09, 2026-11-15 or 22:05:09, with the zone's short name
 * after it when withZone, and the whole of it on hover either way.
 */
export function Time({
  at,
  format = "moment",
  withZone = false,
  className,
}: {
  /** Unix seconds. */
  at: number;
  format?: TimeFormat;
  /** The zone's name after it, as UTC or EST. */
  withZone?: boolean;
  className?: string;
}) {
  const zone = useZone();
  const whole = timeIn(at, zone);
  const name = zoneName(zone, at);
  return (
    <time
      dateTime={new Date(at * 1000).toISOString()}
      title={`${whole} ${name}`}
      className={className}
    >
      {format === "day"
        ? dayIn(at, zone)
        : format === "time"
          ? whole.slice(11)
          : whole}
      {withZone ? (
        <>
          {" "}
          <span className="text-faint">{name}</span>
        </>
      ) : null}
    </time>
  );
}
