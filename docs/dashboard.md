# The dashboard

A project's page shows what its events say over a period: a tile and a line for visitors and for
each event type, lists of what was counted most, the log of events, and what is happening now. It
is bananacms' and notes' stats screens, made to know nothing of pages or tracks, with where
visitors came from, their countries and their browsers besides.

## A project's page is its period and its filters, and the address holds both

`/projects/p_3f9a1c0d2b7e?period=7d&country=DE&type=play`. Back and forward, a bookmark, and a
link sent to oneself all show the same thing. The default period, 30 days, and the default
`who`, people, are left out of the address.

## Periods

| period | by |
| --- | --- |
| the last 24 hours | hour |
| the last 7, 30 or 90 days | day |
| the last 12 months, and all time | month |

Hours, days and months are UTC: the same day for everybody who looks, and an event never moves
from one day to another. All time reaches back as far as the project keeps events.

The switch in the bar across the top shows the page's times in UTC or in the reader's own zone:
the log's, a visitor's, the hours of the last 24 hours' chart and Live's minutes. It is kept with
the user, so it follows them to another browser. Days and months stay UTC's either way, since a
day is counted from UTC's midnight; an hour or a minute is the same stretch of time in any zone,
so only its label changes.

## What is counted

- **Visitors**: distinct visitors with an event in the period, under the filters.
- **Each event type**: its events, and in its lists, the visitors who had them.

**There are no visits.** An event is a visitor's at a moment. A visit, or a bounce, would be a
guess at where one stretch of a visitor's events ends, and every guess is wrong for some site.

**Bots are left out until asked for.** Every number is people's, with how many bots there were
beside the totals; `who` shows the bots alone, or everybody. A bot in a country list or a browser
list is noise in the one thing those lists are read for.

## Tiles and the chart

A tile for visitors and one for each event type, in the types' order, which the settings page puts
them in by their grips: the period's
number, and under it how many were bots. Under them a line for each, in its type's color, as a
graph or as a table; a tile turns its line off and on. The pointer over a point shows that
hour's, day's or month's numbers.

## The lists

Ten rows each, in tabs, the rest a press away, All 214…, in a dialog. Side by side in two columns
where there is room; on a phone, one group at a time, under a row of the four groups' names to
switch between them, so the log below is near:

- **What**: a tab for each event type, its names by events, with visitors; a name with a link has
  a button opening it in another tab, and a tagged name its tags under it. Tags.
- **From**: referrers by host, `direct` for none, and a host's pages once it is chosen;
  campaigns by source, with medium and campaign; countries.
- **On**: browsers, systems, devices.
- **Who**: visitors, by events, with when last seen, the country and the browser; and Data, each
  value of what sites say of visitors, by key, with its visitors.

## Any row narrows everything to it

Pressing a row in a list, a type in the log, a visitor or an address anywhere adds its filter, and every
tile, line and list is then that row's. Filters narrow together, and one filter's values are any of
them: plays or likes, from Germany.

The filters are text over the tiles, as GitHub writes a search: `type:play country:DE`, each value
marked. A `!` before a filter leaves its value out: `!visitor:…` is everybody else. The word under
the caret is completed from every list, a filter's name and then its values, and Enter takes the
text. A visitor may be written in part, as the end their badge shows. What a site says of its
visitors is `visitor.data.type:admin`, and `!visitor.data.type:admin` is everybody but admins. A
value no event has finds none, and the page shows nothing rather than an error.

A visitor shows as the end of their id, and under it a badge for each value of visitor data the
project's visitor badges name, in their order, with its key: `name:Ines`, `type:member`. The project's
settings page picks them from the keys its visitors have.

A name's page and a visitor's page are filters too. With `name`, the page has a button opening
the name's link. With `visitor`, it has the visitor's card: their id, and the ids of visitors
merged into them, any of which opens it, first and last seen, where they first came from and with which campaign, their language, their user agents
and what each was taken for, and their addresses, each with its country, who holds it, its range,
and when it was last used.

## The log

Every event under the filters, the newest first, 100 a page, Older and Newer. A page is named by
an event's id, so a page stays put while events arrive. Each row has the time, the type, the
name, a link to open where there is one, the tag, the visitor, marked when a bot, the address
with its country and who holds it, and the browser, with the whole user agent under the pointer.

## Live

The last 30 minutes, under the filters but not the period: the visitors of the last five
minutes, the events of each minute, and the newest events, each as it arrives. It asks for what
is new every five seconds while the page is open and in view, and never while it is not.

## Who holds an address is asked of its registry

After an address, who holds it, as its registry says over RDAP: in the log the owner and its
country, `Google LLC, US`, and on a visitor's card the network's name and range too. statio asks
RIPE, which answers for its own addresses and redirects to the registry holding any other, ARIN
or APNIC, so the addresses a page shows leave the server for those. It asks over TLS 1.2: the
servers this runs on drop TLS 1.3 connections to Cloudflare, which APNIC's RDAP sits behind.

Answers are kept for a week, a failed lookup for an hour, four lookups at a time, five seconds
each at most. A page does not wait for them: it shows what is known, and the lookups it asked
for finish in the background and show on the next load. A list of every visitor shows only what
is known already, and asks for nothing. Private and other unroutable addresses are not asked
about.

The country of an address is the country file's, not the registry's: a registry's country is
where the network's holder is registered, which for a cloud or a mobile carrier is often not
where the visitor is.

## DB-IP is credited on every page that shows a country from its file

Its free file is CC BY 4.0, which asks for the credit: "IP geolocation by DB-IP", linked, in the
dashboard's footer, while `STATIO_GEOIP` is `dbip`.
