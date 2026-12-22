/**
 * What the API takes and answers with: docs/api.md, with every shape it leaves open settled here,
 * which makes this file the contract. Times are Unix seconds; a time that has not happened yet,
 * a key never used, is 0. A string the server has nothing for is "", never null; null is kept
 * for what may be known later, as a network, and for the log's ends.
 */

import type { Zone } from "@app/zone";

/** A refusal, whatever the route: the code is the contract, the message is for a person. */
export type Refusal = { ok: false; code: string; message: string };

// Signing in, users and sessions

/** Where countries come from: DB-IP's file, which asks to be credited, another file, or none. */
export type GeoIP = "dbip" | "file" | "off";

export type User = {
  id: string;
  name: string;
  admin: boolean;
  /** The zone they read the dashboard's times in: UTC, or their browser's own. */
  zone: Zone;
};

/** PUT /api/auth/zone */
export type ZoneBody = { zone: Zone };

/** GET /api/auth/me */
export type Me = { version: string; user: User; geoip: GeoIP };

/** POST /api/auth/login */
export type LoginBody = { name: string; password: string };

/** PUT /api/auth/password */
export type PasswordBody = { current: string; password: string };

/** One of the signed-in user's sessions: a browser signed in as them. */
export type SessionInfo = {
  id: string;
  /** This browser's. */
  current: boolean;
  /** Where it was last used from, "" when not known. */
  ip: string;
  /** A guess from userAgent, as "Safari on iPhone"; "" when there is none. */
  device: string;
  userAgent: string;
  created: number;
  lastSeen: number;
  expires: number;
};

/** GET /api/auth/sessions */
export type Sessions = { sessions: SessionInfo[] };

/** A user as an admin sees them. */
export type UserRow = {
  id: string;
  name: string;
  admin: boolean;
  created: number;
  /** False for one whose password was reset, until they set another. */
  hasPassword: boolean;
  /** When one of their sessions was last used, 0 for never. */
  lastSeen: number;
  /** How many projects they have, which go with them. */
  projects: number;
};

export type LinkKind = "admin" | "invitation" | "reset";

/** A password link that still works, as an admin sees it. */
export type Invitation = {
  id: string;
  kind: Exclude<LinkKind, "admin">;
  /** Who it is for; "" for an invitation whose invitee chooses. */
  name: string;
  /** Whether whoever uses it is an admin. */
  admin: boolean;
  /** Who made it, "" from the command line. */
  by: string;
  created: number;
  expires: number;
};

/** GET /api/auth/users */
export type Users = { users: UserRow[]; invitations: Invitation[] };

/** POST /api/auth/invitations */
export type InvitationBody = { name: string; admin: boolean };

/** POST /api/auth/invitations and POST /api/auth/users/{id}/reset: the link, this once. */
export type MadeLink = { invitation: Invitation; link: string };

/** PATCH /api/auth/users/{id} */
export type UserPatch = { admin: boolean };

/** POST /api/auth/link/check: what a password link is for, asked before it is spent. */
export type LinkInfo = { kind: LinkKind; name: string; expires: number };

/** POST /api/auth/link */
export type LinkBody = { token: string; name: string; password: string };

// Tokens and agent access

export type Scope = "read" | "write";

/** How long a token lasts, and how long unused. */
export type Lifetime = "1d" | "1w" | "30d" | "90d" | "180d" | "1y" | "never";

/** An API token as it is listed: never its secret. */
export type Token = {
  id: string;
  name: string;
  scope: Scope;
  created: number;
  /** 0 for never. */
  lastUsed: number;
  /** When it stops however it is used, 0 for never. */
  expires: number;
  /** Seconds it lasts unused, 0 for for ever. */
  idle: number;
  /** When it stops working at the latest, unused from now; 0 for never. */
  ends: number;
  expired: boolean;
  /** An agent access link's, listed only while it works. */
  temporary: boolean;
};

/** GET /api/auth/tokens */
export type Tokens = { tokens: Token[] };

/** POST /api/auth/tokens */
export type TokenBody = {
  name: string;
  scope: Scope;
  expiresIn: Lifetime;
  idleFor: Lifetime;
};

