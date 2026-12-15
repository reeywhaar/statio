import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { EventType, Key, Project } from "@app/api/types";
import { ProjectSettings, slugOf } from "@app/islands/app/ProjectSettings";
import { mount } from "@app/test/harness";

const now = Math.floor(Date.now() / 1000);
const project: Project = {
  id: "p_3f9a1c0d2b7e",
  name: "blog.example.com",
  retention: "forever",
  created: now - 90 * 86400,
  visitorBadges: [],
  visitors: 1204,
  events: 5522,
};
const pageview: EventType = {
  id: "ty_000000000001",
  slug: "pageview",
  label: "Page views",
  color: 1,
  created: now - 90 * 86400,
  events: 5310,
  lastEvent: now - 60,
};
const key: Key = {
  id: "k_000000000001",
  name: "blog, production",
  created: now - 86400,
  lastUsed: now - 120,
};

const api = {
  getProjectsById: vi.fn(),
  getProjectsByIdTypes: vi.fn(),
  getProjectsByIdKeys: vi.fn(),
  getProjectsByIdOlder: vi.fn(),
  patchProjectsById: vi.fn(),
  postProjectsByIdTypes: vi.fn(),
  patchProjectsByIdTypesById: vi.fn(),
  deleteProjectsByIdTypesById: vi.fn(),
  postProjectsByIdKeys: vi.fn(),
  deleteProjectsByIdKeysById: vi.fn(),
  deleteProjectsById: vi.fn(),
};

vi.mock("@app/api/actions", () => ({
  getProjectsById: (...a: unknown[]) => api.getProjectsById(...a),
  getProjectsByIdTypes: (...a: unknown[]) => api.getProjectsByIdTypes(...a),
  getProjectsByIdKeys: (...a: unknown[]) => api.getProjectsByIdKeys(...a),
  getProjectsByIdOlder: (...a: unknown[]) => api.getProjectsByIdOlder(...a),
  patchProjectsById: (...a: unknown[]) => api.patchProjectsById(...a),
  postProjectsByIdTypes: (...a: unknown[]) => api.postProjectsByIdTypes(...a),
  patchProjectsByIdTypesById: (...a: unknown[]) =>
    api.patchProjectsByIdTypesById(...a),
  deleteProjectsByIdTypesById: (...a: unknown[]) =>
    api.deleteProjectsByIdTypesById(...a),
  postProjectsByIdKeys: (...a: unknown[]) => api.postProjectsByIdKeys(...a),
  deleteProjectsByIdKeysById: (...a: unknown[]) =>
    api.deleteProjectsByIdKeysById(...a),
  deleteProjectsById: (...a: unknown[]) => api.deleteProjectsById(...a),
}));

afterEach(() => vi.clearAllMocks());

function open() {
  api.getProjectsById.mockResolvedValue({ project });
  api.getProjectsByIdTypes.mockResolvedValue({ types: [pageview] });
  api.getProjectsByIdKeys.mockResolvedValue({ keys: [key] });
  mount(<ProjectSettings project={project.id} />);
}

const named = (name: string) => screen.findByRole("dialog", { name });

