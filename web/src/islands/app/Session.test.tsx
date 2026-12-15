import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@app/api/transport";
import type { SessionInfo } from "@app/api/types";
import { Session } from "@app/islands/app/Session";
import { mount } from "@app/test/harness";

const now = Math.floor(Date.now() / 1000);
const here: SessionInfo = {
  id: "here",
  current: true,
  ip: "203.0.113.50",
  device: "Firefox on a Mac",
  userAgent: "Mozilla/5.0 (Macintosh) Firefox/140.0",
  created: now - 86400,
  lastSeen: now,
  expires: now + 30 * 86400,
};
const phone: SessionInfo = {
  ...here,
  id: "phone",
  current: false,
  ip: "198.51.100.7",
  device: "Safari on iPhone",
  userAgent: "Mozilla/5.0 (iPhone) Safari/604.1",
  lastSeen: now - 3600,
};

const getAuthMe = vi.fn();
const getAuthSessions = vi.fn();
const postAuthLogout = vi.fn();
const deleteAuthSessions = vi.fn();
const deleteAuthSessionsById = vi.fn();
const putAuthPassword = vi.fn();
const leaveFor = vi.fn();

vi.mock("@app/api/actions", () => ({
  getAuthMe: () => getAuthMe(),
  getAuthSessions: () => getAuthSessions(),
  postAuthLogout: () => postAuthLogout(),
  deleteAuthSessions: () => deleteAuthSessions(),
  deleteAuthSessionsById: (id: string) => deleteAuthSessionsById(id),
  putAuthPassword: (b: unknown) => putAuthPassword(b),
}));
vi.mock("@app/leave", () => ({ leaveFor: (p: string) => leaveFor(p) }));

afterEach(() => vi.clearAllMocks());

function open() {
  getAuthMe.mockResolvedValue({
    version: "dev",
    user: { id: "u_000000000001", name: "keeper", admin: true },
    geoip: "off",
  });
  getAuthSessions.mockResolvedValue({ sessions: [here, phone] });
  mount(<Session />);
}

describe("signing in", () => {
  it("says who is signed in, and where else, from which address", async () => {
    open();
    expect(await screen.findByText("keeper")).toBeTruthy();
    const list = screen.getByRole("list", { name: "Sessions" });
    expect(within(list).getByText("this browser")).toBeTruthy();
    expect(within(list).getByText("Safari on iPhone")).toBeTruthy();
    expect(within(list).getByText("198.51.100.7")).toBeTruthy();
  });

  it("signs this browser out at once", async () => {
    postAuthLogout.mockResolvedValue(undefined);
    open();
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(leaveFor).toHaveBeenCalledWith("/login"));
  });

  it("signs another browser out, asked first", async () => {
    deleteAuthSessionsById.mockResolvedValue(undefined);
    open();
    const row = (await screen.findByText("Safari on iPhone")).closest("li")!;
    fireEvent.click(within(row).getByRole("button", { name: "Sign out…" }));
    expect(deleteAuthSessionsById).not.toHaveBeenCalled();
    fireEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Sign out",
      }),
    );
    await waitFor(() =>
      expect(deleteAuthSessionsById).toHaveBeenCalledWith("phone"),
    );
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("asks before signing out everywhere else", async () => {
    deleteAuthSessions.mockResolvedValue(undefined);
    open();
    fireEvent.click(
      await screen.findByRole("button", { name: "Sign out everywhere else…" }),
    );
    expect(deleteAuthSessions).not.toHaveBeenCalled();
    fireEvent.click(
      await screen.findByRole("button", { name: "Sign out everywhere else" }),
    );
    await waitFor(() => expect(deleteAuthSessions).toHaveBeenCalled());
  });

  it("changes the password with the current one, the new one typed twice", async () => {
    putAuthPassword.mockResolvedValue(undefined);
    open();
    fireEvent.click(
      await screen.findByRole("button", { name: "Change password" }),
    );
    const dialog = await screen.findByRole("dialog");
    const type = (label: string, value: string) =>
      fireEvent.change(within(dialog).getByLabelText(label), {
        target: { value },
      });
    type("Current password", "correct horse");
    type("New password", "brand new one");
    type("New password again", "brand new on");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await within(dialog).findByText("Passwords don't match."),
    ).toBeTruthy();
    type("New password again", "brand new one");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(putAuthPassword).toHaveBeenCalledWith({
        current: "correct horse",
        password: "brand new one",
      }),
    );
  });

  it("keeps what was typed, with the server's sentence, when the current password is wrong", async () => {
    putAuthPassword.mockRejectedValue(
      new ApiError(400, "invalid", "That is not your current password."),
    );
    open();
    fireEvent.click(
      await screen.findByRole("button", { name: "Change password" }),
    );
    const dialog = await screen.findByRole("dialog");
    const field = (label: string) =>
      within(dialog).getByLabelText<HTMLInputElement>(label);
    fireEvent.change(field("Current password"), { target: { value: "wrong" } });
    fireEvent.change(field("New password"), {
      target: { value: "brand new one" },
    });
    fireEvent.change(field("New password again"), {
      target: { value: "brand new one" },
    });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(
      await within(dialog).findByText("That is not your current password."),
    ).toBeTruthy();
    expect(field("Current password").value).toBe("wrong");
    expect(field("New password").value).toBe("brand new one");
  });
});
