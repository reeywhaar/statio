import { act, render, screen } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";

import { Time } from "@app/components/Time";
import { setZone } from "@app/zone";

// 2026-12-13 14:00:09 UTC: 09:00:09 in New York.
const at = Date.UTC(2026, 11, 13, 14, 0, 9) / 1000;

describe("a time", () => {
  const was = process.env.TZ;
  beforeAll(() => {
    process.env.TZ = "America/New_York";
  });
  afterAll(() => {
    if (was === undefined) delete process.env.TZ;
    else process.env.TZ = was;
  });
  afterEach(() => setZone("utc"));

  it("is written in the zone the times are read in, and again when it changes", () => {
    render(<Time at={at} withZone />);
    const time = screen.getByText("2026-12-13 14:00:09", { exact: false });
    expect(time.textContent).toBe("2026-12-13 14:00:09 UTC");
    expect(time.getAttribute("dateTime")).toBe("2026-12-13T14:00:09.000Z");
    act(() => setZone("local"));
    expect(time.textContent).toBe("2026-12-13 09:00:09 EST");
  });

  it("is its day or its time of day, the whole of it on hover", () => {
    render(
      <>
        <Time at={at} format="day" />
        <Time at={at} format="time" />
      </>,
    );
    expect(screen.getByText("2026-12-13").title).toBe(
      "2026-12-13 14:00:09 UTC",
    );
    expect(screen.getByText("14:00:09").title).toBe("2026-12-13 14:00:09 UTC");
  });
});
