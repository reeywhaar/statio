/**
 * Times, counts and names as a person reads them. Times arrive as Unix seconds. Dates are written
 * as ISO 8601 writes them whatever the locale. The dashboard's days and months are UTC's, the
 * same day for everybody who looks; its other times, its hours and Live's minutes among them, are
 * in the zone its reader chose, UTC or their browser's own; and everything else is in the
 * browser's own zone.
 */

import type { Step } from "@app/api/types";
import type { Zone } from "@app/zone";

export const two = (n: number) => String(n).padStart(2, "0");

const whole = new Intl.NumberFormat("en-US", { maximumFractionDigits: 0 });
const compact = new Intl.NumberFormat("en-US", {
  notation: "compact",
  maximumFractionDigits: 1,
});

/** A count in full, for a table's column and a tile: 12,345. */
export function full(n: number): string {
  return whole.format(n);
}

/** A count in full under ten thousand, and compact above: 1,284 / 12.9K / 4.2M. */
export function count(n: number): string {
  return Math.abs(n) < 10_000 ? whole.format(n) : compact.format(n);
}

/** A count and what it counts, one or many: 1 event, 2 events. */
export function counted(n: number, one: string, many: string): string {
  return `${full(n)} ${n === 1 ? one : many}`;
}

const units: [number, string][] = [
  [7 * 86400, "w"],
  [86400, "d"],
  [3600, "h"],
  [60, "m"],
  [1, "s"],
];

/** A span of seconds, in its two largest units: "1d 4h", "12m", "45s". */
export function span(seconds: number): string {
  if (seconds <= 0) return "0s";
  const parts: string[] = [];
  let left = Math.round(seconds);
  for (const [length, unit] of units) {
    if (left >= length) {
      parts.push(`${Math.floor(left / length)}${unit}`);
      left %= length;
    }
    if (parts.length === 2) break;
  }
  return parts.join(" ");
}

/** How long ago, roughly: "just now", "5m ago", "3h ago", "2d ago". */
export function ago(at: number, now = Date.now() / 1000): string {
  const d = now - at;
  if (d < 45) return "just now";
  return `${span(d).split(" ")[0]} ago`;
}

/** How long until, roughly: "in 3h". */
export function until(at: number, now = Date.now() / 1000): string {
  const d = at - now;
  if (d <= 0) return "now";
  return `in ${span(d).split(" ")[0]}`;
}

/** A moment in the browser's zone: 2026-11-15 22:05. */
export function dateTime(at: number): string {
  const d = new Date(at * 1000);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())} ${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** A moment's year, month, day, hour, minute and second in a zone. */
function fields(at: number, zone: Zone) {
  const d = new Date(at * 1000);
  return zone === "utc"
    ? {
        y: d.getUTCFullYear(),
        mo: d.getUTCMonth() + 1,
        d: d.getUTCDate(),
        h: d.getUTCHours(),
        mi: d.getUTCMinutes(),
        s: d.getUTCSeconds(),
      }
    : {
        y: d.getFullYear(),
        mo: d.getMonth() + 1,
        d: d.getDate(),
        h: d.getHours(),
        mi: d.getMinutes(),
        s: d.getSeconds(),
      };
}

/** A day in a zone: 2026-11-15. */
export function dayIn(at: number, zone: Zone): string {
  const f = fields(at, zone);
  return `${f.y}-${two(f.mo)}-${two(f.d)}`;
}

/** A minute in a zone: 22:05. */
export function clockIn(at: number, zone: Zone): string {
  const f = fields(at, zone);
  return `${two(f.h)}:${two(f.mi)}`;
}

/** A moment in a zone, to the second, as the log has it: 2026-11-15 22:05:09. */
export function timeIn(at: number, zone: Zone): string {
  return `${dayIn(at, zone)} ${clockIn(at, zone)}:${two(fields(at, zone).s)}`;
}

/** A bucket on an axis, short: 14:00, 11-15, 2026-11. */
export function bucketTick(at: number, step: Step, zone: Zone): string {
  const f = fields(at, zone);
  if (step === "hour") return clockIn(at, zone);
  if (step === "day") return `${two(f.mo)}-${two(f.d)}`;
  return `${f.y}-${two(f.mo)}`;
}

/** A bucket in full, for its readout and its table row: 2026-11-15 14:00, Sun 2026-11-15, 2026-11. */
export function bucketName(at: number, step: Step, zone: Zone): string {
  if (step === "hour") return `${dayIn(at, zone)} ${clockIn(at, zone)}`;
  if (step === "day") {
    const weekday = new Date(at * 1000).toLocaleDateString("en-US", {
      weekday: "short",
      timeZone: zone === "utc" ? "UTC" : undefined,
    });
    return `${weekday} ${dayIn(at, zone)}`;
  }
  return bucketTick(at, step, zone);
}

let regions: Intl.DisplayNames | undefined;

/** A country's name from its ISO code, in the reader's words; "unknown" and "" are Unknown. */
export function country(code: string): string {
  if (!code || code === "unknown") return "Unknown";
  try {
    regions ??= new Intl.DisplayNames(undefined, { type: "region" });
    return regions.of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}

/**
 * A visitor by the last part of their UUID, which is the part that tells two apart at a glance:
 * …2b1c4d5e6f70. The whole id goes in a title beside it.
 */
export function visitorShort(id: string): string {
  const last = id.split("-").at(-1) ?? id;
  return last === id ? id : `…${last}`;
}

/** Whether a link can be opened: one made absolute when it arrived. */
export function openable(link: string | undefined): link is string {
  return !!link && /^https?:\/\//i.test(link);
}

/** Whether a visitor filter names one visitor, by their whole id, rather than a part of ids. */
export function wholeVisitor(id: string): boolean {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(
    id,
  );
}
