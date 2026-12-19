import {
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from "react";

import { useWidth, ValueGrid, valueScale } from "@app/charts/LineChart";
import { clockIn, counted } from "@app/format";
import { useZone, zoneName } from "@app/zone";

/**
 * The events of each of the last thirty minutes, a column each, the latest at the right, on the
 * dashboard chart's scale: round steps from 0 to past the busiest minute, a line and its count
 * at each, so a column reads against them without a pointer. The pointer over one says its minute and its count, as
 * does a tap, which holds until a tap elsewhere, as the line chart's does; the latest minute is
 * still filling.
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
  // A focus that follows a press is the pointer's; one with none is the keyboard's, which picks
  // the latest minute of its own accord.
  const pressed = useRef(false);
  // A minute is the same in any zone: they are the reader's.
  const zone = useZone();
  const n = minutes.length;
  const max = Math.max(0, ...minutes.map((m) => m.events));
  const { ticks: yTicks, hi, left } = valueScale(max);
  // Room above the plot for the top step's words, centred on its line.
  const top = 8;
  const bottom = 18;
  const plotH = height - top - bottom;
  const plotW = Math.max(0, width - left);
  const band = plotW / Math.max(1, n);
  const barW = Math.max(2, Math.min(18, band - 2));
  const picked = at === null || at >= n ? null : minutes[at];
  // Above the plot, over the bar it reads, kept inside the chart's width, as the line chart's is:
  // its width is measured before it is painted, its words being as long as they are.
  const tip = useRef<HTMLDivElement>(null);
  const [tipW, setTipW] = useState(0);
  const readout = picked
    ? `${clockIn(picked.at, zone)} ${zoneName(zone)}: ${counted(picked.events, "event", "events")}`
    : "";
  useLayoutEffect(() => {
    setTipW(tip.current?.offsetWidth ?? 0);
  }, [readout]);
  const tipLeft =
    at === null
      ? 0
      : Math.min(
          Math.max(0, left + band * at + band / 2 - tipW / 2),
          Math.max(0, width - tipW),
        );

  const indexAt = (e: PointerEvent<SVGRectElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    return Math.min(
      n - 1,
      Math.max(0, Math.floor((e.clientX - r.left) / band)),
    );
  };

  const keys = (e: KeyboardEvent<HTMLDivElement>) => {
    const moves: Record<string, number> = {
      ArrowLeft: -1,
      ArrowRight: 1,
      Home: -n,
      End: n,
    };
    const move = moves[e.key];
    if (move === undefined || n === 0) return;
    e.preventDefault();
    setAt((i) => Math.min(n - 1, Math.max(0, (i ?? n - 1) + move)));
  };

  return (
    // Not selectable: a long press would select the clock's words rather than read a minute.
    <div
      ref={box}
      className="relative rounded-md outline-offset-2 select-none focus-visible:outline-2 focus-visible:outline-brand"
      tabIndex={0}
      role="group"
      aria-label={`Events in each of the last ${n} minutes${max > 0 ? `, at most ${counted(max, "event", "events")} in one` : ""}. Arrow keys move from one minute to the next.`}
      onKeyDown={keys}
      onPointerDownCapture={() => {
        pressed.current = true;
      }}
      onFocus={() => {
        if (pressed.current) return;
        setAt((i) => i ?? (n > 0 ? n - 1 : null));
      }}
      onBlur={() => {
        pressed.current = false;
        setAt(null);
      }}
    >
      <svg width={width} height={height} className="block" aria-hidden="true">
        <ValueGrid
          ticks={yTicks}
          y={(v) => top + plotH - (v / hi) * plotH}
          from={left}
          to={width}
        />
        {minutes.map((m, i) => {
          const h = (m.events / hi) * plotH;
          return (
            <rect
              key={m.at}
              x={left + band * i + (band - barW) / 2}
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
            <text x={left} y={height - 4} className="fill-faint text-[11px]">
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
          x={left}
          y={top}
          width={plotW}
          height={plotH}
          fill="transparent"
          onPointerMove={(e) => setAt(indexAt(e))}
          onPointerDown={(e) => setAt(indexAt(e))}
          // A finger leaves as it lifts: the minute it tapped stays until a tap elsewhere.
          onPointerLeave={(e) => {
            if (e.pointerType === "mouse") setAt(null);
          }}
        />
      </svg>
      {picked ? (
        <div
          ref={tip}
          className="pointer-events-none absolute z-10 rounded-md border border-line bg-bg px-2 py-1 text-xs whitespace-nowrap shadow-sm tabular-nums"
          style={{ left: tipLeft, bottom: height - top + 4 }}
        >
          {readout}
        </div>
      ) : null}
    </div>
  );
}
