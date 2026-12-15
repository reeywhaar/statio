# statio

Analytics for the sites you run, sent by their servers. A site's server tells statio what
happened, a page viewed, a track played, a post liked, and statio counts it by type, name and
visitor, with where visitors came from, their countries and their browsers. One static binary,
one SQLite file, one port.

- **Projects and their event types.** A project is a site or an app; its event types are what it
  counts, as `pageview`, `play` or `like`, each with a label and a color. An event of a type the
  project does not define is dropped, and logged.
- **Events from a site's server**: `POST /api/v1/events` with one of the project's keys, saying
  the type, a name, maybe a link and a tag, and the visitor's id as the site keeps it, with their
  address and the headers of their request under `request`. A project has as many keys as it has places sending.
- **The dashboard**: a tile and a line for visitors and for each event type, over 24 hours, 7,
  30 or 90 days, 12 months or all time; the names counted most for each type; referrers,
  campaigns and countries; browsers, systems and devices; the visitors; and the log of events.
  Any row narrows everything to it, and a narrowed dashboard is a link.
- **Live**: the last 30 minutes, the visitors there now, and each event as it arrives.
- **Visitors**: one for each id a site sends, and one for each bot's user agent. A visitor's
  page says where they first came from, their browsers, and their addresses and who holds each.
- **Countries** from DB-IP's free country file, fetched each month, and **who holds an address**
  from its registry over RDAP.
- **Retention**, for each project: three months, a year, or forever, the default.
- **Users**, each with a name, a password and projects of their own. Admins invite them, with a
  link good for a day, and reset and remove them. Each sees where they are signed in, and signs
  out there. Every wrong password is a line for fail2ban to read.
- **API tokens for scripts and agents**, reading or reading and writing, on the same `/api/v1`
  the interface uses, described by an OpenAPI document at `/api/v1/openapi.json`.
- **Agent access**: a link to paste into an agent, opening a brief on this statio and its API,
  with a token. The link shows it for five minutes, and the token works for thirty and is then
  gone.
