import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { EventType, List, ListName, LogPage, Stats } from "@app/api/types";
import { Dashboard } from "@app/islands/app/Dashboard";
import { defaultView, type View } from "@app/islands/app/route";
import { mount } from "@app/test/harness";

const id = "p_3f9a1c0d2b7e";
const day = 86400;
const from = Date.UTC(2026, 11, 9) / 1000;
const visitor = "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70";

const types: EventType[] = [
  {
    id: "ty_1",
    slug: "pageview",
    label: "Page views",
    color: 1,
    created: from,
    events: 5310,
    lastEvent: from,
  },
  {
    id: "ty_2",
    slug: "play",
    label: "Plays",
    color: 3,
    created: from,
    events: 212,
    lastEvent: from,
  },
];

const stats: Stats = {
  period: "7d",
  from,
  to: from + 7 * day,
  step: "day",
  totals: {
    visitors: 1204,
    bots: 87,
    types: {
      pageview: { events: 5310, bots: 960 },
      play: { events: 212, bots: 0 },
    },
  },
  buckets: [{ at: from, visitors: 171, types: { pageview: 744, play: 30 } }],
};

const lists: Partial<Record<ListName, List>> = {
  names: {
    rows: [
      {
        key: "/posts/hello",
        events: 40,
        visitors: 30,
        link: "https://example.com/posts/hello",
        tags: ["essay", "post"],
      },
    ],
    total: 1,
  },
  countries: { rows: [{ key: "DE", events: 50, visitors: 20 }], total: 214 },
  campaigns: {
    rows: [
      {
        key: "newsletter",
        events: 9,
        visitors: 8,
        medium: "email",
        campaign: "december",
      },
    ],
    total: 1,
  },
  visitors: {
    rows: [
      {
        key: visitor,
        events: 12,
        visitors: 1,
        bot: false,
        lastSeen: from,
        country: "DE",
        browser: "Safari",
      },
    ],
    total: 1,
  },
};

const log: LogPage = {
  events: [
    {
      id: "0193b6e2-0000-7000-8000-000000000001",
      at: from + 3600,
      type: "play",
      name: "Track one",
      link: "",
      tag: "album",
      visitor: { id: visitor, bot: false },
      ip: "203.0.113.9",
      country: "DE",
      network: { owner: "Example Networks", country: "DE" },
      browser: "Safari",
      os: "iOS",
      device: "phone",
      userAgent: "Mozilla/5.0 (iPhone)",
    },
  ],
  older: null,
  newer: null,
};

const api = {
  getProjectsById: vi.fn(),
  getProjectsByIdTypes: vi.fn(),
  getProjectsByIdStats: vi.fn(),
  getProjectsByIdListsByList: vi.fn(),
  getProjectsByIdEvents: vi.fn(),
  getProjectsByIdVisitorsById: vi.fn(),
  getAuthMe: vi.fn(),
};

vi.mock("@app/api/actions", () => ({
  getProjectsById: () => api.getProjectsById(),
  getProjectsByIdTypes: () => api.getProjectsByIdTypes(),
  getProjectsByIdStats: (...a: unknown[]) => api.getProjectsByIdStats(...a),
  getProjectsByIdListsByList: (...a: unknown[]) =>
    api.getProjectsByIdListsByList(...a),
  getProjectsByIdEvents: (...a: unknown[]) => api.getProjectsByIdEvents(...a),
  getProjectsByIdVisitorsById: (...a: unknown[]) =>
    api.getProjectsByIdVisitorsById(...a),
  getAuthMe: () => api.getAuthMe(),
}));

beforeEach(() => {
  api.getProjectsById.mockResolvedValue({
    project: {
      id,
      name: "blog.example.com",
      retention: "forever",
      created: from,
      visitors: 0,
      events: 0,
    },
  });
  api.getProjectsByIdTypes.mockResolvedValue({ types });
  api.getProjectsByIdStats.mockResolvedValue(stats);
  api.getProjectsByIdListsByList.mockImplementation(
    async (_id: string, list: ListName) =>
      lists[list] ?? { rows: [], total: 0 },
  );
  api.getProjectsByIdEvents.mockResolvedValue(log);
  api.getAuthMe.mockResolvedValue({
    version: "dev",
    user: { id: "u_1", name: "keeper", admin: true, zone: "utc" },
    geoip: "dbip",
  });
});

afterEach(() => {
  vi.clearAllMocks();
  window.history.replaceState(null, "", "/");
});

