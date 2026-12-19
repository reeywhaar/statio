import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
  type RefObject,
} from "react";

import type { Step } from "@app/api/types";
import { labelled, ticks } from "@app/charts/scale";
import { visitorsId, type Series } from "@app/charts/series";
import { bucketName, bucketTick, count, full } from "@app/format";
import { zoneName, type Zone } from "@app/zone";

/**
 * Lines over the period's buckets, one for each series given, on one axis of counts from zero,
 * or bars: each bucket a column of visitors and beside it the event types stacked in one, since
 * events of every type add up and visitors are of another kind. The pointer over a bucket, or
 * the arrow keys, pick it: a rule and a dot on each line, or its columns alone at full strength,
 * and a readout of every series' number there, visitors first. The table beside it is the other
 * way to read the same numbers.
 */
export function LineChart({
  label,
  times,
  step,
  zone,
  series,
  bars = false,
  height = 200,
}: {
  label: string;
  times: number[];
  step: Step;
  /** The zone the buckets are labelled in. */
  zone: Zone;
  series: Series[];
  bars?: boolean;
  height?: number;
}) {
  const box = useRef<HTMLDivElement>(null);
  const width = useWidth(box);
  const [at, setAt] = useState<number | null>(null);
  // A focus that follows a press is the pointer's; one with none is the keyboard's, which picks
  // the latest bucket of its own accord.
  const pressed = useRef(false);

  const n = times.length;
  // As bars, the event types stack into one column and visitors stand beside it: the axis
  // reaches the taller of the two.
  const visitors = series.find((s) => s.id === visitorsId);
  const stacked = series.filter((s) => s.id !== visitorsId);
  const all = bars
    ? [
        ...(visitors?.values ?? []),
        ...times.map((_, i) =>
          stacked.reduce((sum, s) => sum + (s.values[i] ?? 0), 0),
        ),
      ]
    : series.flatMap((s) => s.values);
  const { ticks: yTicks, hi, left } = valueScale(Math.max(0, ...all));
  const right = 12;
  const top = 8;
  const bottom = 22;
  const plotW = Math.max(10, width - left - right);
  const plotH = height - top - bottom;
  const band = plotW / Math.max(1, n);
  const x = (i: number) => left + band * i + band / 2;
  const y = (v: number) => top + plotH - (v / hi) * plotH;
  const xLabels = labelled(n, Math.max(2, Math.floor(plotW / 72)));
  // A bucket's columns fill most of its band, a gap either side and between them, and are a
  // pixel wide at least.
  const group = Math.max(1, band * 0.8);
  const columns = (visitors ? 1 : 0) + (stacked.length ? 1 : 0);
  const between = columns > 1 ? Math.min(3, group * 0.12) : 0;
  const colW = Math.max(1, (group - between) / Math.max(1, columns));
  const round = Math.min(3, colW / 3);
  const clip = useId();

  const indexAt = (e: PointerEvent<SVGRectElement>) => {
    const r = e.currentTarget.getBoundingClientRect();
    const i = Math.floor((e.clientX - r.left) / band);
    return Math.min(n - 1, Math.max(0, i));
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

  const picked = at === null || at >= n ? null : at;
  const readout =
    picked === null
      ? []
      : series
          .map((s) => ({ s, v: s.values[picked] ?? 0 }))
          // Visitors first, always: the one line that is not an event type. Then the types,
          // the most first.
          .toSorted(
            (a, b) =>
              Number(b.s.id === visitorsId) - Number(a.s.id === visitorsId) ||
              b.v - a.v,
          );
  // Above the plot, kept inside the chart's width, over the bucket it reads.
  const tipW = 176;
  const tipLeft =
    picked === null
      ? 0
      : Math.min(Math.max(0, x(picked) - tipW / 2), Math.max(0, width - tipW));

  return (
    <div
      ref={box}
      className="relative rounded-md outline-offset-2 select-none focus-visible:outline-2 focus-visible:outline-brand"
      tabIndex={0}
      role="group"
      aria-label={`${label}. Arrow keys move from one ${step} to the next.`}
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
        <ValueGrid ticks={yTicks} y={y} from={left} to={left + plotW} />
        {times.map((t, i) =>
          xLabels.has(i) ? (
            <text
              key={t}
              x={x(i)}
              y={top + plotH + 16}
              textAnchor="middle"
              className="fill-faint text-[11px] tabular-nums"
            >
              {bucketTick(t, step, zone)}
            </text>
          ) : null,
        )}
        {bars
          ? times.map((_, i) => {
              const x0 = x(i) - group / 2;
              const xs = visitors ? x0 + colW + between : x0;
              const total = stacked.reduce(
                (sum, s) => sum + (s.values[i] ?? 0),
                0,
              );
              let base = 0;
              return (
                <g key={i} opacity={picked === null || picked === i ? 1 : 0.4}>
                  {visitors && (visitors.values[i] ?? 0) > 0 ? (
                    <path
                      d={roundedTop(
                        x0,
                        y(visitors.values[i]!),
                        colW,
                        top + plotH - y(visitors.values[i]!),
                        round,
                      )}
                      style={{ fill: visitors.color }}
                    />
                  ) : null}
                  {total > 0 ? (
                    <>
                      <clipPath id={`${clip}-${i}`}>
                        <path
                          d={roundedTop(
                            xs,
                            y(total),
                            colW,
                            top + plotH - y(total),
                            round,
                          )}
                        />
                      </clipPath>
                      <g clipPath={`url(#${clip}-${i})`}>
                        {stacked.map((s, k) => {
                          const v = s.values[i] ?? 0;
                          if (v <= 0) return null;
                          const y0 = y(base);
                          base += v;
                          const y1 = y(base);
                          // A gap of the card between one type and the next, taken from the
                          // upper, where both are tall enough to keep one.
                          const gap =
                            k > 0 && base > v && y0 - y1 > 3 ? 1.5 : 0;
                          return (
                            <rect
                              key={s.id}
                              x={xs}
                              y={y1}
                              width={colW}
                              height={Math.max(0, y0 - y1 - gap)}
                              style={{ fill: s.color }}
                            />
                          );
                        })}
                      </g>
                    </>
                  ) : null}
                </g>
              );
            })
          : null}
        {!bars && picked !== null ? (
          <line
            x1={x(picked)}
            x2={x(picked)}
            y1={top}
            y2={top + plotH}
            className="stroke-axis"
            strokeWidth={1}
            shapeRendering="crispEdges"
          />
        ) : null}
        {(bars ? [] : series).map((s) => (
          <path
            key={s.id}
            d={line(s.values, x, y)}
            fill="none"
            strokeWidth={2}
            strokeLinejoin="round"
            strokeLinecap="round"
            style={{ stroke: s.color }}
          />
        ))}
        {/* One bucket has no line to draw between, so its points stand alone. */}
        {n === 1 && !bars
          ? series.map((s) => (
              <circle
                key={s.id}
                cx={x(0)}
                cy={y(s.values[0] ?? 0)}
                r={4}
                style={{ fill: s.color }}
              />
            ))
          : null}
        {picked !== null && !bars
          ? series.map((s) => (
              <circle
                key={s.id}
                cx={x(picked)}
                cy={y(s.values[picked] ?? 0)}
                r={4}
                strokeWidth={2}
                className="stroke-bg"
                style={{ fill: s.color }}
              />
            ))
          : null}
        <rect
          x={left}
          y={top}
          width={plotW}
          height={plotH}
          fill="transparent"
          onPointerMove={(e) => setAt(indexAt(e))}
          onPointerDown={(e) => setAt(indexAt(e))}
          onPointerLeave={(e) => {
            if (e.pointerType === "mouse") setAt(null);
          }}
        />
      </svg>
      {picked !== null ? (
        <div
          className="pointer-events-none absolute z-10 rounded-md border border-line bg-bg px-2.5 py-1.5 text-xs shadow-sm"
          style={{ left: tipLeft, bottom: height - top + 4, width: tipW }}
        >
          <div className="mb-1 text-muted tabular-nums">
            {bucketName(times[picked]!, step, zone)}
            {step === "month" ? "" : ` ${zoneName(zone, times[picked])}`}
          </div>
          <ul className="flex flex-col gap-0.5">
            {readout.map(({ s, v }) => (
              <li key={s.id} className="flex items-center gap-1.5">
                <Key color={s.color} />
                <span className="min-w-0 flex-1 truncate text-muted">
                  {s.name}
                </span>
                <span className="font-semibold text-fg tabular-nums">
                  {full(v)}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      <p className="sr-only" aria-live="polite">
        {picked !== null
          ? `${bucketName(times[picked]!, step, zone)}: ${readout.map(({ s, v }) => `${s.name} ${full(v)}`).join(", ")}`
          : ""}
      </p>
    </div>
  );
}

/** A column from y down h, its top corners rounded by r. */
function roundedTop(
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
): string {
  const c = Math.max(0, Math.min(r, w / 2, h));
  return `M${x},${y + h}V${y + c}Q${x},${y} ${x + c},${y}H${x + w - c}Q${x + w},${y} ${x + w},${y + c}V${y + h}Z`;
}

/** A square of a line's color: a stroke as thin as a line is too little of a color to tell by. */
export function Key({ color }: { color: string }) {
  return (
    <svg width={8} height={8} className="shrink-0" aria-hidden="true">
      <rect width={8} height={8} rx={2} style={{ fill: color }} />
    </svg>
  );
}

function line(
  values: number[],
  x: (i: number) => number,
  y: (v: number) => number,
): string {
  return values
    .map(
      (v, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(v).toFixed(1)}`,
    )
    .join("");
}

/** How wide a box is, as it changes. */
/**
 * A chart's scale of counts: about four round steps from 0 to the first past the highest, the
 * top of them, and the width of the column their words take at the plot's left. Live's minutes
 * are scaled as the dashboard's chart is, so the two read alike.
 */
export function valueScale(highest: number): {
  ticks: number[];
  hi: number;
  left: number;
} {
  const out = ticks(0, Math.max(0, highest), 4, true);
  return {
    ticks: out,
    hi: out[out.length - 1] || 1,
    left: Math.max(...out.map((t) => count(t).length)) * 7 + 12,
  };
}

/** A line across the plot at each step of the scale, said at its left: the one at 0 the axis. */
export function ValueGrid({
  ticks: at,
  y,
  from,
  to,
}: {
  ticks: number[];
  y: (v: number) => number;
  from: number;
  to: number;
}) {
  return at.map((t) => (
    <g key={t}>
      <line
        x1={from}
        x2={to}
        y1={y(t)}
        y2={y(t)}
        className={t === 0 ? "stroke-axis" : "stroke-grid"}
        strokeWidth={1}
        shapeRendering="crispEdges"
      />
      <text
        x={from - 8}
        y={y(t)}
        dy="0.32em"
        textAnchor="end"
        className="fill-faint text-[11px] tabular-nums"
      >
        {count(t)}
      </text>
    </g>
  ));
}

export function useWidth(box: RefObject<HTMLDivElement | null>): number {
  const [width, setWidth] = useState(640);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    setWidth(el.clientWidth || 640);
    const watch = new ResizeObserver(([entry]) => {
      if (entry) setWidth(Math.round(entry.contentRect.width));
    });
    watch.observe(el);
    return () => watch.disconnect();
  }, [box]);
  return width;
}
