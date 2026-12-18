import { useRef, useState } from "react";

import { useWidth } from "@app/charts/LineChart";
import { ticks } from "@app/charts/scale";
import { clockIn, counted } from "@app/format";
import { useZone, zoneName } from "@app/zone";

/**
 * The events of each of the last thirty minutes, a column each, the latest at the right. The
 * pointer over one says its minute and its count; the latest minute is still filling.
 */
export function MinuteBars({
  minutes,
  height = 96,
}: {
  minutes: { at: number; events: number }[];
  height?: number;
}) {
  const box = useRef<HTMLDivElement>(null);
  const width = useWidth(box);
  const [at, setAt] = useState<number | null>(null);
  // A minute is the same in any zone: they are the reader's.
  const zone = useZone();
  const n = minutes.length;
  const yTicks = ticks(0, Math.max(0, ...minutes.map((m) => m.events)), 2);
  const hi = yTicks[yTicks.length - 1] || 1;
  const top = 4;
  const bottom = 18;
  const plotH = height - top - bottom;
  const band = width / Math.max(1, n);
  const barW = Math.max(2, Math.min(18, band - 2));
  const picked = at === null ? null : minutes[at];

  return (
    <div ref={box} className="relative">
      <svg
        width={width}
        height={height}
        className="block"
        role="img"
        aria-label={`Events in each of the last ${n} minutes`}
      >
        <line
          x1={0}
          x2={width}
          y1={top + plotH}
          y2={top + plotH}
          className="stroke-axis"
          shapeRendering="crispEdges"
        />
        {minutes.map((m, i) => {
          const h = (m.events / hi) * plotH;
          return (
            <rect
              key={m.at}
              x={band * i + (band - barW) / 2}
              y={top + plotH - h}
              width={barW}
              height={h}
              rx={2}
              className={
                at === null || at === i ? "fill-brand" : "fill-brand opacity-40"
              }
            />
          );
        })}
        {n > 0 ? (
          <>
            <text x={0} y={height - 4} className="fill-faint text-[11px]">
              {clockIn(minutes[0]!.at, zone)}
            </text>
            <text
              x={width}
              y={height - 4}
              textAnchor="end"
              className="fill-faint text-[11px]"
            >
              {clockIn(minutes[n - 1]!.at, zone)} {zoneName(zone)}
            </text>
          </>
        ) : null}
        <rect
          x={0}
          y={top}
          width={width}
          height={plotH}
          fill="transparent"
          onPointerMove={(e) => {
            const r = e.currentTarget.getBoundingClientRect();
            setAt(
              Math.min(
                n - 1,
                Math.max(0, Math.floor((e.clientX - r.left) / band)),
              ),
            );
          }}
          onPointerLeave={() => setAt(null)}
        />
      </svg>
      {picked ? (
        <div className="pointer-events-none absolute top-0 right-0 rounded-md border border-line bg-bg px-2 py-1 text-xs shadow-sm tabular-nums">
          {clockIn(picked.at, zone)} {zoneName(zone)}:{" "}
          {counted(picked.events, "event", "events")}
        </div>
      ) : null}
    </div>
  );
}
