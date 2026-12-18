import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { qk } from "@app/api/keys";
import type { Me } from "@app/api/types";
import { ZoneSwitch } from "@app/islands/app/ZoneSwitch";
import { mount } from "@app/test/harness";
import { readZone, setZone } from "@app/zone";

const api = { putAuthZone: vi.fn() };

vi.mock("@app/api/actions", () => ({
  putAuthZone: (b: unknown) => api.putAuthZone(b),
}));

afterEach(() => {
  vi.clearAllMocks();
  setZone("utc");
});

const me = (zone: "utc" | "local"): Me => ({
  version: "dev",
  user: { id: "u_1", name: "keeper", admin: true, zone },
  geoip: "off",
});

function open() {
  const view = mount(<ZoneSwitch />);
  view.client.setQueryData(qk.me, me("utc"));
  return {
    ...view,
    group: screen.getByRole("group", { name: "Time zone" }),
  };
}

const pressed = (group: HTMLElement) =>
  [...group.querySelectorAll("[aria-pressed=true]")].map((b) => b.textContent);

describe("the time zone", () => {
  it("changes at once, and is kept with the user", async () => {
    api.putAuthZone.mockResolvedValue({ user: me("local").user });
    const { client, group } = open();
    expect(pressed(group)).toEqual(["UTC"]);
    fireEvent.click(within(group).getByRole("button", { name: "Local" }));
    expect(readZone()).toBe("local");
    expect(pressed(group)).toEqual(["Local"]);
    await waitFor(() =>
      expect(api.putAuthZone).toHaveBeenCalledWith({ zone: "local" }),
    );
    await waitFor(() =>
      expect(client.getQueryData<Me>(qk.me)?.user.zone).toBe("local"),
    );
    expect(localStorage.getItem("zone")).toBe("local");
  });

  it("goes back when the server will not keep it", async () => {
    api.putAuthZone.mockRejectedValue(new Error("refused"));
    const { group } = open();
    fireEvent.click(within(group).getByRole("button", { name: "Local" }));
    await waitFor(() => expect(readZone()).toBe("utc"));
    expect(pressed(group)).toEqual(["UTC"]);
  });
});
