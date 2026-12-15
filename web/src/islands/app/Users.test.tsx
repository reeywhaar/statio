import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { Invitation, UserRow } from "@app/api/types";
import { Users } from "@app/islands/app/Users";
import { mount } from "@app/test/harness";

const now = Math.floor(Date.now() / 1000);
const keeper: UserRow = {
  id: "u_00000000000k",
  name: "keeper",
  admin: true,
  created: now - 30 * 86400,
  hasPassword: true,
  lastSeen: now,
  projects: 2,
};
const eve: UserRow = {
  id: "u_00000000000e",
  name: "eve",
  admin: false,
  created: now - 86400,
  hasPassword: true,
  lastSeen: 0,
  projects: 3,
};
const invitation: Invitation = {
  id: "i_000000000001",
  kind: "invitation",
  name: "",
  admin: false,
  by: "keeper",
  created: now - 60,
  expires: now + 86400 - 60,
};

const api = {
  getAuthMe: vi.fn(),
  getAuthUsers: vi.fn(),
  postAuthInvitations: vi.fn(),
  postAuthUsersByIdReset: vi.fn(),
  patchAuthUsersById: vi.fn(),
  deleteAuthUsersById: vi.fn(),
  deleteAuthInvitationsById: vi.fn(),
};
const leaveFor = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAuthMe: () => api.getAuthMe(),
  getAuthUsers: () => api.getAuthUsers(),
  postAuthInvitations: (b: unknown) => api.postAuthInvitations(b),
  postAuthUsersByIdReset: (id: string) => api.postAuthUsersByIdReset(id),
  patchAuthUsersById: (id: string, b: unknown) => api.patchAuthUsersById(id, b),
  deleteAuthUsersById: (id: string) => api.deleteAuthUsersById(id),
  deleteAuthInvitationsById: (id: string) => api.deleteAuthInvitationsById(id),
}));
vi.mock("@app/leave", () => ({ leaveFor: (p: string) => leaveFor(p) }));

afterEach(() => vi.clearAllMocks());

function open(admin = true, invitations: Invitation[] = []) {
  api.getAuthMe.mockResolvedValue({
    version: "dev",
    user: { id: keeper.id, name: "keeper", admin },
    geoip: "off",
  });
  api.getAuthUsers.mockResolvedValue({ users: [eve, keeper], invitations });
  mount(<Users />);
}

const row = async (text: string) =>
  (await screen.findByText(text)).closest("li")!;

describe("users", () => {
  it("lists each with their projects, and the invitations out", async () => {
    open(true, [invitation]);
    const mine = await row("keeper");
    expect(within(mine).getByText("you")).toBeTruthy();
    expect(within(mine).getByText("admin")).toBeTruthy();
    // One's own password is changed under Settings, with the current one.
    expect(within(mine).queryByRole("button", { name: /Reset/ })).toBeNull();
    expect(within(await row("eve")).getByText(/3 projects/)).toBeTruthy();
    expect(
      within(await row("Invitation, any name, a user")).getByText(/by keeper/),
    ).toBeTruthy();
  });

  it("is an admin's alone", async () => {
    open(false);
    expect(
      await screen.findByText("Only an admin sees the users."),
    ).toBeTruthy();
    expect(api.getAuthUsers).not.toHaveBeenCalled();
  });

  it("invites an admin by name, and shows the link this once", async () => {
    api.postAuthInvitations.mockResolvedValue({
      invitation: { ...invitation, name: "cy", admin: true },
      link: "https://statio.example.com/password#tok",
    });
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Invite" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Invite user",
    });
    fireEvent.change(within(dialog).getByLabelText("Name"), {
      target: { value: " cy " },
    });
    fireEvent.click(within(dialog).getByRole("checkbox"));
    fireEvent.click(within(dialog).getByRole("button", { name: "Make link" }));
    await waitFor(() =>
      expect(api.postAuthInvitations).toHaveBeenCalledWith({
        name: "cy",
        admin: true,
      }),
    );
    expect(
      await screen.findByText("https://statio.example.com/password#tok"),
    ).toBeTruthy();
    expect(screen.getByText(/signs in as cy/)).toBeTruthy();
  });

  it("makes somebody an admin, asked first", async () => {
    api.patchAuthUsersById.mockResolvedValue({ user: { ...eve, admin: true } });
    open();
    fireEvent.click(
      within(await row("eve")).getByRole("button", { name: "Make admin…" }),
    );
    expect(api.patchAuthUsersById).not.toHaveBeenCalled();
    const ask = await screen.findByRole("dialog", {
      name: "Make eve an admin",
    });
    fireEvent.click(within(ask).getByRole("button", { name: "Make admin" }));
    await waitFor(() =>
      expect(api.patchAuthUsersById).toHaveBeenCalledWith(eve.id, {
        admin: true,
      }),
    );
  });

  it("says how many projects go with somebody deleted", async () => {
    api.deleteAuthUsersById.mockResolvedValue(undefined);
    open();
    fireEvent.click(
      within(await row("eve")).getByRole("button", { name: "Delete…" }),
    );
    const ask = await screen.findByRole("dialog", { name: "Delete eve" });
    expect(
      within(ask).getByText(
        /Their 3 projects and all their data will be deleted/,
      ),
    ).toBeTruthy();
    fireEvent.click(within(ask).getByRole("button", { name: "Delete" }));
    await waitFor(() =>
      expect(api.deleteAuthUsersById).toHaveBeenCalledWith(eve.id),
    );
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("says why the last admin who can sign in stays", async () => {
    api.patchAuthUsersById.mockRejectedValue(
      new ApiError(
        409,
        "conflict",
        "keeper is the last admin with a password.",
      ),
    );
    open();
    fireEvent.click(
      within(await row("keeper")).getByRole("button", {
        name: "Remove admin…",
      }),
    );
    const ask = await screen.findByRole("dialog", {
      name: "Remove keeper as admin",
    });
    fireEvent.click(within(ask).getByRole("button", { name: "Remove admin" }));
    expect(
      await screen.findByText("keeper is the last admin with a password."),
    ).toBeTruthy();
  });
});
