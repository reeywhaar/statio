import { useMemo, useSyncExternalStore } from "react";

import {
  filterKeys,
  type DataKey,
  type FilterKey,
  type FilterName,
  type Filters,
  type Period,
  type Who,
} from "@app/api/types";

/**
 * Where the app is, read from the address bar and nowhere else, so a reload, back and forward,
 * or a copied link lands on the same thing: a project's period and filters included.
 */
export type Route =
  | { page: "projects" }
  | { page: "dashboard"; project: string; view: View }
  | { page: "live"; project: string; view: View }
  | { page: "project"; project: string }
  | { page: "settings" }
  | { page: "users" }
  | { page: "missing" };

/**
 * What a project's page shows: a period, whose events, the filters, and the values left out:
 * not this visitor, not from Germany.
 */
export type View = {
  period: Period;
  who: Who;
  filters: Filters;
  not?: Filters;
};

export const periods: readonly Period[] = [
  "24h",
  "7d",
  "30d",
  "90d",
  "12mo",
  "all",
];

export const whos: readonly Who[] = ["people", "bots", "all"];

export const defaultView: View = { period: "30d", who: "people", filters: {} };

/** Whether a filter's name is one of visitor data: visitor.data. and a key a site can send. */
export function isDataKey(name: string): name is DataKey {
  return /^visitor\.data\.[A-Za-z0-9_-]{1,64}$/.test(name);
}

/** The filters a set has values for, in one order: the fixed ones, then visitor data's by key. */
export function filtersIn(filters: Filters | undefined): FilterName[] {
  if (!filters) return [];
  const data = Object.keys(filters).filter(isDataKey).toSorted() as DataKey[];
  return [...filterKeys, ...data].filter((k) => filters[k]?.length);
}

/**
 * A view as a query: the defaults left out, so the plain dashboard is the plain address, and the
 * filters in one order, so the same view is the same link.
 */
export function viewQuery(view: View): string {
  const s = new URLSearchParams();
  if (view.period !== defaultView.period) s.set("period", view.period);
  if (view.who !== defaultView.who) s.set("who", view.who);
  for (const k of filtersIn(view.filters)) {
    for (const v of view.filters[k] ?? []) s.append(k, v);
  }
  for (const k of filtersIn(view.not)) {
    for (const v of view.not?.[k] ?? []) s.append(`not.${k}`, v);
  }
  const rendered = s.toString();
  return rendered ? `?${rendered}` : "";
}

/** A view from a query. A value it does not offer is its default, rather than a page that cannot be drawn. */
export function parseView(params: URLSearchParams): View {
  const period = params.get("period") as Period | null;
  const who = params.get("who") as Who | null;
  const read = (prefix: string): Filters => {
    const out: Filters = {};
    const data = [...new Set(params.keys())]
      .map((k) => (k.startsWith(prefix) ? k.slice(prefix.length) : ""))
      .filter(isDataKey);
    for (const k of [...filterKeys, ...data]) {
      const values = [...new Set(params.getAll(prefix + k).filter(Boolean))];
      if (values.length) out[k] = values;
    }
    return out;
  };
  const not = read("not.");
  return {
    period: period && periods.includes(period) ? period : defaultView.period,
    who: who && whos.includes(who) ? who : defaultView.who,
    filters: read(""),
    ...(Object.keys(not).length ? { not } : {}),
  };
}

/** The view with more filters, or only these values for ones it has: a row picked. */
export function withFilters(view: View, set: Filters): View {
  return { ...view, filters: { ...view.filters, ...set } };
}

/**
 * The view narrowed to one value of a filter, as a row or a value in the log is pressed. An
 * address, or a value of visitor data, is everybody's who has it, so it takes a visitor filter
 * off; a visitor is one person, whose data says nothing more, so it takes data filters off.
 */
export function narrowed(view: View, key: FilterName, value: string): View {
  const filters: Filters = { ...view.filters, [key]: [value] };
  if (key === "ip" || isDataKey(key)) delete filters.visitor;
  if (key === "visitor") {
    for (const k of Object.keys(filters).filter(isDataKey)) delete filters[k];
  }
  // A value kept is not one left out as well.
  const left = view.not?.[key]?.filter((v) => v !== value);
  const not: Filters = { ...view.not };
  if (left?.length) not[key] = left;
  else delete not[key];
  return { ...view, filters, not };
}

/** The types whose events a view can hold: those its filters name, less those they leave out. */
export function typesIn<T extends { slug: string }>(
  view: { filters: Filters; not?: Filters },
  types: readonly T[],
): readonly T[] {
  const chosen = view.filters.type;
  const left = view.not?.type ?? [];
  return types.filter(
    (t) =>
      (!chosen?.length || chosen.includes(t.slug)) && !left.includes(t.slug),
  );
}

/** Whether a view narrows to anything: a filter or a value left out. */
export function narrowing(view: View): boolean {
  return filtersIn(view.filters).length > 0 || filtersIn(view.not).length > 0;
}

