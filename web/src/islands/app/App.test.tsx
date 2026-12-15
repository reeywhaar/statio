import { waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { App } from "@app/islands/app/App";
import { mount } from "@app/test/harness";

// Every request the pages make waits for ever, but the project's, which the title is named by.
vi.mock("@app/api/actions", async (real) => {
  const actions = await real<Record<string, unknown>>();
  return Object.fromEntries(
    Object.keys(actions).map((name) => [
      name,
      name === "getProjectsById"
        ? async () => ({
            project: {
              id: "p_3f9a1c0d2b7e",
              name: "Harbor Tapes",
              retention: "forever",
              created: 0,
              visitorBadges: [],
              visitors: 0,
              events: 0,
            },
          })
        : () => new Promise(() => {}),
    ]),
  );
});

describe("the tab's title", () => {
  it("is the page, then the project's name, then statio", async () => {
    window.history.replaceState(null, "", "/projects/p_3f9a1c0d2b7e/live");
    mount(<App />);
    await waitFor(() =>
      expect(document.title).toBe("Live · Harbor Tapes · statio"),
    );
  });

  it("is the project's name alone on its dashboard", async () => {
    window.history.replaceState(null, "", "/projects/p_3f9a1c0d2b7e");
    mount(<App />);
    await waitFor(() => expect(document.title).toBe("Harbor Tapes · statio"));
  });

  it("is the page on the others", async () => {
    window.history.replaceState(null, "", "/users");
    mount(<App />);
    await waitFor(() => expect(document.title).toBe("Users · statio"));
  });
});
