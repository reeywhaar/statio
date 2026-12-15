import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { EventType, List, ListName } from "@app/api/types";
import { FilterSearch } from "@app/islands/app/FilterSearch";
import { defaultView, paths, type View } from "@app/islands/app/route";
import { mount } from "@app/test/harness";

const id = "p_3f9a1c0d2b7e";
const types: EventType[] = [
  {
    id: "ty_000000000001",
    slug: "pageview",
    label: "Page views",
    color: 1,
    created: 0,
    events: 10,
    lastEvent: 0,
  },
  {
    id: "ty_000000000002",
    slug: "like",
    label: "Likes",
    color: 2,
    created: 0,
    events: 4,
    lastEvent: 0,
  },
];

const lists = vi.fn();
vi.mock("@app/api/actions", () => ({
  getProjectsByIdListsByList: (...a: unknown[]) => lists(...a),
}));

afterEach(() => vi.clearAllMocks());

/** Text typed into the field: the caret after it, as typing leaves it. */
function type(field: HTMLElement, value: string) {
  fireEvent.change(field, { target: { value } });
  (field as HTMLInputElement).setSelectionRange(value.length, value.length);
  fireEvent.select(field);
}

function open() {
  window.history.replaceState(null, "", paths.dashboard(id, defaultView));
  lists.mockImplementation(
    async (
      _id: string,
      list: ListName,
      _ask: unknown,
      _limit: number,
      _signal: unknown,
      match?: string,
    ): Promise<List> => {
      if (list === "browsers") {
        return {
          rows: [
            { key: "Firefox", events: 3, visitors: 2 },
            { key: "Safari", events: 5, visitors: 4 },
          ],
          total: 2,
        };
      }
      if (list === "data") {
        return {
          rows: [
            { key: "admin", dataKey: "type", events: 3, visitors: 1 },
            { key: "Ines", dataKey: "name", events: 3, visitors: 1 },
          ],
          total: 2,
        };
      }
      if (list === "countries") {
        return { rows: [{ key: "DE", events: 4, visitors: 3 }], total: 1 };
      }
      if (list === "names" && match === "hello") {
        return {
          rows: [{ key: "/posts/hello", events: 9, visitors: 7, link: "" }],
          total: 1,
        };
      }
      return { rows: [], total: 0 };
    },
  );
  mount(
    <FilterSearch
      id={id}
      view={defaultView}
      types={types}
      address={(v) => paths.dashboard(id, v)}
    />,
  );
  return screen.getByRole("combobox", { name: "Filters" });
}

describe("a filter typed", () => {
  it("finds a short list's value by what a person reads", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "germ");
    const option = await screen.findByRole("link", {
      name: /Country:\s*Germany/,
    });
    expect(option.getAttribute("href")).toBe(`/projects/${id}?country=DE`);
  });

  it("asks the server for a long list's values, and takes one with Enter", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "hello");
    expect(
      await screen.findByRole("link", { name: /Name:\s*\/posts\/hello/ }),
    ).toBeTruthy();
    expect(lists).toHaveBeenCalledWith(
      id,
      "names",
      defaultView,
      10,
      expect.anything(),
      "hello",
    );
    fireEvent.keyDown(field, { key: "Enter" });
    await waitFor(() =>
      expect(window.location.search).toBe("?name=%2Fposts%2Fhello"),
    );
  });

  it("offers an address typed whole, v4 or v6, and nothing for part of one", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "203.0.113.9");
    const link = await screen.findByRole("link", {
      name: /Address:\s*203\.0\.113\.9/,
    });
    expect(link.getAttribute("href")).toBe(`/projects/${id}?ip=203.0.113.9`);
    type(field, "ip:2001:db8::1");
    expect(
      await screen.findByRole("link", { name: /Address:\s*2001:db8::1/ }),
    ).toBeTruthy();
    type(field, "203.0.113");
    await waitFor(() =>
      expect(screen.queryByRole("link", { name: /Address/ })).toBeNull(),
    );
  });
});