/** The view with one more value for a filter, which then holds for any of them. */
export function withFilter(view: View, key: FilterKey, value: string): View {
  const now = view.filters[key] ?? [];
  if (now.includes(value)) return view;
  return { ...view, filters: { ...view.filters, [key]: [...now, value] } };
}

/** The view without one of a filter's values, or without the filter when none is named. */
export function withoutFilter(
  view: View,
  key: FilterKey,
  value?: string,
): View {
  const filters = { ...view.filters };
  const rest =
    value === undefined ? [] : (filters[key] ?? []).filter((v) => v !== value);
  if (rest.length) filters[key] = rest;
  else delete filters[key];
  return { ...view, filters };
}

const enc = encodeURIComponent;

export const paths = {
  projects: "/",
  dashboard: (id: string, view: View = defaultView) =>
    `/projects/${enc(id)}${viewQuery(view)}`,
  live: (id: string, view: View = defaultView) =>
    `/projects/${enc(id)}/live${viewQuery(view)}`,
  project: (id: string) => `/projects/${enc(id)}/settings`,
  settings: "/settings",
  users: "/users",
};

/** A project's id as statio makes them; anything else names no page. */
const projectId = /^p_[0-9a-z]+$/i;

/** A route from an address: its path, and its query for a project's view. */
export function parse(address: string): Route {
  const at = address.indexOf("?");
  const path = at < 0 ? address : address.slice(0, at);
  const params = new URLSearchParams(at < 0 ? "" : address.slice(at + 1));
  let parts: string[];
  try {
    parts = path.split("/").filter(Boolean).map(decodeURIComponent);
  } catch {
    return { page: "missing" };
  }
  const [first, id, sub] = parts;
  if (parts.length === 0) return { page: "projects" };
  if (first === "settings" && parts.length === 1) return { page: "settings" };
  if (first === "users" && parts.length === 1) return { page: "users" };
  if (first === "projects" && id && projectId.test(id)) {
    if (parts.length === 2) {
      return { page: "dashboard", project: id, view: parseView(params) };
    }
    if (parts.length === 3 && sub === "live") {
      return { page: "live", project: id, view: parseView(params) };
    }
    if (parts.length === 3 && sub === "settings") {
      return { page: "project", project: id };
    }
  }
  return { page: "missing" };
}

const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("popstate", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("popstate", listener);
  };
}

const here = () => window.location.pathname + window.location.search;

/*
 * Scroll is kept by the island, entry by entry, rather than by the browser, which restores it
 * the moment Back is pressed: before the page has drawn again and is tall enough to hold it, so a
 * list far down the dashboard came back at the top.
 */
const positions = new Map<string, number>();
const frame = (f: () => void) =>
  typeof window.requestAnimationFrame === "function"
    ? window.requestAnimationFrame(f)
    : window.setTimeout(f, 16);
const newKey = () => Math.random().toString(36).slice(2);
let current = "";

/** The entry's key, given to an entry that has none: the one the page loaded with. */
function entryKey(): string {
  const state = window.history.state as { key?: string } | null;
  if (state?.key) return state.key;
  const key = newKey();
  window.history.replaceState({ ...state, key }, "");
  return key;
}

/** Puts the page at y once it is tall enough, trying for a second while it draws. */
function restore(y: number) {
  let tries = 0;
  const step = () => {
    window.scrollTo(0, y);
    if (Math.abs(window.scrollY - y) > 1 && tries++ < 60) frame(step);
  };
  frame(step);
}

if (typeof window !== "undefined" && typeof window.history !== "undefined") {
  window.history.scrollRestoration = "manual";
  current = entryKey();
  let queued = false;
  window.addEventListener(
    "scroll",
    () => {
      if (queued) return;
      queued = true;
      frame(() => {
        queued = false;
        positions.set(current, window.scrollY);
      });
    },
    { passive: true },
  );
  window.addEventListener("popstate", () => {
    current = entryKey();
    restore(positions.get(current) ?? 0);
  });
}

/**
 * Moves within the island, as a link does, without loading another document, and starts at the
 * top, where what was picked shows: the tiles and chart narrowed to it, a visitor's card. Back
 * returns to where the page was. stay keeps the page where it is: a filter changed in the bar
 * pinned over the page, whose reader is somewhere down it.
 */
export function go(
  address: string,
  { replace = false, stay = false }: { replace?: boolean; stay?: boolean } = {},
) {
  if (address === here()) return;
  positions.set(current, window.scrollY);
  if (replace) {
    window.history.replaceState({ key: current }, "", address);
  } else {
    current = newKey();
    window.history.pushState({ key: current }, "", address);
  }
  for (const listener of listeners) listener();
  if (!replace && !stay) window.scrollTo(0, 0);
}

export function useRoute(): Route {
  const address = useSyncExternalStore(subscribe, here);
  return useMemo(() => parse(address), [address]);
}
