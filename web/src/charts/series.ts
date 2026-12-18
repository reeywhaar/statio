import type { EventType, Stats, Step } from "@app/api/types";
import type { Zone } from "@app/zone";

/** One line of the chart: visitors, or an event type's events, a value for each bucket. */
export type Series = {
  id: string;
  name: string;
  /** A CSS color: a palette slot's variable, or the visitors' ink. */
  color: string;
  values: number[];
};

/** The visitors' line's id: a colon is in no slug, so no type can be it. */
export const visitorsId = ":visitors";

/** The palette's slots, --color-series-1 to --color-series-12 in main.css. */
export const paletteSize = 12;

/** A type's color by its number; a number the palette has no slot for is gray. */
export function colorOf(n: number): string {
  return Number.isInteger(n) && n >= 1 && n <= paletteSize
    ? `var(--color-series-${n})`
    : "var(--color-faint)";
}

/**
 * The zone a chart by step is labelled in: an hour is the same stretch of time in any zone, so the
 * hours are the reader's; a day is not, and the server counts days and months by UTC's midnight,
 * so they stay UTC's.
 */
export function chartZone(step: Step, zone: Zone): Zone {
  return step === "hour" ? zone : "utc";
}

/** Where the bucket after one starts: an hour, a day, or a calendar month on, in UTC. */
function next(at: number, step: Step): number {
  if (step === "hour") return at + 3600;
  if (step === "day") return at + 86400;
  const d = new Date(at * 1000);
  return Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1) / 1000;
}

/**
 * The start of every bucket from from up to to, not included. most only stops a mistaken span
 * running away: all time by month is a few hundred at the very most.
 */
export function bucketStarts(
  from: number,
  to: number,
  step: Step,
  most = 2000,
): number[] {
  const out: number[] = [];
  for (let at = from; at < to && out.length < most; at = next(at, step)) {
    out.push(at);
  }
  return out;
}

/**
 * The chart's buckets and its lines: visitors, then each type in the order the types were made,
 * which is the order of their tiles. A bucket the answer left out is one with nothing in it, so
 * the lines are drawn through zero there rather than across it; where the answer's buckets are not
 * the ones its period steps through, they are drawn as they came.
 */
export function buildSeries(
  stats: Stats,
  types: readonly EventType[],
): { times: number[]; series: Series[] } {
  const byAt = new Map(stats.buckets.map((b) => [b.at, b]));
  const stepped = bucketStarts(stats.from, stats.to, stats.step);
  const fits = stats.buckets.every((b) => stepped.includes(b.at));
  const times =
    fits && stepped.length > 0 ? stepped : stats.buckets.map((b) => b.at);
  return {
    times,
    series: [
      {
        id: visitorsId,
        name: "Visitors",
        color: "var(--color-visitors)",
        values: times.map((at) => byAt.get(at)?.visitors ?? 0),
      },
      ...types.map((t) => ({
        id: t.slug,
        name: t.label,
        color: colorOf(t.color),
        values: times.map((at) => byAt.get(at)?.types[t.slug] ?? 0),
      })),
    ],
  };
}

/**
 * The first palette color no type has, for a new one; the first when every one is taken. The
 * server picks the same when a type is made without one; the dialog shows it chosen.
 */
export function firstFree(types: readonly EventType[]): number {
  const taken = new Set(types.map((t) => t.color));
  for (let n = 1; n <= paletteSize; n++) if (!taken.has(n)) return n;
  return 1;
}
