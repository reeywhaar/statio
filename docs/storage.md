# Storage

## One SQLite file holds everything

`/data/statio.db`: users, sessions, tokens, projects, event types, keys, events, visitors, and
what registries said of addresses. One file is one thing to back up and one thing to restore, and
a user deleted takes their projects with them in one transaction. Passwords are kept as bcrypt;
tokens, keys, sessions and password links as SHA-256 digests, so the file read by somebody else
signs nobody in and sends no event.

`modernc.org/sqlite`, so the binary is static. WAL, one writer connection, and readers beside it:
the dashboard reads while events are written, and neither waits on the other.

## internal/store is the only package that writes SQL

The dashboard's queries are in it too. Everything else asks it in Go.

## An event is a row of numbers

An event is its project, its type, its visitor, its name, its tag, its link, its referrer, its
campaign, its user agent, its address, its country, and when it arrived. Every one of those that
is long and repeats is a number naming a row in a table of its own, `names`, `tags`, `links`,
`referrers`, `campaigns`, `user_agents`: a site's names repeat on every view, and a user agent is a
few hundred bytes. Kept once and named by a number, a year of a busy site's events stays a file
that is quick to copy, and the lists group by numbers rather than strings. The address and the
country are short, and kept on the event as they are.

A string no event names any longer is deleted with the events that named it, by the sweep below.

## A project's events are one run of rows, in the order they arrived

The events table is keyed by `(project_id, id)`, and an event's id is a UUIDv7, whose first 48 bits
are the millisecond it arrived. So a project's events over a period are one run of rows, from the
id of the period's first second to the id of its end, read in order with every column at hand and
nothing looked up elsewhere: that is what every count the dashboard makes reads. The log pages by
an id, so a page stays put while events arrive and a cursor needs no offset.

The id is made of the store's clock, and never goes back: within one millisecond the next id
counts on in the 12 bits after it. An event's `at` is read from its id, so the two never disagree.
The demo gives its invented past moments of its own.

Over a year of a busy site, half a million events, the last 30 days are counted in about a tenth
of a second and a whole year in two or three: `internal/store/scale_test.go` times them, by hand,
when a query or the layout changes. Daily totals kept beside the events are the way to make a
year as quick, and are not needed yet.

## A visitor is a project's and the site's UUID

`(project_id, uuid)`, with a number beside it that events name. A visitor keeps when they were
first and last seen, whether a bot, where they first came from and with which campaign, their
latest language, and the user agents and addresses they were seen with, each with when last. A
bot's UUID is made from the SHA-256 of its user agent, so one user agent is one visitor whatever
the site sent.

A visitor merged into another is deleted, and their UUID kept in `visitor_ids` as one of the
other's, with the ids merged into them before: an event sent with one is recorded as the other's,
and a filter by one finds them. They go with the visitor.

## A user agent is parsed once, when first seen

Into a browser, a system, a device and whether a bot, kept beside it in `user_agents`. A parser
that learns more parses the user agents again in a migration; the events stay as they were.

## Old events go every hour, and a visitor with none left goes with them

At start, every hour, and right after a type, a project or a user is deleted or a retention
changed, each project with a retention deletes the events older than it,
then the visitors with no event left, with their addresses and user agents, and the strings no
event names. Retention is about how long the project keeps what it knows of people, and a visitor
kept after their events would keep their addresses past it.

A big delete, a project's retention shortened or a type deleted, goes in batches of 10,000 rows,
each its own transaction, so events go on arriving between them. A project deleted is gone from
the interface at once, and its rows go the same way after. So are a deleted type's events: every
count leaves them out from the moment it is deleted, and the sweep deletes them right after.

## Migrations are Go, and run at start

One file each in `internal/store/migrations`, applied in order in a transaction each, and
recorded as applied. A database newer than the binary is refused at start, rather than written by
code that does not know its tables.
