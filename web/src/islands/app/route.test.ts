import { describe, expect, it, vi } from "vitest";

import {
  defaultView,
  go,
  narrowed,
  parse,
  paths,
  withFilters,
  withoutFilter,
  withFilter,
} from "@app/islands/app/route";

const id = "p_3f9a1c0d2b7e";

describe("an address", () => {
  it("is the projects at the root, and each page at its own", () => {
    expect(parse("/")).toEqual({ page: "projects" });
    expect(parse("/settings")).toEqual({ page: "settings" });
    expect(parse("/users")).toEqual({ page: "users" });
    expect(parse(`/projects/${id}/settings`)).toEqual({
      page: "project",
      project: id,
    });
  });

  it("is a project's dashboard for the last 30 days of people, with no filter, when it says nothing else", () => {
    expect(parse(`/projects/${id}`)).toEqual({
      page: "dashboard",
      project: id,
      view: defaultView,
    });
  });

  it("names a period, whose events and every filter in its query", () => {
    const route = parse(
      `/projects/${id}?period=7d&who=bots&country=DE&type=play&visitor=0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70&referrer=direct`,
    );
    expect(route).toEqual({
      page: "dashboard",
      project: id,
      view: {
        period: "7d",
        who: "bots",
        filters: {
          country: ["DE"],
          type: ["play"],
          visitor: ["0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"],
          referrer: ["direct"],
        },
      },
    });
  });

  // A hand-edited address is the default rather than a page that cannot be drawn.
  it("takes a period or a who it does not offer as the default, and drops empty filters", () => {
    const route = parse(
      `/projects/${id}?period=13d&who=robots&tag=&name=%2Fposts%2Fhello`,
    );
    expect(route).toEqual({
      page: "dashboard",
      project: id,
      view: {
        period: "30d",
        who: "people",
        filters: { name: ["/posts/hello"] },
      },
    });
  });

  it("is Live under the same view, the period kept for going back", () => {
    expect(parse(`/projects/${id}/live?period=90d&os=iOS`)).toEqual({
      page: "live",
      project: id,
      view: { period: "90d", who: "people", filters: { os: ["iOS"] } },
    });
  });

  it("is missing when it names nothing", () => {
    expect(parse("/projects")).toEqual({ page: "missing" });
    expect(parse("/projects/not-a-project")).toEqual({ page: "missing" });
    expect(parse(`/projects/${id}/keys`)).toEqual({ page: "missing" });
    expect(parse("/settings/tokens")).toEqual({ page: "missing" });
    expect(parse("/%E0%A4%A")).toEqual({ page: "missing" });
  });
});

describe("a project's link", () => {
  it("leaves the defaults out, so the plain dashboard is the plain address", () => {
    expect(paths.dashboard(id)).toBe(`/projects/${id}`);
    expect(paths.dashboard(id, { ...defaultView, period: "24h" })).toBe(
      `/projects/${id}?period=24h`,
    );
  });

  it("writes the filters in one order whatever order they were added in", () => {
    const a = withFilters(withFilters(defaultView, { type: ["play"] }), {
      country: ["DE"],
    });
    const b = withFilters(withFilters(defaultView, { country: ["DE"] }), {
      type: ["play"],
    });
    expect(paths.dashboard(id, a)).toBe(`/projects/${id}?type=play&country=DE`);
    expect(paths.dashboard(id, b)).toBe(paths.dashboard(id, a));
  });

  it("is made back from what it names", () => {
    for (const address of [
      `/projects/${id}`,
      `/projects/${id}?period=12mo&who=all`,
      `/projects/${id}?name=%2Fposts%2Fhello&source=mastodon&campaign=launch`,
      `/projects/${id}?type=play&type=like&country=DE`,
    ]) {
      const route = parse(address);
      if (route.page !== "dashboard") throw new Error(address);
      expect(paths.dashboard(route.project, route.view)).toBe(address);
    }
  });

  it("takes a filter off and leaves the rest", () => {
    const view = withFilters(defaultView, { type: ["play"], country: ["DE"] });
    expect(withoutFilter(view, "type").filters).toEqual({ country: ["DE"] });
    expect(view.filters).toEqual({ type: ["play"], country: ["DE"] });
  });

  it("adds a value to a filter, any of which holds, and takes one off alone", () => {
    const view = withFilter(
      withFilter(defaultView, "type", "play"),
      "type",
      "like",
    );
    expect(paths.dashboard(id, view)).toBe(
      `/projects/${id}?type=play&type=like`,
    );
    expect(withFilter(view, "type", "play")).toBe(view);
    expect(withoutFilter(view, "type", "play").filters).toEqual({
      type: ["like"],
    });
    expect(
      withoutFilter(withoutFilter(view, "type", "play"), "type", "like")
        .filters,
    ).toEqual({});
  });

  it("names visitor data's filters after the fixed ones, by key, and reads them back", () => {
    const view = {
      ...defaultView,
      filters: { "visitor.data.type": ["admin"], country: ["DE"] },
      not: { "visitor.data.name": ["Ines"] },
    };
    const path = paths.dashboard(id, view);
    expect(path).toBe(
      `/projects/${id}?country=DE&visitor.data.type=admin&not.visitor.data.name=Ines`,
    );
    expect(parse(path)).toEqual({
      page: "dashboard",
      project: id,
      view,
    });
  });

  it("narrows to a visitor, whose data then says nothing more", () => {
    const view = withFilters(defaultView, {
      "visitor.data.type": ["member"],
      type: ["play"],
    });
    expect(
      narrowed(view, "visitor", "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70").filters,
    ).toEqual({
      type: ["play"],
      visitor: ["0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"],
    });
  });

  it("narrows to an address, everybody's from it, the visitor filter taken off", () => {
    const view = withFilters(defaultView, {
      type: ["play"],
      visitor: ["0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"],
    });
    expect(narrowed(view, "ip", "203.0.113.9").filters).toEqual({
      type: ["play"],
      ip: ["203.0.113.9"],
    });
    expect(paths.dashboard(id, narrowed(view, "ip", "203.0.113.9"))).toBe(
      `/projects/${id}?type=play&ip=203.0.113.9`,
    );
    expect(narrowed(view, "type", "like").filters).toEqual({
      type: ["like"],
      visitor: ["0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"],
    });
  });
});

describe("going somewhere", () => {
  it("starts at the top, unless told to stay where the page is", () => {
    const scroll = vi.spyOn(window, "scrollTo").mockImplementation(() => {});
    go(paths.dashboard(id, withFilters(defaultView, { type: ["play"] })));
    expect(scroll).toHaveBeenCalledWith(0, 0);
    scroll.mockClear();
    go(paths.dashboard(id, withFilters(defaultView, { type: ["like"] })), {
      stay: true,
    });
    expect(scroll).not.toHaveBeenCalled();
    expect(window.location.search).toBe("?type=like");
    scroll.mockRestore();
  });
});
