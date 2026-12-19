import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { MinuteBars } from "@app/charts/MinuteBars";

// Thirty minutes, the second of them with 7 events and the rest with 1. jsdom lays nothing
// out, so the plot starts at 0 and a pointer at 30 is over the second minute.
const minutes = Array.from({ length: 30 }, (_, i) => ({
  at: 1_800_000_000 + i * 60,
  events: i === 1 ? 7 : 1,
}));

function plot(container: HTMLElement) {
  return container.querySelector<SVGRectElement>('rect[fill="transparent"]')!;
}

describe("MinuteBars", () => {
  it("keeps a tapped minute's readout after the finger lifts, until a tap elsewhere", () => {
    const { container } = render(<MinuteBars minutes={minutes} />);
    const at = plot(container);
    fireEvent.pointerDown(at, { clientX: 30, pointerType: "touch" });
    fireEvent.pointerUp(at, { clientX: 30, pointerType: "touch" });
    fireEvent.pointerLeave(at, { pointerType: "touch" });
    expect(screen.getByText(/7 events/)).toBeTruthy();

    fireEvent.blur(screen.getByRole("group"));
    expect(screen.queryByText(/7 events/)).toBeNull();
  });

  it("marks round steps past the busiest minute, as the dashboard's chart does", () => {
    const { container } = render(<MinuteBars minutes={minutes} />);
    const words = [...container.querySelectorAll("text")].map(
      (t) => t.textContent,
    );
    // The busiest is 7: steps of 2 to 8, a line at each.
    for (const step of ["0", "2", "4", "6", "8"]) expect(words).toContain(step);
    expect(container.querySelectorAll("line")).toHaveLength(5);
    expect(screen.getByRole("group").getAttribute("aria-label")).toContain(
      "at most 7 events in one",
    );
  });

  it("has an axis of 0 and 1 for thirty minutes without an event, as the dashboard's chart does", () => {
    const none = minutes.map((m) => ({ ...m, events: 0 }));
    const { container } = render(<MinuteBars minutes={none} />);
    expect(container.querySelectorAll("line")).toHaveLength(2);
  });

  it("drops a mouse's readout as it leaves", () => {
    const { container } = render(<MinuteBars minutes={minutes} />);
    const at = plot(container);
    fireEvent.pointerMove(at, { clientX: 30, pointerType: "mouse" });
    expect(screen.getByText(/7 events/)).toBeTruthy();

    fireEvent.pointerLeave(at, { pointerType: "mouse" });
    expect(screen.queryByText(/7 events/)).toBeNull();
  });
});
