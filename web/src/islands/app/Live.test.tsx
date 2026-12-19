import { act } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Live, LogEvent } from "@app/api/types";
import { every, LivePage, mergeLive, useLive } from "@app/islands/app/Live";
import { mount } from "@app/test/harness";

const getProjectsByIdLive = vi.fn();

vi.mock("@app/api/actions", () => ({
  getProjectsByIdLive: (id: string, ask: unknown, after?: string) =>
    getProjectsByIdLive(id, ask, after),
  getProjectsById: async () => ({
    project: {
      id: "p_3f9a1c0d2b7e",
      name: "blog.example.com",
      retention: "forever",
      created: 1765843200,
      visitors: 0,
      events: 0,
    },
  }),
  getProjectsByIdTypes: async () => ({ types: [] }),
  getAuthMe: async () => ({
    version: "dev",
    user: { id: "u_1", name: "keeper", admin: true, zone: "utc" },
    geoip: "dbip",
  }),
}));

const event = (id: string): LogEvent => ({
  id,
  at: 1765843200,
  type: "pageview",
  name: "/",
  link: "",
  tag: "",
  visitor: { id: "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70", bot: false },
  ip: "",
  country: "",
  network: null,
  browser: "",
  os: "",
  device: "",
  userAgent: "",
});

const answer = (ids: string[], now = 1): Live => ({
  now,
  minutes: [{ at: 1765843200, events: ids.length }],
  events: ids.map(event),
});

describe("what Live holds", () => {
  it("puts what is new on top of what it had, once each, the newest fifty", () => {
    const had = answer(["e3", "e2", "e1"]);
    const merged = mergeLive(had, answer(["e5", "e4"], 7));
    expect(merged.events.map((e) => e.id)).toEqual([
      "e5",
      "e4",
      "e3",
      "e2",
      "e1",
    ]);
    expect(merged.now).toBe(7);

    const many = answer(Array.from({ length: 60 }, (_, i) => `n${i}`));
    expect(mergeLive(had, many).events).toHaveLength(50);
    expect(mergeLive(undefined, many).events[0]!.id).toBe("n0");
  });

  it("takes the newest answer's visitors and minutes, whatever it had", () => {
    const merged = mergeLive(answer(["e1"], 3), answer([], 0));
    expect(merged.now).toBe(0);
    expect(merged.events.map((e) => e.id)).toEqual(["e1"]);
  });
});

/** The document's visibility, as a test sets it. */
let visibility: DocumentVisibilityState = "visible";

function setVisibility(v: DocumentVisibilityState) {
  visibility = v;
  document.dispatchEvent(new Event("visibilitychange"));
}

/** Lets the faked clock run on, and React settle what it set off. */
const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

function Poller() {
  useLive("p_3f9a1c0d2b7e", { who: "people", filters: {} });
  return null;
}

describe("Live's asking", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    visibility = "visible";
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => visibility,
    });
    getProjectsByIdLive.mockImplementation(async () => answer(["e1"]));
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.clearAllMocks();
  });

  it("asks every five seconds in view, stops while hidden, and asks at once back in view", async () => {
    mount(<Poller />);
    await wait(0);
    expect(getProjectsByIdLive).toHaveBeenCalledTimes(1);
    // The first ask has nothing to go on; the next is for what is new since the newest held.
    expect(getProjectsByIdLive.mock.calls[0]![2]).toBeUndefined();

    await wait(every);
    expect(getProjectsByIdLive).toHaveBeenCalledTimes(2);
    expect(getProjectsByIdLive.mock.calls[1]![2]).toBe("e1");

    await act(async () => setVisibility("hidden"));
    await wait(every * 6);
    expect(getProjectsByIdLive).toHaveBeenCalledTimes(2);

    await act(async () => setVisibility("visible"));
    await wait(0);
    expect(getProjectsByIdLive).toHaveBeenCalledTimes(3);

    await wait(every);
    expect(getProjectsByIdLive).toHaveBeenCalledTimes(4);
  });
});

describe("the Live page", () => {
  afterEach(() => vi.clearAllMocks());

  it("asks under the values left out as well as the filters", async () => {
    getProjectsByIdLive.mockImplementation(async () => answer([]));
    mount(
      <LivePage
        project="p_3f9a1c0d2b7e"
        view={{
          period: "30d",
          who: "people",
          filters: { country: ["DE"] },
          not: { "visitor.data.type": ["admin"] },
        }}
      />,
    );
    await vi.waitFor(() => expect(getProjectsByIdLive).toHaveBeenCalled());
    expect(getProjectsByIdLive.mock.calls[0]![1]).toEqual({
      who: "people",
      filters: { country: ["DE"] },
      not: { "visitor.data.type": ["admin"] },
    });
  });
});