- **Backups** of the whole database, once a day, to a
  [backio](https://github.com/reeywhaar/backio) agent.

## Run it

Behind [caddy-docker-proxy](https://github.com/lucaslorentz/caddy-docker-proxy):

```yaml
# compose.yml
services:
  statio:
    image: ghcr.io/reeywhaar/statio:v1
    container_name: statio
    restart: unless-stopped
    environment:
      STATIO_PUBLIC_URL: https://statio.example.com
    volumes:
      - data:/data
    networks: [caddy]
    labels:
      caddy: statio.example.com
      caddy.reverse_proxy: "{{upstreams 80}}"

volumes:
  data:

networks:
  caddy:
    external: true
```

```sh
docker compose up -d
docker compose logs statio
```

The log has a link. Open it and choose the first admin's name and password; then add a project,
its event types and a key, and have the site's server send events with it. Other users are
invited under Users.

Locked out, or letting somebody in without signing in, a shell on the server makes a link, good
for a day, once:

```sh
docker exec statio statio user reset                    # makes an admin, or makes an existing user one, with a new password
docker exec statio statio user reset <name>             # takes that user's password away, for a new one
docker exec statio statio user invite [name] [--admin]  # lets somebody in, under that name or one they choose
```

| variable | | |
| --- | --- | --- |
| `STATIO_PUBLIC_URL` | *required* | where the interface is opened. An `https://` one makes the session cookie `Secure`; password links and agent access links start with it |
| `STATIO_TRUSTED_PROXIES` | `private` | whose `X-Forwarded-For` names the caller of a sign-in, a token or a key: addresses, ranges, `private` or `none`. Not an event's visitor, whose address the site sends |
| `STATIO_GEOIP` | `dbip` | where countries come from: `dbip`, DB-IP's free file, fetched into the data directory each month; a path to an `.mmdb` country database kept up to date some other way; or `off` |
| `STATIO_BACKUP_URL` | — | a backio agent's `POST /backup`. Unset, nothing is backed up. See [docs/backups.md](docs/backups.md) |
| `STATIO_DATA_DIR` | `/data` | where `statio.db` lives. Fixed in the image; a variable for local runs |
| `STATIO_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

**The environment is checked at startup**, and a container with something missing or malformed
refuses to start, saying which variable and why. **The data directory is never created**: a
forgotten `-v` is a startup error rather than a database that vanishes with the container.
[docs/deploy.md](docs/deploy.md) has the rest: proxies, fail2ban, users and their links, tokens,
and the country file.

## Sending events

The site's server sends them, from the visitor's request, with a key made under the project's
Keys:

```sh
curl https://statio.example.com/api/v1/events \
  -H 'Authorization: Bearer statio_key_…' \
  -H 'Content-Type: application/json' \
  -d '{
    "type": "pageview",
    "name": "/posts/hello",
    "link": "/posts/hello",
    "tag": "post",
    "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70",
    "request": {
      "ip": "203.0.113.9",
      "url": "https://example.com/posts/hello?utm_source=mastodon",
      "headers": {"User-Agent": "Mozilla/5.0 …", "Accept-Language": "en-US,en;q=0.9", "Referer": "https://mastodon.social/"}
    }
  }'
```

`202 {"accepted": true}`. A key is a secret, and no browser holds one: what a visitor
does in the page, a like or a play, goes to the site's server first, as its other requests do,
and the server sends the event. The visitor's id is the site's to keep, in a cookie or anything
else; statio counts it. A site's history goes in bulk, each event with its own `at`, to
`POST /api/v1/events/bulk`. [docs/events.md](docs/events.md) has the rest, and
[demo/site](demo/site) is a site that does all of it.

## The data directory

```
/data/
  statio.db     users, sessions, tokens, projects, keys, events and visitors: passwords as
                bcrypt, tokens, keys and sessions as digests
  geoip/        the country file, as last fetched
  backup-*/     a snapshot on its way to the backio agent, gone once sent
```

## The demo

```sh
./scripts/run_demo.sh
```

builds the image and runs it over an invented past: projects, 90 days of their events, and the
sample site at <http://site.localhost:8081>, which a stand-in for visitors browses, sending events
as it goes. Open <http://statio.localhost:8080> and sign in as **demo**, password **demodemo**;
open the sample site and your visit shows under Live. Ctrl-C stops it; `--fresh` starts over.
`STATIO_DEMO_AT=2026-03-14T15:00:00Z ./scripts/run_demo.sh` stills it at that moment instead, which is
what the screenshots are taken from. Nothing in the demo leaves the machine: the country file and
the registries are stood in for. See [docs/demo.md](docs/demo.md).

## Develop

Go 1.27 and Node 26.

```sh
go test ./...                                   # the store, the API, events, the demo
npm --prefix web ci && npm --prefix web test    # the interface
```

From a checkout:

```sh
npm --prefix web run build
mkdir -p data
STATIO_DATA_DIR=data STATIO_PUBLIC_URL=http://localhost STATIO_GEOIP=off go run . serve
```

The bundle is read from `web/dist` at startup rather than embedded, so `go test ./...` and a
checkout that never built the interface both work; the latter serves a placeholder page.
`npm --prefix web run dev` serves the interface with reloading and sends `/api` to port 80.

```
main.go             the command line: serve, demo, user, healthcheck
internal/
  config/           the environment, checked at startup
  store/            the only package that writes SQL: users, projects, events, the dashboard's
                    counts, retention; migrations/
  ingest/           POST /api/v1/events: the key, reading the request, bots, dropping
  auth/             sign-ins, sessions, password links, tokens, agent access
  api/              /api/v1 and /api/auth, refusals, the OpenAPI document
  useragent/        browser, system, device, bot
  geo/              the country file, fetched and read
  rdap/             who holds an address
  backup/           archives to a backio agent
  demo/             the invented past, and the stand-in for visitors
web/                the interface: React, TanStack Query, Tailwind
demo/               compose.yml, and site/, the sample site
scripts/            run_demo.sh, the demo
docs/               decisions
```

## More

- [docs/events.md](docs/events.md): sending events, and what statio makes of them.
- [docs/dashboard.md](docs/dashboard.md): what the dashboard counts and shows.
- [docs/api.md](docs/api.md): the HTTP API.
- [docs/deploy.md](docs/deploy.md): proxies, users, tokens, fail2ban, the country file.
- [docs/storage.md](docs/storage.md): the database, and retention.
- [docs/backups.md](docs/backups.md): backups to a backio agent, and restoring one.
- [docs/demo.md](docs/demo.md): the demo, the sample site, the screenshots.
- [docs/conventions.md](docs/conventions.md): how the code is written.
