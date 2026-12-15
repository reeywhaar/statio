import { askParams, type Ask } from "@app/api/ask";
import type { ListName } from "@app/api/types";

/** An ask as a key: its parameters in a fixed order, so the same ask is the same key. */
const askKey = (ask: Ask) => JSON.stringify(askParams(ask));

/** Every query key, in one object, so what one change makes stale is found by prefix. */
export const qk = {
  me: ["me"] as const,
  sessions: ["sessions"] as const,
  tokens: ["tokens"] as const,
  users: ["users"] as const,
  projects: ["projects"] as const,
  /** Everything of one project, under projects, so a change to it makes the list stale too. */
  project: (id: string) => ["projects", id] as const,
  types: (id: string) => ["projects", id, "types"] as const,
  keys: (id: string) => ["projects", id, "keys"] as const,
  /** What the dashboard counts, under the project, so a type changed makes it stale. */
  counts: (id: string) => ["projects", id, "counts"] as const,
  stats: (id: string, ask: Ask) =>
    ["projects", id, "counts", "stats", askKey(ask)] as const,
  list: (id: string, list: ListName, ask: Ask, limit: number, match = "") =>
    [
      "projects",
      id,
      "counts",
      "list",
      list,
      askKey(ask),
      limit,
      match,
    ] as const,
  log: (id: string, ask: Ask, types: string, before: string, after: string) =>
    [
      "projects",
      id,
      "counts",
      "log",
      askKey(ask),
      types,
      before,
      after,
    ] as const,
  visitor: (id: string, visitor: string) =>
    ["projects", id, "counts", "visitor", visitor] as const,
  live: (id: string, ask: Omit<Ask, "period">) =>
    [
      "projects",
      id,
      "counts",
      "live",
      askKey({ ...ask, period: "30d" }),
    ] as const,
};