/** POST /api/auth/tokens: the token, this once. */
export type MadeToken = { token: Token; secret: string };

/**
 * POST /api/auth/tokens/{id}/extend answers {token}: an agent access token's thirty minutes more,
 * from when it would stop or from now if that is past, never past a day from now; another token
 * is 400.
 */

/** POST /api/auth/agent-access: the link, and the temporary token it shows. */
export type AgentAccess = { url: string; token: Token; linkEnds: number };

// Projects, types and keys

export type Retention = "3mo" | "1y" | "forever";

export type Project = {
  id: string;
  name: string;
  retention: Retention;
  created: number;
  /** The keys of visitor data whose values show as badges under a visitor's id: name, type. */
  visitorBadges: string[];
  /** The last 30 days', people's, in the list and on its own alike. */
  visitors: number;
  events: number;
  /** The list's only: visitors each of the 30 UTC days to today, the oldest first. */
  daily?: number[];
};

/** GET /api/v1/projects */
export type Projects = { projects: Project[] };

/** POST /api/v1/projects */
export type ProjectBody = { name: string; retention: Retention };

/** PATCH /api/v1/projects/{id} */
export type ProjectPatch = {
  name?: string;
  retention?: Retention;
  visitorBadges?: string[];
};

/** POST, GET and PATCH /api/v1/projects/{id} */
export type ProjectAnswer = { project: Project };

/** GET /api/v1/projects/{id}/older?retention=: how many events a shorter retention deletes. */
export type Older = { events: number };

export type EventType = {
  id: string;
  slug: string;
  label: string;
  /** Its palette color's number, from 1: --color-series-{color}. */
  color: number;
  created: number;
  events: number;
  /** 0 for none yet. */
  lastEvent: number;
};

/** GET /api/v1/projects/{id}/types, in the order they were made. */
export type EventTypes = { types: EventType[] };

/** POST /api/v1/projects/{id}/types; color left out is the first no other type has. */
export type EventTypeBody = { slug: string; label: string; color?: number };

/** PATCH /api/v1/projects/{id}/types/{typeId} */
export type EventTypePatch = { slug?: string; label?: string; color?: number };

/** POST and PATCH of a type. */
export type EventTypeAnswer = { type: EventType };

export type Key = {
  id: string;
  name: string;
  created: number;
  /** To the minute, 0 for never. */
  lastUsed: number;
};

/** GET /api/v1/projects/{id}/keys, newest first. */
export type Keys = { keys: Key[] };

/** POST /api/v1/projects/{id}/keys: the key, and its secret this once. */
export type MadeKey = { key: Key; secret: string };

// The dashboard

export type Period = "24h" | "7d" | "30d" | "90d" | "12mo" | "all";

export type Who = "people" | "bots" | "all";

/** The filters, as the query names them: each one given has to hold. */
export const filterKeys = [
  "type",
  "name",
  "tag",
  "referrer",
  "source",
  "campaign",
  "country",
  "browser",
  "os",
  "device",
  "visitor",
  "ip",
] as const;

export type FilterKey = (typeof filterKeys)[number];

/** A filter of what sites say of visitors: visitor.data.type. */
export type DataKey = `visitor.data.${string}`;

/** Any filter: one of the fixed ones, or one of visitor data. */
export type FilterName = FilterKey | DataKey;

/** The filters in force: each filter's values, any of which holds (plays or likes). */
export type Filters = Partial<Record<FilterKey, string[]>> & {
  [key: DataKey]: string[] | undefined;
};

export type Step = "hour" | "day" | "month";

/** A bucket of the chart: an hour, a day or a month from at, UTC. */
export type Bucket = {
  at: number;
  visitors: number;
  /** Events by type slug; a type with none in the bucket may be left out. */
  types: Record<string, number>;
};

/**
 * GET /api/v1/projects/{id}/stats. from is the first bucket's start and to the end of the last,
 * not included; buckets are oldest first, one for each step between, those with nothing
 * included.
 */
