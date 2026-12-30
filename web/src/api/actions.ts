import { askParams, type Ask } from "@app/api/ask";
import { query, request } from "@app/api/transport";
import type {
  AgentAccess,
  EventTypeAnswer,
  EventTypeBody,
  EventTypePatch,
  EventTypes,
  InvitationBody,
  Keys,
  LinkBody,
  LinkInfo,
  List,
  ListName,
  Live,
  LoginBody,
  LogPage,
  MadeKey,
  MadeLink,
  MadeToken,
  Me,
  Older,
  PasswordBody,
  User,
  ZoneBody,
  ProjectAnswer,
  ProjectBody,
  ProjectPatch,
  Projects,
  Retention,
  Scope,
  Sessions,
  Stats,
  Token,
  TokenBody,
  Tokens,
  UserPatch,
  UserRow,
  Users,
  VisitorCard,
} from "@app/api/types";

/** Named mechanically from the route, so a call site and a handler find each other by grep. */

const enc = encodeURIComponent;

// Signing in

export const postAuthLogin = (body: LoginBody) =>
  request<void>("/api/auth/login", { method: "POST", body });

export const postAuthLogout = () =>
  request<void>("/api/auth/logout", { method: "POST" });

export const getAuthMe = () => request<Me>("/api/auth/me");

export const putAuthPassword = (body: PasswordBody) =>
  request<void>("/api/auth/password", { method: "PUT", body });

export const putAuthZone = (body: ZoneBody) =>
  request<{ user: User }>("/api/auth/zone", { method: "PUT", body });

export const getAuthSessions = () => request<Sessions>("/api/auth/sessions");

export const deleteAuthSessionsById = (id: string) =>
  request<void>(`/api/auth/sessions/${enc(id)}`, { method: "DELETE" });

export const deleteAuthSessions = () =>
  request<void>("/api/auth/sessions", { method: "DELETE" });

export const postAuthLinkCheck = (body: { token: string }) =>
  request<LinkInfo>("/api/auth/link/check", { method: "POST", body });

export const postAuthLink = (body: LinkBody) =>
  request<void>("/api/auth/link", { method: "POST", body });

// Users, an admin's

export const getAuthUsers = () => request<Users>("/api/auth/users");

export const postAuthInvitations = (body: InvitationBody) =>
  request<MadeLink>("/api/auth/invitations", { method: "POST", body });

export const deleteAuthInvitationsById = (id: string) =>
  request<void>(`/api/auth/invitations/${enc(id)}`, { method: "DELETE" });

export const postAuthUsersByIdReset = (id: string) =>
  request<MadeLink>(`/api/auth/users/${enc(id)}/reset`, { method: "POST" });

export const patchAuthUsersById = (id: string, body: UserPatch) =>
  request<{ user: UserRow }>(`/api/auth/users/${enc(id)}`, {
    method: "PATCH",
    body,
  });

export const deleteAuthUsersById = (id: string) =>
  request<void>(`/api/auth/users/${enc(id)}`, { method: "DELETE" });

// Tokens and agent access

export const getAuthTokens = () => request<Tokens>("/api/auth/tokens");

export const postAuthTokens = (body: TokenBody) =>
  request<MadeToken>("/api/auth/tokens", { method: "POST", body });

export const deleteAuthTokensById = (id: string) =>
  request<void>(`/api/auth/tokens/${enc(id)}`, { method: "DELETE" });

/** An agent's token, thirty minutes more. */
export const postAuthTokensByIdExtend = (id: string) =>
  request<{ token: Token }>(`/api/auth/tokens/${enc(id)}/extend`, {
    method: "POST",
  });

export const postAuthAgentAccess = (body: { scope: Scope }) =>
  request<AgentAccess>("/api/auth/agent-access", { method: "POST", body });

// Projects

export const getProjects = () => request<Projects>("/api/v1/projects");

export const postProjects = (body: ProjectBody) =>
  request<ProjectAnswer>("/api/v1/projects", { method: "POST", body });

