import { describe, expect, it } from "vitest";

import {
  bucketName,
  bucketTick,
  count,
  counted,
  country,
  openable,
  utcTime,
  visitorShort,
} from "@app/format";

// 2026-12-13 14:00 UTC, a Sunday.
const at = Date.UTC(2026, 11, 13, 14) / 1000;

describe("numbers", () => {
  it("say one or many of what they count", () => {
    expect(counted(1, "event", "events")).toBe("1 event");
    expect(counted(1200, "event", "events")).toBe("1,200 events");
  });

  it("are in full under ten thousand and compact above", () => {
    expect(count(1284)).toBe("1,284");
    expect(count(12_900)).toBe("12.9K");
  });
});

// Whatever zone the test runs in: the dashboard's times are UTC.
describe("the dashboard's times", () => {
  it("are UTC, to the second in the log", () => {
    expect(utcTime(at + 9)).toBe("2026-12-13 14:00:09");
  });

  it("name a bucket short on an axis and in full in its readout", () => {
    expect(bucketTick(at, "hour")).toBe("14:00");
    expect(bucketTick(at, "day")).toBe("12-13");
    expect(bucketTick(at, "month")).toBe("2026-12");
    expect(bucketName(at, "hour")).toBe("2026-12-13 14:00");
    expect(bucketName(at, "day")).toBe("Sun 2026-12-13");
  });
});

describe("names", () => {
  it("say a visitor by the last part of their id", () => {
    expect(visitorShort("0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70")).toBe(
      "…2b1c4d5e6f70",
    );
    expect(visitorShort("plain")).toBe("plain");
  });

  it("say a country by its name, and unknown as Unknown", () => {
    expect(country("DE")).toMatch(/Germany/);
    expect(country("unknown")).toBe("Unknown");
  });

  it("open only a link made absolute", () => {
    expect(openable("https://example.com/a")).toBe(true);
    expect(openable("/posts/hello")).toBe(false);
    expect(openable("")).toBe(false);
  });
});
