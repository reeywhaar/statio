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

  it("drops a mouse's readout as it leaves", () => {
    const { container } = render(<MinuteBars minutes={minutes} />);
    const at = plot(container);
    fireEvent.pointerMove(at, { clientX: 30, pointerType: "mouse" });
    expect(screen.getByText(/7 events/)).toBeTruthy();

    fireEvent.pointerLeave(at, { pointerType: "mouse" });
    expect(screen.queryByText(/7 events/)).toBeNull();
  });
});
