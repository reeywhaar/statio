/**
 * The zone the dashboard's times are shown in: UTC, or the browser's own. Only the labels change:
 * the hours of the 24 hours' chart and Live's minutes are the zone's, while days and months stay
 * UTC's, as the server counts them, the same for everybody. The user's choice is kept on the
 * server, so it follows them to another browser, and in this one too, so that a page opens in it
 * before the server has said.
 */

import { useSyncExternalStore } from "react";

export type Zone = "utc" | "local";

const key = "zone";
const listeners = new Set<() => void>();
let current: Zone = stored();

function stored(): Zone {
  try {
    return localStorage.getItem(key) === "local" ? "local" : "utc";
  } catch {
    return "utc";
  }
}

export function readZone(): Zone {
  return current;
}

/** The zone from now on, here and in this browser's later pages. */
export function setZone(zone: Zone) {
  try {
    if (zone === "utc") localStorage.removeItem(key);
    else localStorage.setItem(key, zone);
  } catch {
    // Storage refused, as in a private window: the server's word comes with each page.
  }
  if (zone === current) return;
  current = zone;
  for (const l of listeners) l();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => {
    listeners.delete(l);
  };
}

/** The zone, drawn again when it changes. */
export function useZone(): Zone {
  return useSyncExternalStore(subscribe, readZone, readZone);
}

/** The browser's own zone, as Europe/Berlin. */
export function browserZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/** A zone's short name, written after a time: UTC, or the browser's at that moment, as GMT+3 or EST. */
export function zoneName(zone: Zone, at = Date.now() / 1000): string {
  if (zone === "utc") return "UTC";
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZoneName: "short",
  }).formatToParts(new Date(at * 1000));
  return parts.find((p) => p.type === "timeZoneName")?.value ?? "local";
}
