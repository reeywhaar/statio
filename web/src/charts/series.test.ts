import { describe, expect, it } from "vitest";

import type { EventType, Stats } from "@app/api/types";
import {
  bucketStarts,
  buildSeries,
  chartZone,
  colorOf,
  firstFree,
  visitorsId,
} from "@app/charts/series";

const day = 86400;
const from = Date.UTC(2026, 11, 9) / 1000;

const type = (slug: string, color: number): EventType => ({
  id: `ty_${slug}`,
  slug,
  label: slug === "pageview" ? "Page views" : "Plays",
  color,
  created: from,
  events: 0,
  lastEvent: 0,
});

const types = [type("pageview", 1), type("play", 3)];

const stats = (over: Partial<Stats>): Stats => ({
  period: "7d",
  from,
  to: from + 7 * day,
  step: "day",
  totals: { visitors: 0, bots: 0, types: {} },
  buckets: [],
  ...over,
});

describe("the chart's lines", () => {
  it("are visitors, then each type in the order the types were made, in its color", () => {
    const { series } = buildSeries(stats({}), types);
    expect(series.map((s) => [s.id, s.name, s.color])).toEqual([
      [visitorsId, "Visitors", "var(--color-visitors)"],
      ["pageview", "Page views", "var(--color-series-1)"],
      ["play", "Plays", "var(--color-series-3)"],
    ]);
  });

  it("go through zero where a bucket was left out, or a type had none in one", () => {
    const { times, series } = buildSeries(
      stats({
        buckets: [
          { at: from, visitors: 5, types: { pageview: 9, play: 1 } },
          { at: from + 2 * day, visitors: 3, types: { pageview: 4 } },
        ],
      }),
      types,
    );
    expect(times).toHaveLength(7);
    expect(times[2]).toBe(from + 2 * day);
    expect(series[0]!.values).toEqual([5, 0, 3, 0, 0, 0, 0]);
    expect(series[1]!.values).toEqual([9, 0, 4, 0, 0, 0, 0]);
    expect(series[2]!.values).toEqual([1, 0, 0, 0, 0, 0, 0]);
  });

  it("are drawn through the buckets as they came when they are not the period's steps", () => {
    const { times, series } = buildSeries(
      stats({
        buckets: [
          { at: from + 3600, visitors: 1, types: {} },
          { at: from + 3600 + day, visitors: 2, types: {} },
        ],
      }),
      types,
    );
    expect(times).toEqual([from + 3600, from + 3600 + day]);
    expect(series[0]!.values).toEqual([1, 2]);
  });

  it("leave out a type the answer counts that the project no longer has", () => {
    const { series } = buildSeries(
      stats({ buckets: [{ at: from, visitors: 1, types: { gone: 7 } }] }),
      types,
    );
    expect(series.map((s) => s.id)).not.toContain("gone");
  });
});

describe("a chart's zone", () => {
  it("is the reader's by the hour, and UTC's by the day and month, as the server counts them", () => {
    expect(chartZone("hour", "local")).toBe("local");
    expect(chartZone("day", "local")).toBe("utc");
    expect(chartZone("month", "local")).toBe("utc");
    expect(chartZone("hour", "utc")).toBe("utc");
  });
});

describe("buckets", () => {
  it("step by the hour and the day", () => {
    expect(bucketStarts(from, from + 3 * 3600, "hour")).toEqual([
      from,
      from + 3600,
      from + 7200,
    ]);
    expect(bucketStarts(from, from + 2 * day, "day")).toEqual([
      from,
      from + day,
    ]);
  });

  // Months are 28 to 31 days, so a month is not a number of seconds.
  it("step by calendar month, across a year's end", () => {
    const nov = Date.UTC(2026, 10, 1) / 1000;
    const feb = Date.UTC(2027, 1, 1) / 1000;
    expect(
      bucketStarts(nov, feb, "month").map((at) =>
        new Date(at * 1000).toISOString().slice(0, 10),
      ),
    ).toEqual(["2026-11-01", "2026-12-01", "2027-01-01"]);
  });
});

describe("a type's color", () => {
  it("is its palette slot, and gray for a number the palette has none for", () => {
    expect(colorOf(12)).toBe("var(--color-series-12)");
    expect(colorOf(13)).toBe("var(--color-faint)");
    expect(colorOf(0)).toBe("var(--color-faint)");
  });

  it("for a new type is the first no other type has", () => {
    expect(firstFree([type("a", 1), type("b", 2), type("c", 4)])).toBe(3);
    expect(firstFree([])).toBe(1);
  });
});