const at = (view: View) => mount(<Dashboard project={id} view={view} />);

describe("the dashboard", () => {
  it("has a tile for visitors and each type, with its bots beside it", async () => {
    at(defaultView);
    const visitors = await screen.findByRole("button", {
      name: /Visitors/,
      pressed: true,
    });
    expect(within(visitors).getByText("1,204")).toBeTruthy();
    expect(within(visitors).getByText("and 87 bots")).toBeTruthy();
    const views = screen.getByRole("button", {
      name: /Page views/,
      pressed: true,
    });
    expect(within(views).getByText("5,310")).toBeTruthy();
    expect(within(views).getByText("and 960 bots")).toBeTruthy();
    // A tile turns its line off.
    fireEvent.click(views);
    expect(
      screen.getByRole("button", { name: /Page views/, pressed: false }),
    ).toBeTruthy();
    expect(await screen.findByText("IP geolocation by DB-IP")).toBeTruthy();
  });

  it("has the period and whose events as links, the current one marked", async () => {
    at({ ...defaultView, period: "7d" });
    const periods = await screen.findByRole("navigation", { name: "Period" });
    const week = within(periods).getByRole("link", { name: "7 days" });
    expect(week.getAttribute("aria-current")).toBe("page");
    expect(
      within(periods)
        .getByRole("link", { name: "90 days" })
        .getAttribute("href"),
    ).toBe(`/projects/${id}?period=90d`);
    const people = screen.getByRole("checkbox", { name: "People" });
    // The only one checked stays so: a view of nobody's events is no view.
    expect((people as HTMLInputElement).checked).toBe(true);
    expect((people as HTMLInputElement).disabled).toBe(true);
    fireEvent.click(screen.getByRole("checkbox", { name: "Bots" }));
    expect(window.location.search).toBe("?period=7d&who=all");
  });

  it("has no tile for a type the filter leaves out", async () => {
    at({ ...defaultView, filters: { type: ["play"] } });
    expect(
      await screen.findByRole("button", { name: /Plays/, pressed: true }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Page views/ })).toBeNull();
  });

  it("has the lists one group at a time on a phone, under a switch between the four", async () => {
    // A phone: narrower than md.
    window.matchMedia = ((q: string) => ({
      matches: false,
      media: q,
      addEventListener: () => {},
      removeEventListener: () => {},
    })) as unknown as typeof window.matchMedia;
    try {
      at(defaultView);
      const what = await screen.findByRole("region", { name: "What" });
      expect(
        within(what).getByRole("tab", { name: "Page views" }),
      ).toBeTruthy();
      expect(screen.queryByRole("region", { name: "From" })).toBeNull();
      fireEvent.click(within(what).getByRole("tab", { name: "From" }));
      const sources = await screen.findByRole("region", { name: "From" });
      expect(
        within(sources).getByRole("tab", { name: "Countries" }),
      ).toBeTruthy();
      expect(
        within(sources).getByRole("tab", { name: "From", selected: true }),
      ).toBeTruthy();
      expect(screen.queryByRole("region", { name: "What" })).toBeNull();
    } finally {
      delete (window as { matchMedia?: unknown }).matchMedia;
    }
  });

  it("narrows everything to a row pressed, in the address", async () => {
    at({ ...defaultView, period: "7d" });
    const sources = await screen.findByRole("region", { name: "From" });
    fireEvent.click(within(sources).getByRole("tab", { name: "Countries" }));
    const germany = await within(sources).findByRole("link", {
      name: "Only Germany",
    });
    // A link to the narrowed view, so it opens in another tab too.
    expect(germany.getAttribute("href")).toBe(
      `/projects/${id}?period=7d&country=DE`,
    );
    fireEvent.click(germany);
    expect(window.location.pathname + window.location.search).toBe(
      `/projects/${id}?period=7d&country=DE`,
    );
    expect(
      within(sources).getByRole("button", { name: "All 214…" }),
    ).toBeTruthy();
  });

  it("says a name's tags under it, beside its link", async () => {
    at(defaultView);
    const what = await screen.findByRole("region", { name: "What" });
    const name = await within(what).findByRole("link", {
      name: "Only /posts/hello",
    });
    const row = name.closest("tr")!;
    expect(within(row).getByText("essay · post")).toBeTruthy();
    expect(
      within(row).getByRole("link", { name: "Open /posts/hello" }),
    ).toBeTruthy();
  });

  it("narrows to a campaign's source and its name together", async () => {
    at(defaultView);
    const sources = await screen.findByRole("region", { name: "From" });
    fireEvent.click(within(sources).getByRole("tab", { name: "Campaigns" }));
    fireEvent.click(
      await within(sources).findByRole("link", {
        name: "Only newsletter, december",
      }),
    );
    expect(window.location.search).toBe("?source=newsletter&campaign=december");
  });

  it("writes the filters as text, takes it edited, and shows a visitor's card for a visitor", async () => {
    api.getProjectsByIdVisitorsById.mockResolvedValue({
      id: visitor,
      ids: ["0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f99"],
      bot: false,
      firstSeen: from,
      lastSeen: from + day,
      referrer: "https://mastodon.social/",
      campaign: {
        source: "mastodon",
        medium: "",
        campaign: "",
        term: "",
        content: "",
      },
      language: "en-US",
      userAgents: [],
      addresses: [
        { ip: "203.0.113.9", country: "DE", network: null, lastSeen: from },
      ],
      data: { type: "admin" },
    });
    at({ ...defaultView, filters: { visitor: [visitor], type: ["play"] } });
    const field = await screen.findByRole("combobox", { name: "Filters" });
    expect((field as HTMLInputElement).value).toBe(
      `type:play visitor:${visitor}`,
    );
    const card = await screen.findByRole("region", { name: "Visitor" });
    expect(
      await within(card).findByText("https://mastodon.social/"),
    ).toBeTruthy();
    expect(within(card).getByText("Network unknown")).toBeTruthy();
    // A visitor merged into them is one of their ids.
    expect(
      within(card).getByText("0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f99"),
    ).toBeTruthy();
    // A value of their data is everybody's with it, as an address is everybody's from it: each
    // link takes the visitor filter off.
    expect(
      within(card)
        .getByRole("link", { name: /type:\s*admin/ })
        .getAttribute("href"),
    ).toBe(`/projects/${id}?type=play&visitor.data.type=admin`);
    expect(
      within(card)
        .getByRole("link", { name: "203.0.113.9" })
        .getAttribute("href"),
    ).toBe(`/projects/${id}?type=play&ip=203.0.113.9`);
    const logged = await screen.findByRole("region", { name: "Log" });
    expect(
      (
        await within(logged).findAllByRole("link", { name: "203.0.113.9" })
      )[0]!.getAttribute("href"),
    ).toBe(`/projects/${id}?type=play&ip=203.0.113.9`);
    // The type taken out of the text, and a country left out, with Enter.
    fireEvent.change(field, {
      target: { value: `visitor:${visitor} !country:DE` },
    });
    fireEvent.keyDown(field, { key: "Enter" });
    expect(window.location.search).toBe(`?visitor=${visitor}&not.country=DE`);
  });

  it("asks every list and the log under the view, and the names list under its type", async () => {
    at({ ...defaultView, filters: { country: ["DE"] } });
    const logRegion = await screen.findByRole("region", { name: "Log" });
    expect(await within(logRegion).findByText("Track one")).toBeTruthy();
    await waitFor(() =>
      expect(api.getProjectsByIdListsByList).toHaveBeenCalledWith(
        id,
        "names",
        {
          period: "30d",
          who: "people",
          filters: { country: ["DE"], type: ["pageview"] },
        },
        10,
        expect.anything(),
      ),
    );
    expect(api.getProjectsByIdEvents).toHaveBeenCalledWith(
      id,
      { period: "30d", who: "people", filters: { country: ["DE"] } },
      {},
      expect.anything(),
      undefined,
    );
  });

  it("keeps the log to the types whose lines are on, and says when its page runs", async () => {
    at(defaultView);
    const plays = await screen.findByRole("button", {
      name: /Plays/,
      pressed: true,
    });
    const logged = await screen.findByRole("region", { name: "Log" });
    // The page runs from its oldest event to its newest; one event here, so both are it.
    expect(
      within(logged).getByText(
        (_, el) =>
          el?.tagName === "SPAN" &&
          el.textContent === "2026-12-09 01:00:00 – 2026-12-09 01:00:00 UTC",
      ),
    ).toBeTruthy();
    fireEvent.click(plays);
    await waitFor(() =>
      expect(api.getProjectsByIdEvents).toHaveBeenLastCalledWith(
        id,
        defaultView,
        {},
        expect.anything(),
        ["pageview"],
      ),
    );
  });
});