export type Stats = {
  period: Period;
  from: number;
  to: number;
  step: Step;
  totals: {
    visitors: number;
    /** Bot visitors, whatever who says. */
    bots: number;
    /** By type slug: its events under who, and its bots' events whatever who says. */
    types: Record<string, { events: number; bots: number }>;
  };
  buckets: Bucket[];
};

export type ListName =
  | "names"
  | "tags"
  | "referrers"
  | "campaigns"
  | "countries"
  | "browsers"
  | "os"
  | "devices"
  | "visitors"
  | "data";

/**
 * A list's row. key is the value its list's filter takes, so pressing the row filters by it:
 * `direct` for no referrer, `unknown` for no country, browser, system or device. Each list adds
 * its own: names their link, campaigns their medium and campaign, visitors the rest.
 */
export type ListRow = {
  key: string;
  events: number;
  visitors: number;
  /** names: where the name points, "" for nowhere. */
  link?: string;
  /** names: its tags, as the filters leave them, in order; none for a name never tagged. */
  tags?: string[];
  /** campaigns: a row each source, medium and campaign; "" for none of either. */
  medium?: string;
  campaign?: string;
  /** visitors; badges are the values of their data the project shows under their id. */
  bot?: boolean;
  lastSeen?: number;
  country?: string;
  browser?: string;
  badges?: Badge[];
  /** data: the key whose value key is. */
  dataKey?: string;
};

/** A value of a visitor's data shown under their id, with its key: name, Oscar. */
export type Badge = { key: string; value: string };

/** GET /api/v1/projects/{id}/lists/{list}: total is how many rows there are, the limit aside. */
export type List = { rows: ListRow[]; total: number };

/** Who holds an address, as the log has it. */
export type LogNetwork = { owner: string; country: string };

/** An event, as the log and Live show it. "" for what it does not have. */
export type LogEvent = {
  /** A UUIDv7. */
  id: string;
  at: number;
  /** Its type's slug. */
  type: string;
  name: string;
  link: string;
  tag: string;
  /** badges are the values of the visitor's data the project shows under their id. */
  visitor: { id: string; bot: boolean; badges?: Badge[] };
  ip: string;
  country: string;
  /** null until its registry has been asked. */
  network: LogNetwork | null;
  browser: string;
  os: string;
  device: string;
  userAgent: string;
};

/**
 * GET /api/v1/projects/{id}/events: a page of 100, newest first. older is the id to send as
 * before for the page under this one, newer the id to send as after for the one above; null at
 * either end.
 */
export type LogPage = {
  events: LogEvent[];
  older: string | null;
  newer: string | null;
};

/** Who holds an address, as a visitor's card has it. */
export type Network = {
  owner: string;
  name: string;
  range: string;
  country: string;
};

/** The utm_* parameters, and ref as the source where there is no utm_source; "" for none. */
export type Campaign = {
  source: string;
  medium: string;
  campaign: string;
  term: string;
  content: string;
};

/** GET /api/v1/projects/{id}/visitors/{visitorId} */
export type VisitorCard = {
  /** The UUID the site sent, or a bot's, made from its user agent. */
  id: string;
  /** Their other ids, those of the visitors merged into them; any of them names the card. */
  ids: string[];
  bot: boolean;
  firstSeen: number;
  lastSeen: number;
  /** Where they first came from, "" for nowhere known. */
  referrer: string;
  /** With which campaign, null for none. */
  campaign: Campaign | null;
  /** The first tag of their latest Accept-Language, "" for none. */
  language: string;
  userAgents: {
    userAgent: string;
    browser: string;
    os: string;
    device: string;
    lastSeen: number;
  }[];
  addresses: {
    ip: string;
    country: string;
    network: Network | null;
    lastSeen: number;
  }[];
  /** What the site has said of them, by key. */
  data: Record<string, string>;
};

/**
 * GET /api/v1/projects/{id}/live: now is the visitors of the last five minutes, minutes thirty
 * of them oldest first, events the newest 50 newest first, or with after, those since it.
 */
export type Live = {
  now: number;
  minutes: { at: number; events: number }[];
  events: LogEvent[];
};