export const getProjectsById = (id: string) =>
  request<ProjectAnswer>(`/api/v1/projects/${enc(id)}`);

export const patchProjectsById = (id: string, body: ProjectPatch) =>
  request<ProjectAnswer>(`/api/v1/projects/${enc(id)}`, {
    method: "PATCH",
    body,
  });

export const deleteProjectsById = (id: string) =>
  request<void>(`/api/v1/projects/${enc(id)}`, { method: "DELETE" });

export const getProjectsByIdOlder = (id: string, retention: Retention) =>
  request<Older>(`/api/v1/projects/${enc(id)}/older${query({ retention })}`);

export const getProjectsByIdTypes = (id: string) =>
  request<EventTypes>(`/api/v1/projects/${enc(id)}/types`);

export const postProjectsByIdTypes = (id: string, body: EventTypeBody) =>
  request<EventTypeAnswer>(`/api/v1/projects/${enc(id)}/types`, {
    method: "POST",
    body,
  });

export const patchProjectsByIdTypesById = (
  id: string,
  typeId: string,
  body: EventTypePatch,
) =>
  request<EventTypeAnswer>(`/api/v1/projects/${enc(id)}/types/${enc(typeId)}`, {
    method: "PATCH",
    body,
  });

/** The project's event types in this order, by id: the listed first, then the rest as they were. */
export const putProjectsByIdTypesOrder = (id: string, types: string[]) =>
  request<EventTypes>(`/api/v1/projects/${enc(id)}/types/order`, {
    method: "PUT",
    body: { types },
  });

export const deleteProjectsByIdTypesById = (id: string, typeId: string) =>
  request<void>(`/api/v1/projects/${enc(id)}/types/${enc(typeId)}`, {
    method: "DELETE",
  });

export const getProjectsByIdKeys = (id: string) =>
  request<Keys>(`/api/v1/projects/${enc(id)}/keys`);

export const postProjectsByIdKeys = (id: string, body: { name: string }) =>
  request<MadeKey>(`/api/v1/projects/${enc(id)}/keys`, {
    method: "POST",
    body,
  });

export const deleteProjectsByIdKeysById = (id: string, keyId: string) =>
  request<void>(`/api/v1/projects/${enc(id)}/keys/${enc(keyId)}`, {
    method: "DELETE",
  });

// The dashboard

export const getProjectsByIdStats = (
  id: string,
  ask: Ask,
  signal?: AbortSignal,
) =>
  request<Stats>(`/api/v1/projects/${enc(id)}/stats${query(askParams(ask))}`, {
    signal,
  });

/** A list; the names list takes the type it is of, beside any type filter. */
/** match, when given, keeps to the rows whose value holds it: what a typed filter suggests. */
export const getProjectsByIdListsByList = (
  id: string,
  list: ListName,
  ask: Ask,
  limit: number,
  signal?: AbortSignal,
  match?: string,
) =>
  request<List>(
    `/api/v1/projects/${enc(id)}/lists/${list}${query({ ...askParams(ask), limit, match })}`,
    { signal },
  );

/** types, when given, keeps the log to those types: the chart's lines left on. */
export const getProjectsByIdEvents = (
  id: string,
  ask: Ask,
  page: { before?: string; after?: string },
  signal?: AbortSignal,
  types?: readonly string[],
) =>
  request<LogPage>(
    `/api/v1/projects/${enc(id)}/events${query({ ...askParams(ask), types: types?.join(","), ...page })}`,
    { signal },
  );

export const getProjectsByIdVisitorsById = (id: string, visitor: string) =>
  request<VisitorCard>(`/api/v1/projects/${enc(id)}/visitors/${enc(visitor)}`);

/** Live is under the filters and whose events, never the period. */
export const getProjectsByIdLive = (
  id: string,
  ask: Omit<Ask, "period">,
  after?: string,
) =>
  request<Live>(
    `/api/v1/projects/${enc(id)}/live${query({ ...askParams({ ...ask, period: "30d" }), after })}`,
  );
