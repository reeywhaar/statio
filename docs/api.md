# API

Two parts. `/api/v1` is the one API for the interface, for scripts and agents, and for sites
sending events, described route by route in `/api/v1/openapi.json`, which is served to anybody.
`/api/auth` is a browser's own: signing in, users, sessions and tokens.

JSON in, JSON out; paths are relative to the instance's address. Times are Unix seconds.

## One API, whoever calls it

The interface is a program like any other here: what it shows, a script can read with a token,
and what it changes, a write token can change. Two APIs, one for the interface and one for
everybody else, would be two sets of shapes to keep in step and two sets of bugs.

`POST /api/v1/events` and `POST /api/v1/events/bulk` are the routes a key opens, and
[events.md](events.md) describes them.

## Who may call what

| | session | read token | write token | key |
| --- | --- | --- | --- | --- |
| `POST /api/v1/events`, `/bulk` | | | | ✓ |
| `GET /api/v1/…` | ✓ | ✓ | ✓ | |
| every other `/api/v1/…` | ✓ | | ✓ | |
| `/api/auth/…` | ✓ | | | |

A token is sent as `Authorization: Bearer statio_token_…`, a key as `Authorization: Bearer
statio_key_…`. A session or a token reaches its user's projects and no others: somebody else's
project is `404`, as one that does not exist is, so an id says nothing about whether it is
there.

A write with the session cookie, from a page on another site, is `403 forbidden`: the cookie is
`SameSite=Lax`, and `Sec-Fetch-Site` and `Origin` are checked besides.

## Refusals

Always `{"ok": false, "code": "…", "message": "…"}`. The code is the contract; the message is
written for a person and may change.

| status | code | |
| --- | --- | --- |
| 400 | `invalid` | a body, a parameter or an id that is not what is asked for |
| 401 | `unauthenticated` | no session, token or key, or one that works no longer |
| 403 | `forbidden` | a write from another site, a read token writing, or not an admin |
| 404 | `not_found` | no such thing, or not yours |
| 409 | `conflict` | a slug or a name taken, or the last admin |
| 413 | `body_too_large` | |
| 415 | `unsupported_media_type` | a write whose body is not JSON |
| 429 | `rate_limited` | too many sign-ins, or refused tokens, keys or links, from one address |
| 500 | `internal` | |

## Projects

`GET /api/v1/projects` — `{projects: [{id, name, retention, created, visitorBadges, visitors, events, daily}]}`, by
name. `visitors` and `events` are the last 30 days', people's; `daily` is the visitors of each of
the 30 UTC days to today's, the oldest first, for the list's small chart, and the list's only.

`POST /api/v1/projects` `{name, retention}` — `201 {project}`. A name is 1 to 100 characters,
one of a user's projects' only. `retention` is `3mo`, `1y` or `forever`, the default.

`GET /api/v1/projects/{id}` — `{project}`, as the list has it, with its last 30 days; so do the
answers to `POST` and `PATCH`.

`PATCH /api/v1/projects/{id}` `{name?, retention?, visitorBadges?}` — `{project}`.
`visitorBadges` is up to 5 keys of visitor data whose values the pages show as badges under a
visitor's id, in order, `["name", "type"]`; `[]` shows none. A shorter retention deletes
what is older at once, in the background; `GET /api/v1/projects/{id}/older?retention=3mo` — `{events}` says
how many first, for the dialog to say.

`DELETE /api/v1/projects/{id}` — `204`, with its types, keys, events and visitors.

## Event types

`GET /api/v1/projects/{id}/types` — `{types: [{id, slug, label, color, created, events,
lastEvent}]}`, in the dashboard's order: as put, and those never put after, in the order they were
made.

`POST /api/v1/projects/{id}/types` `{slug, label, color?}` — `201 {type}`. A slug is 1 to 64 of
`a-z`, `0-9`, `_`, `-` and `.`, starting with a letter or a digit, one of the project's types'
only. A label is 1 to 50 characters. `color` is the number of one of the palette's twelve colors,
1 to 12; left out, the first no other type of the project has.