describe("a project's settings", () => {
  it("asks before a shorter retention, saying how many events go", async () => {
    api.getProjectsByIdOlder.mockResolvedValue({ events: 1234 });
    api.patchProjectsById.mockResolvedValue({
      project: { ...project, retention: "3mo" },
    });
    open();
    const panel = await screen.findByRole("region", { name: "Project" });
    fireEvent.click(await within(panel).findByRole("button", { name: "Edit" }));
    const dialog = await named("Edit project");
    fireEvent.change(within(dialog).getByLabelText("Retention"), {
      target: { value: "3mo" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    const ask = await named("Shorten retention?");
    expect(api.getProjectsByIdOlder).toHaveBeenCalledWith(project.id, "3mo");
    expect(
      within(ask).getByText(/1,234 events older than three months/),
    ).toBeTruthy();
    expect(api.patchProjectsById).not.toHaveBeenCalled();
    fireEvent.click(within(ask).getByRole("button", { name: "Delete them" }));
    await waitFor(() =>
      expect(api.patchProjectsById).toHaveBeenCalledWith(project.id, {
        retention: "3mo",
      }),
    );
  });

  it("keeps a new type as typed, with the server's sentence, when its slug is taken", async () => {
    api.postProjectsByIdTypes.mockRejectedValue(
      new ApiError(409, "conflict", "This project has a type pageview."),
    );
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Add type" }));
    const dialog = await named("Add event type");
    fireEvent.change(within(dialog).getByLabelText("Slug"), {
      target: { value: "pageview" },
    });
    fireEvent.change(within(dialog).getByLabelText("Label"), {
      target: { value: "Views" },
    });
    // The first color no type has is chosen to start with.
    expect(
      within(dialog)
        .getByRole("radio", { name: "Color 2" })
        .getAttribute("aria-checked"),
    ).toBe("true");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await within(dialog).findByText("This project has a type pageview."),
    ).toBeTruthy();
    expect(api.postProjectsByIdTypes).toHaveBeenCalledWith(project.id, {
      slug: "pageview",
      label: "Views",
      color: 2,
    });
    expect(within(dialog).getByLabelText<HTMLInputElement>("Slug").value).toBe(
      "pageview",
    );
    expect(within(dialog).getByLabelText<HTMLInputElement>("Label").value).toBe(
      "Views",
    );
  });

  it("closes a saved type's dialog without asking to discard what was saved", async () => {
    api.postProjectsByIdTypes.mockResolvedValue({
      type: {
        ...pageview,
        id: "ty_000000000002",
        slug: "like",
        label: "Likes",
      },
    });
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Add type" }));
    const dialog = await named("Add event type");
    fireEvent.change(within(dialog).getByLabelText("Slug"), {
      target: { value: "like" },
    });
    fireEvent.change(within(dialog).getByLabelText("Label"), {
      target: { value: "Likes" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Add event type" }),
      ).toBeNull(),
    );
    expect(
      screen.queryByRole("dialog", { name: "Discard changes?" }),
    ).toBeNull();
  });

  it("makes a slug left empty from the label, shown as the slug's placeholder", async () => {
    api.postProjectsByIdTypes.mockResolvedValue({
      type: {
        ...pageview,
        id: "ty_000000000002",
        slug: "sign-up",
        label: "Sign up",
      },
    });
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Add type" }));
    const dialog = await named("Add event type");
    fireEvent.change(within(dialog).getByLabelText("Label"), {
      target: { value: "Sign up" },
    });
    expect(
      within(dialog).getByLabelText<HTMLInputElement>("Slug").placeholder,
    ).toBe("sign-up");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(api.postProjectsByIdTypes).toHaveBeenCalledWith(project.id, {
        slug: "sign-up",
        label: "Sign up",
        color: 2,
      }),
    );
  });

  it("says how many events go with a type before deleting it", async () => {
    api.deleteProjectsByIdTypesById.mockResolvedValue(undefined);
    open();
    const row = (await screen.findByText("Page views")).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Delete…" }));
    const ask = await named("Delete Page views");
    expect(
      within(ask).getByText(/Its 5,310 events will be deleted/),
    ).toBeTruthy();
    fireEvent.click(within(ask).getByRole("button", { name: "Delete" }));
    await waitFor(() =>
      expect(api.deleteProjectsByIdTypesById).toHaveBeenCalledWith(
        project.id,
        pageview.id,
      ),
    );
  });

  it("shows a new key once, with an event to send with it from this instance", async () => {
    api.postProjectsByIdKeys.mockResolvedValue({
      key: { ...key, name: "blog, staging" },
      secret: "statio_key_abc123_secret",
    });
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Add key" }));
    const dialog = await named("Add key");
    fireEvent.change(within(dialog).getByLabelText("Name"), {
      target: { value: "blog, staging" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    const shown = await named("Key for blog, staging");
    expect(within(shown).getByText("statio_key_abc123_secret")).toBeTruthy();
    const example = within(shown).getByText(/curl/).textContent!;
    expect(example).toContain(`${window.location.origin}/api/v1/events`);
    expect(example).toContain("Bearer statio_key_abc123_secret");
    expect(example).toContain('"type": "pageview"');
    fireEvent.click(within(shown).getByRole("button", { name: "Done" }));
    await waitFor(() =>
      expect(screen.queryByText("statio_key_abc123_secret")).toBeNull(),
    );
  });

  it("warns that a site sending with a key stops being counted before deleting it", async () => {
    open();
    const row = (await screen.findByText("blog, production")).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Delete…" }));
    const ask = await named("Delete blog, production");
    expect(within(ask).getByText(/refused and logged/)).toBeTruthy();
    expect(
      within(ask).getByText(/Remove it from your site first/),
    ).toBeTruthy();
  });
});

describe("a slug made from a label", () => {
  it("is lowercase, with every run of anything else a dash", () => {
    expect(slugOf("Page views")).toBe("page-views");
    expect(slugOf("Signup")).toBe("signup");
    expect(slugOf("  Café — menu! ")).toBe("cafe-menu");
    expect(slugOf("track.play")).toBe("track.play");
    expect(slugOf("¡¡¡")).toBe("");
  });
});
