import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  bucketName,
  bucketTick,
  count,
  counted,
  country,
  clockIn,
  dayIn,
  openable,
  timeIn,
  visitorShort,
} from "@app/format";
import { zoneName } from "@app/zone";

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

// Whatever zone the test runs in: read in UTC, the dashboard's times are UTC's.
describe("the dashboard's times in UTC", () => {
  it("are UTC, to the second in the log", () => {
    expect(timeIn(at + 9, "utc")).toBe("2026-12-13 14:00:09");
    expect(zoneName("utc")).toBe("UTC");
  });

  it("name a chart's bucket short on an axis and in full in its readout", () => {
    expect(bucketTick(at, "hour", "utc")).toBe("14:00");
    expect(bucketTick(at, "day", "utc")).toBe("12-13");
    expect(bucketTick(at, "month", "utc")).toBe("2026-12");
    expect(bucketName(at, "hour", "utc")).toBe("2026-12-13 14:00");
    expect(bucketName(at, "day", "utc")).toBe("Sun 2026-12-13");
  });
});

describe("the dashboard's times in the browser's zone", () => {
  const was = process.env.TZ;
  beforeAll(() => {
    process.env.TZ = "America/New_York";
  });
  afterAll(() => {
    if (was === undefined) delete process.env.TZ;
    else process.env.TZ = was;
  });

  it("are the zone's, and so is the day a moment falls on", () => {
    expect(timeIn(at + 9, "local")).toBe("2026-12-13 09:00:09");
    expect(zoneName("local", at)).toBe("EST");
    // The 13th at 03:00 UTC is the 12th at 22:00 in New York.
    const late = Date.UTC(2026, 11, 13, 3) / 1000;
    expect(dayIn(late, "utc")).toBe("2026-12-13");
    expect(dayIn(late, "local")).toBe("2026-12-12");
  });

  it("name an hour's bucket and a minute there", () => {
    expect(bucketTick(at, "hour", "local")).toBe("09:00");
    expect(bucketName(at, "hour", "local")).toBe("2026-12-13 09:00");
    expect(clockIn(at, "local")).toBe("09:00");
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
