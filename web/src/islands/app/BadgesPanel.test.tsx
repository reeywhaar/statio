import type { UseQueryResult } from "@tanstack/react-query";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Project } from "@app/api/types";
import { BadgesPanel } from "@app/islands/app/BadgesPanel";
import { mount } from "@app/test/harness";

const project: Project = {
  id: "p_3f9a1c0d2b7e",
  name: "blog.example.com",
  retention: "forever",
  created: 0,
  visitorBadges: [],
  visitors: 0,
  events: 0,
};

const lists = vi.fn();
const patch = vi.fn();
vi.mock("@app/api/actions", () => ({
  getProjectsByIdListsByList: (...a: unknown[]) => lists(...a),
  patchProjectsById: (...a: unknown[]) => patch(...a),
}));

afterEach(() => vi.clearAllMocks());

/** The project's query, read. */
const loaded = (p: Project) =>
  ({
    data: { project: p },
    isPending: false,
    isError: false,
    refetch: () => {},
  }) as unknown as UseQueryResult<{ project: Project }>;

describe("the visitor badges", () => {
  it("are picked from the keys the visitors have, in the order picked, and saved", async () => {
    lists.mockResolvedValue({
      rows: [
        { key: "member", dataKey: "type", events: 9, visitors: 5 },
        { key: "Ines", dataKey: "name", events: 3, visitors: 1 },
        { key: "Tomas", dataKey: "name", events: 2, visitors: 1 },
      ],
      total: 3,
    });
    patch.mockResolvedValue({
      project: { ...project, visitorBadges: ["name", "type"] },
    });
    mount(<BadgesPanel state={loaded(project)} />);
    expect(screen.getByText(/No badges/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Visitor badges",
    });
    expect(await within(dialog).findByText("Ines, Tomas")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("checkbox", { name: /type/ }));
    fireEvent.click(within(dialog).getByRole("checkbox", { name: /name/ }));
    // type was picked first; name is moved before it.
    fireEvent.keyDown(
      within(dialog).getByRole("button", { name: "Move name" }),
      { key: "ArrowUp" },
    );
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith(project.id, {
        visitorBadges: ["name", "type"],
      }),
    );
  });

  it("are put in order by dragging a handle", async () => {
    lists.mockResolvedValue({ rows: [], total: 0 });
    patch.mockResolvedValue({ project });
    mount(
      <BadgesPanel
        state={loaded({ ...project, visitorBadges: ["type", "name"] })}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Visitor badges",
    });
    // jsdom lays nothing out: every row is at 0, so a pointer below 0 is past them all.
    fireEvent.pointerDown(
      within(dialog).getByRole("button", { name: "Move type" }),
      {
        button: 0,
      },
    );
    fireEvent.pointerMove(window, { clientY: 10 });
    fireEvent.pointerUp(window);
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith(project.id, {
        visitorBadges: ["name", "type"],
      }),
    );
  });

  it("take a key not sent yet", async () => {
    lists.mockResolvedValue({ rows: [], total: 0 });
    patch.mockResolvedValue({ project });
    mount(<BadgesPanel state={loaded(project)} />);
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Visitor badges",
    });
    fireEvent.change(
      within(dialog).getByRole("textbox", { name: "Another key" }),
      {
        target: { value: "plan" },
      },
    );
    fireEvent.click(within(dialog).getByRole("button", { name: "Add" }));
    expect(within(dialog).getByRole("checkbox", { name: /plan/ })).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith(project.id, {
        visitorBadges: ["plan"],
      }),
    );
  });
});