describe("visitor data", () => {
  it("offers its keys by their whole name or their own, then their values", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "vis");
    expect(
      await screen.findByRole("button", { name: /^visitor\.data\.type:/ }),
    ).toBeTruthy();
    type(field, "visitor.data.type:");
    const admin = await screen.findByRole("link", {
      name: /Visitor type:\s*admin/,
    });
    expect(admin.getAttribute("href")).toBe(
      `/projects/${id}?visitor.data.type=admin`,
    );
    type(field, "!visitor.data.type:adm");
    expect(
      (
        await screen.findByRole("link", { name: /Not\s*visitor type:\s*admin/ })
      ).getAttribute("href"),
    ).toBe(`/projects/${id}?not.visitor.data.type=admin`);
  });

  it("is where a word typed is looked for too", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "ines");
    expect(
      await screen.findByRole("link", { name: /Visitor name:\s*Ines/ }),
    ).toBeTruthy();
  });
});

describe("a filter named", () => {
  it("lists its values for its name, or the start of it", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "type");
    expect(
      await screen.findByRole("link", { name: /Type:\s*Page views/ }),
    ).toBeTruthy();
    type(field, "brow");
    expect(
      await screen.findByRole("link", { name: /Browser:\s*Safari/ }),
    ).toBeTruthy();
    expect(
      screen.getByRole("link", { name: /Browser:\s*Firefox/ }),
    ).toBeTruthy();
  });

  it("searches only its values after a colon", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "browser:fi");
    expect(
      await screen.findByRole("link", { name: /Browser:\s*Firefox/ }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("link", { name: /Browser:\s*Safari/ }),
    ).toBeNull();
    expect(screen.queryByRole("link", { name: /Country/ })).toBeNull();
  });
});

function at(view: View) {
  window.history.replaceState(null, "", paths.dashboard(id, view));
  lists.mockResolvedValue({ rows: [], total: 0 });
  mount(
    <FilterSearch
      id={id}
      view={view}
      types={types}
      address={(v) => paths.dashboard(id, v)}
    />,
  );
  return screen.getByRole("combobox", { name: "Filters" }) as HTMLInputElement;
}

describe("the filters as text", () => {
  it("writes the view, the values left out after a !, and takes the text edited with Enter", async () => {
    const field = at({
      ...defaultView,
      filters: { type: ["pageview"], name: ["/a b"] },
      not: { country: ["DE"] },
    });
    expect(field.value).toBe('type:pageview name:"/a b" !country:DE');
    fireEvent.focus(field);
    type(field, "type:Likes !country:DE -browser:Firefox");
    fireEvent.keyDown(field, { key: "Enter" });
    await waitFor(() =>
      expect(window.location.search).toBe(
        "?type=like&not.country=DE&not.browser=Firefox",
      ),
    );
  });

  it("offers the filters' names, and one taken is typed for its value", async () => {
    const field = at(defaultView);
    fireEvent.focus(field);
    const country = await screen.findByRole("button", { name: /^country:/ });
    fireEvent.click(country);
    expect(field.value).toBe("country:");
    type(field, "!co");
    fireEvent.click(await screen.findByRole("button", { name: /^!country:/ }));
    expect(field.value).toBe("!country:");
  });

  it("leaves a value out after a !", async () => {
    const field = open();
    fireEvent.focus(field);
    type(field, "!germ");
    const option = await screen.findByRole("link", {
      name: /Not\s*country:\s*Germany/,
    });
    expect(option.getAttribute("href")).toBe(`/projects/${id}?not.country=DE`);
  });

  it("explains how to write filters behind its ?", async () => {
    at(defaultView);
    fireEvent.click(
      screen.getByRole("button", { name: "How to write filters" }),
    );
    const help = await screen.findByRole("dialog", { name: "Filters" });
    expect(within(help).getByText("!country:DE")).toBeTruthy();
    expect(within(help).getByText('name:"/a b"')).toBeTruthy();
  });

  it("clears with its ×, a link to the page without filters", () => {
    at({ ...defaultView, period: "7d", filters: { type: ["like"] } });
    expect(
      screen
        .getByRole("link", { name: "Clear the filters" })
        .getAttribute("href"),
    ).toBe(`/projects/${id}?period=7d`);
  });
});

describe("a value added", () => {
  it("joins its filter's others, any of which holds", async () => {
    const field = at({ ...defaultView, filters: { type: ["pageview"] } });
    fireEvent.focus(field);
    type(field, "type:pageview type");
    const likes = await screen.findByRole("link", { name: /Type:\s*Likes/ });
    expect(likes.getAttribute("href")).toBe(
      `/projects/${id}?type=pageview&type=like`,
    );
    expect(
      screen.queryByRole("link", { name: /^Type:\s*Page views$/ }),
    ).toBeNull();
  });
});