`PATCH /api/v1/projects/{id}/types/{typeId}` `{slug?, label?, color?}` — `{type}`. Its events
stay its own under a new slug, and a site still sending the old one is dropped `unknown_type`.

`DELETE /api/v1/projects/{id}/types/{typeId}` — `204`, with its events.

`PUT /api/v1/projects/{id}/types/order` `{types}` — `{types}`, as `GET` lists them: the types
named, by id, in this order, then the others as they were. Each once.

## Keys

`GET /api/v1/projects/{id}/keys` — `{keys: [{id, name, created, lastUsed}]}`, newest first.

`POST /api/v1/projects/{id}/keys` `{name}` — `201 {key, secret}`: `secret` is the whole key, in
this answer and nowhere else. A name, as `vyrtsev.com, production`, is 1 to 100 characters.

`DELETE /api/v1/projects/{id}/keys/{keyId}` — `204`. It stops working at once.

## The dashboard

Every route below takes the period and the filters:

| parameter | |
| --- | --- |
| `period` | `24h`, `7d`, `30d`, the default, `90d`, `12mo` or `all` |
| `who` | `people`, the default, `bots` or `all` |
| `type`, `name`, `tag` | an event type's slug, a name, a tag |
| `types` | only these types' events, slugs separated by commas: the log under the chart's lines left on |
| `referrer` | a referrer's host, or `direct` for none |
| `source`, `campaign` | a campaign's source, a campaign's name |
| `country` | an ISO 3166 code, or `unknown` |
| `browser`, `os`, `device` | as the lists name them; `device` is `desktop`, `phone`, `tablet` or `unknown` |
| `visitor` | a visitor's id, a UUID, or part of one: every visitor whose id holds it |
| `ip` | an address events came from, IPv4 or IPv6 |
| `visitor.data.<key>` | a value a site said of visitors, [events.md](events.md#a-site-can-say-who-a-visitor-is): `visitor.data.type=admin` |

Filters narrow together: every one given has to hold. A filter given more than once holds for any
of its values: `?type=play&type=like&country=DE` is plays or likes, from Germany. Each filter
written `not.` leaves its values out: `?not.visitor.data.type=admin&not.country=DE` is everybody but admins' events,
from anywhere but Germany, events with no country among them. A value no event has, as
`country=Germany`, finds no events; it is not refused.

`GET /api/v1/projects/{id}/stats` — the tiles and the chart:

```json
{
  "period": "7d", "from": 1765238400, "to": 1765843200, "step": "day",
  "totals": { "visitors": 1204, "bots": 87, "types": { "pageview": { "events": 5310, "bots": 960 }, "play": { "events": 212, "bots": 0 } } },
  "buckets": [{ "at": 1765238400, "visitors": 171, "types": { "pageview": 744, "play": 30 } }]
}
```

`step` is `hour`, `day` or `month`; `from` is the first bucket's start and `to` the last one's
end, and every bucket between is there, the empty ones too. `bots` are beside the totals whatever
`who` says, so a tile can say how many there were.

`GET /api/v1/projects/{id}/lists/{list}?limit=10` — `{rows: [{key, events, visitors, …}],
total}`, the most events first; `total` is how many rows there are past the limit too, and
`limit` is 10 to 1000. The lists:

| list | `key` is | besides |
| --- | --- | --- |
| `names` | a name: a type's with `type`, every type's without | `link`, `tags` |
| `tags` | a tag | |
| `referrers` | a host; with `referrer` given, its pages | |
| `campaigns` | a source | `medium`, `campaign` |
| `countries` | an ISO 3166 code | |
| `browsers`, `os`, `devices` | a browser, a system, a device | |
| `visitors` | a visitor's id | `bot`, `lastSeen`, `country`, `browser`, `badges` |
| `data` | a value of visitor data | `dataKey`, its key |

`GET /api/v1/projects/{id}/events?before=&after=` — the log, 100 events a page, newest first:
`{events: [{id, at, type, name, link, tag, visitor: {id, bot, badges?}, ip, country, network,
browser, os, device, userAgent}], older, newer}`. `before` and `after` are an event's id;
`older` and `newer` the ids to page with, `null` at either end. `network` is `{owner, country}`
where it is known yet, and `null` where not ([dashboard.md](dashboard.md#who-holds-an-address-is-asked-of-its-registry)).

`PATCH /api/v1/projects/{id}/events?type=…&dry=` `{name?, link?, tag?}` — `{events, dry}`: the
events the log's filters pick get the name, link or tag given, a site's mistake put right, and
`events` says how many; with `dry=true` it only counts them. `type` is required, so no query
changes a whole project; the period is all of it and `who` everybody unless given, so a change
does not leave the older events or the bots' behind. A link is a whole `http` or `https` address,
and a link or a tag `""` takes it away. The rest of each event stays: its id, moment, type,
visitor, address and user agent. Events of a name changed to one that has its own count together
under it from then on.

`DELETE /api/v1/projects/{id}/events/{eventId}` — `204`: one event, one sent by mistake. Its
visitor is seen first and last when their other events were, and goes with it if it was their
only one. Find an event's id in the log, under the filters that pick it out.

`GET /api/v1/projects/{id}/visitors/{visitorId}` — a visitor's card: `{id, ids, bot, firstSeen,
lastSeen, referrer, campaign, language, userAgents: [{userAgent, browser, os, device, lastSeen}],
addresses: [{ip, country, network, lastSeen}], data}`. `ids` is their other ids, those of the
visitors merged into them, and any of them names the card. `referrer` and `campaign` are their
first visit's, `""` and `null` for a direct one, whatever came after; `network` is `{owner, name,
range, country}`; `data` is what the site has said of them, by key. A visitor's `badges`, in the
log and the visitors list, are `[{key, value}]`: the project's `visitorBadges` keys they have, in
its order, and left out where they have none.

`POST /api/v1/projects/{id}/visitors/{visitorId}/merge` `{visitors}` — `200` and the card: the
visitors named, 1 to 100 by any of their ids, become one with this one, the same person on another
browser or device. Their events, addresses, user agents and data become theirs, a key's newest
value kept; they are seen first and last when the earliest and the latest of them were, came from
where the first seen came from, and are where and in what language the last seen was. The ids
merged become `ids`: an event sent later with one is theirs, and a filter by one finds them. A
visitor merged already is left as it is; a bot is `invalid`, every bot of a user agent being one
visitor already. A merge is not undone.

`GET /api/v1/projects/{id}/live?after=` — the last 30 minutes, under the filters but not the
period: `{now, minutes: [{at, events}], events: [ … ]}`. `now` is the visitors of the last five
minutes; `minutes` thirty of them, the oldest first; `events` the newest 50, as the log's, or
with `after`, an event's id, those since it.

## Signing in, users and sessions

The browser's own, under `/api/auth`, and never taken with a token. A wrong password, a dead link
and too many tries are `401`, `404` and `429 rate_limited`.

`POST /api/auth/login` `{name, password}` — `204`, and the cookie `statio_session`: `HttpOnly`,
`SameSite=Lax`, `Secure` over https. Names are matched without regard to case.
`POST /api/auth/logout` — `204`; this session ends.
`GET /api/auth/me` — `{version, user: {id, name, admin, zone}, geoip}`: `geoip` is `dbip`,
`file` or `off`, for the attribution DB-IP's file asks for.
`PUT /api/auth/password` `{current, password}` — `204`. Every other session of the user's ends;
a wrong `current` is `400`. A password is 8 to 72 bytes.

`PUT /api/auth/zone` `{zone}` — `{user}`. The zone the user reads the dashboard's times in, kept
with them so it follows them to another browser: `utc`, the default, or `local`, their browser's
own. Only the page uses it; every answer is the same either way.

`GET /api/auth/sessions` — `{sessions: [{id, current, ip, device, userAgent, created, lastSeen,
expires}]}`, the user's own, the one used last first. `ip` and `userAgent` are where it was last
used from; `device` is a guess from the user agent, as `Safari on iPhone`.
`DELETE /api/auth/sessions/{id}` — `204`, this one too. `DELETE /api/auth/sessions` — `204`,
every one but this.

An admin's, `403` to anybody else:

`GET /api/auth/users` — `{users: [{id, name, admin, created, hasPassword, lastSeen, projects}],
invitations: [{id, kind, name, admin, by, created, expires}]}`: users by name, and the password
links that still work, newest first. `kind` is `invitation` or `reset`; `name` is who it is for,
`""` for an invitation whose invitee chooses; `by` is who made it, `""` from the command line.
`POST /api/auth/invitations` `{name, admin}` — `201 {invitation, link}`; `name` may be `""`.
`link` is in this answer and nowhere else.
`DELETE /api/auth/invitations/{id}` — `204`.
`POST /api/auth/users/{id}/reset` — `201 {invitation, link}`: their password and sessions end
now. Not one's own, which is `400`.
`PATCH /api/auth/users/{id}` `{admin}` — `{user}`.
`DELETE /api/auth/users/{id}` — `204`, with their projects, tokens, sessions, and the links they
made or that were for them.

The last admin with a password cannot stop being one or be deleted: `409`.

A password link is `/password#<token>`. Its page asks first, then spends it, signed in or not:

`POST /api/auth/link/check` `{token}` — `{kind, name, expires}`: `kind` is `admin`,
`invitation` or `reset`, and `name` who it is for, `""` when the page asks for one.
`POST /api/auth/link` `{token, name, password}` — `204`, and the session cookie; `name` is read
only when the link asks for one. An invitation for a name somebody has is `409`.

## Tokens and agent access

Issued to a signed-in browser and never to a token:

`GET /api/auth/tokens` — `{tokens: [{id, name, scope, created, lastUsed, expires, idle, ends,
expired, temporary}]}`, the user's own, newest first. `ends` is when it stops working at the
latest, unused from now; `0` for never. `temporary` is an agent access link's token, listed only
while it works.

`POST /api/auth/tokens` `{name, scope, expiresIn, idleFor}` — `scope` is `read` or `write`; the
two lifetimes are each `1d`, `1w`, `30d`, `90d`, `180d`, `1y` or `never`. `201 {token, secret}`:
`secret` is the whole token, in this answer and nowhere else.

`DELETE /api/auth/tokens/{id}` — `204`. It stops working at once.

`POST /api/auth/tokens/{id}/extend` — `{token}`: an agent access token's thirty minutes more, from
when it would stop or from now if that is past, and never past a day from now. Another token is
`400`: it lasts as long as it was issued for.

`POST /api/auth/agent-access` `{scope}` — `201 {url, token, linkEnds}`: a link to paste into an
agent, and the temporary token it shows, which works for thirty minutes and is then deleted.
`linkEnds` is when the link stops showing it, five minutes on.

`GET /agent-access/{code}` — what the link opens, with no sign-in: a brief for the agent, in
markdown served as `text/plain`, with the token: what statio is, the user's projects and their
types, how to read and change them through `/api/v1`, and how a site sends events, so an agent
wiring up a site has what it needs. `no-store`, `noindex`, `no-referrer`. A link past its five
minutes, or never one, is `404`, and a line for fail2ban, `link refused`, with the caller's
address.

## Health

`GET /healthz` — `{ok: true, version}`, to anybody. `statio healthcheck` asks it, for a
container's healthcheck.
