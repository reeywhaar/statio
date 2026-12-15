# The demo

```sh
./scripts/run_demo.sh
```

builds the image from the checkout and runs it with docker compose, `demo/compose.yml`:

| | |
| --- | --- |
| <http://statio.localhost:8080> | statio, `statio demo`; sign in as **demo**, password **demodemo** |
| <http://site.localhost:8081> | the sample site, sending its events to it |

Ctrl-C stops it; `--fresh` starts over, signed out, with a new past. `DEMO_PORT` and
`DEMO_SITE_PORT` move the ports.

## The demo is statio itself over an invented past

`statio demo` is `statio serve` with a store it fills first, when `demo` has no projects yet:
users, `demo` an admin and `ines` and `tomas` who are not, so Users has rows to show, every one's
password `demodemo`; `demo`'s projects, Harbor Tapes, the sample site's own, and Slow Kitchen, a
blog, with their event types and keys; and 90 days of invented events from a few thousand
invented visitors. A week has its weekends and a day its nights, a post goes round on
a link aggregator now and then, a newsletter brings its campaign, phones outnumber desktops, and
crawlers come by every hour. The project's sites, posts, tracks and people are invented, and so
are their addresses.

Everything else is the real statio: the store, the dashboard, sign-ins, tokens, agent access, the
sweep.

## Nothing in the demo goes out to the network

The two things statio asks of the world are stood in for. The country file is one the demo
writes, covering the address ranges set aside for documentation, `192.0.2.0/24`,
`198.51.100.0/24`, `203.0.113.0/24` and `2001:db8::/32`, cut into blocks each given a country;
the invented visitors' addresses are in those blocks. RDAP answers come from a table of invented
networks.

## Live, the demo keeps happening

A stand-in for visitors browses the sample site every few seconds, as one invented visitor or
another: it opens pages, plays tracks, likes posts, and now and then crawls as a bot. The site
sends each event through the real `POST /api/v1/events` with a key of the demo's project, so the
whole way in is the real one, and Live has something to show. Open the sample site yourself and
your own visit is there; sign in with a name, and your visits carry it as visitor data, so the
log shows it beside your id and `visitor.data.type:member` finds you.

## STATIO_DEMO_AT stills it

`STATIO_DEMO_AT=2026-03-14T15:00:00Z ./scripts/run_demo.sh` makes the past end at that moment,
from a seed the moment gives, stops statio's clock there, and sends the stand-in for visitors home:
the same projects, events and visitors on every run, and nothing happening. The screenshots are
taken from it. A stilled demo always starts with a fresh volume: a past kept from another run ends
at another moment.

The rest of what `statio demo` reads is set by `demo/compose.yml`:

| variable | |
| --- | --- |
| `STATIO_DEMO_KEY` | Harbor Tapes' key, which the sample site is given as its `STATIO_KEY` |
| `STATIO_DEMO_SITE` | where the stand-in for visitors finds the sample site, `http://site:8081` |
| `STATIO_DEMO_SITE_URL` | the sample site's own address, which the invented past's links start with |

## The sample site is example code first

`demo/site/main.go`, the standard library and nothing else, short enough to read through: a
few pages, a visitor's cookie, the visitor's address behind a proxy, a pageview sent after each
page served, a like button and a player that post to the site's own server, which checks them and
sends them on, a sign-in that is a name in a cookie, sent as the visitor's data with each event,
and every event sent in the background with a two-second limit. It runs alone
against any statio:

```sh
STATIO_URL=https://statio.example.com STATIO_KEY=statio_key_… go run ./demo/site
```

In the demo it trusts `X-Forwarded-For` from the stand-in for visitors, which is how the invented
visitors' addresses reach it, as a real proxy's would.

## Screenshots

```sh
npm --prefix web run screenshots
```

builds the demo's image, starts it stilled under a name of its own on a free port, walks the
interface in headless Chromium and overwrites the PNGs in `docs/screenshots`. Everything it starts
is removed on the way out. `docs/screenshots/README.md`, beside the pictures, has its knobs.
