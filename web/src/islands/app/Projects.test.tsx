import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { Project } from "@app/api/types";
import { Projects } from "@app/islands/app/Projects";
import { mount } from "@app/test/harness";

const blog: Project = {
  id: "p_3f9a1c0d2b7e",
  name: "blog.example.com",
  retention: "forever",
  created: 1765000000,
  visitorBadges: [],
  visitors: 1204,
  events: 5522,
};

const getProjects = vi.fn();
const postProjects = vi.fn();

vi.mock("@app/api/actions", () => ({
  getProjects: () => getProjects(),
  postProjects: (b: unknown) => postProjects(b),
}));

afterEach(() => {
  vi.clearAllMocks();
  window.history.replaceState(null, "", "/");
});

const field = (dialog: HTMLElement, label: string) =>
  within(dialog).getByLabelText<HTMLInputElement | HTMLSelectElement>(label);

describe("projects", () => {
  it("lists each with its last 30 days, linking to its dashboard", async () => {
    getProjects.mockResolvedValue({ projects: [blog] });
    mount(<Projects />);
    // The whole row is the link: the name, how long it keeps events, its id and its figures.
    const link = await screen.findByRole("link", {
      name: /blog\.example\.com/,
    });
    expect(link.getAttribute("href")).toBe("/projects/p_3f9a1c0d2b7e");
    expect(link.textContent).toContain("keeps forever");
    expect(link.textContent).toContain("p_3f9a1c0d2b7e");
    expect(link.textContent).toContain("1,204 visitors");
    expect(link.textContent).toContain("5,522 events");
  });

  it("adds one, and opens its settings for its types and keys", async () => {
    getProjects.mockResolvedValue({ projects: [] });
    postProjects.mockResolvedValue({ project: { ...blog, retention: "1y" } });
    mount(<Projects />);
    fireEvent.click(await screen.findByRole("button", { name: "Add project" }));
    const dialog = screen.getByRole("dialog");
    fireEvent.change(field(dialog, "Name"), {
      target: { value: " blog.example.com " },
    });
    fireEvent.change(field(dialog, "Retention"), { target: { value: "1y" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(postProjects).toHaveBeenCalledWith({
        name: "blog.example.com",
        retention: "1y",
      }),
    );
    await waitFor(() =>
      expect(window.location.pathname).toBe(
        "/projects/p_3f9a1c0d2b7e/settings",
      ),
    );
  });

  it("keeps what was typed, with the server's sentence, when it is refused", async () => {
    getProjects.mockResolvedValue({ projects: [blog] });
    postProjects.mockRejectedValue(
      new ApiError(
        409,
        "conflict",
        "You have a project named blog.example.com.",
      ),
    );
    mount(<Projects />);
    fireEvent.click(await screen.findByRole("button", { name: "Add project" }));
    const dialog = screen.getByRole("dialog");
    fireEvent.change(field(dialog, "Name"), {
      target: { value: "blog.example.com" },
    });
    fireEvent.change(field(dialog, "Retention"), { target: { value: "3mo" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await within(dialog).findByText(
        "You have a project named blog.example.com.",
      ),
    ).toBeTruthy();
    expect(field(dialog, "Name").value).toBe("blog.example.com");
    expect(field(dialog, "Retention").value).toBe("3mo");
    expect(window.location.pathname).toBe("/");
  });

  it("asks before throwing away what was typed", async () => {
    getProjects.mockResolvedValue({ projects: [] });
    mount(<Projects />);
    fireEvent.click(await screen.findByRole("button", { name: "Add project" }));
    const dialog = screen.getByRole("dialog", { name: "Add project" });
    fireEvent.change(field(dialog, "Name"), {
      target: { value: "half typed" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    const ask = await screen.findByRole("dialog", { name: "Discard changes?" });
    // Kept: the question is answered no.
    fireEvent.click(within(ask).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Discard changes?" }),
      ).toBeNull(),
    );
    expect(field(dialog, "Name").value).toBe("half typed");
  });
});
