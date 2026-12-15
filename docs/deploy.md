# Deploy

## One container, one volume, one port

`ghcr.io/reeywhaar/statio:v1` is one static binary, the interface's bundle and nothing else.
It listens on `:80` inside the container, remapped with `-p` or reached by a proxy, and keeps
everything in the data directory, `/data`. A push to `main` that passes the tests publishes
`:latest` and `:v1`.

## The environment is checked at startup, and the data directory is never created

A container with something missing or malformed in its environment refuses to start, saying
which variable and why.

Mounting the data directory is the statement of where the data lives, so a forgotten `-v` is a
startup error rather than a database that vanishes with the container. The image declares no
`VOLUME` for the same reason.

## The caller is the first X-Forwarded-For hop that is not a trusted proxy

The interface sits behind a proxy, so the connection statio sees is the proxy's. Each proxy
appends who it accepted to `X-Forwarded-For`, so statio reads the header right to left, stepping
over trusted proxies; the first hop that is not one is the caller. From a peer that is not a
trusted proxy, the header is the caller's own claim, and believing it would let a stranger choose
the address fail2ban bans. `X-Real-IP` is never read: a proxy that does not set it passes the
caller's along.

`STATIO_TRUSTED_PROXIES` names them: addresses, ranges, `private`, or `none`, separated by commas
or spaces. `private`, the default, is 10/8, 172.16/12, 192.168/16, fc00::/7 and loopback: right
for Caddy on the same Docker network.

This is the caller of a sign-in, a session, a token or a key: whoever is talking to statio. A
visitor's address is in the event, as the site worked it out ([events.md](events.md#the-address-is-the-sites-to-work-out)).

## A user exists because somebody with the log opened a link

When nobody can sign in as an admin, a new data directory or the last admin with a password
gone, statio logs a link at startup:

```sh
docker logs statio
```

```
{"level":"INFO","msg":"no admin yet: open this link to make one","link":"https://statio.example.com/password#…",…}
```

It asks for a name and a password, signs in with them as an admin, and users are invited from
there. A name that already exists is given the password, made an admin and signed out
everywhere, which is also how somebody locked out gets back in:

```sh
docker exec statio statio user reset
```

prints a new one. Every link works once, for a day, and a new one of these ends the one before.
This is the one place a link is logged: the startup line is the only way into a new instance.

## A password link's token is in the fragment

Every link opens `/password#…`, whatever it is for, so a link says nothing about which. Everything
after `#` stays in the browser and no request carries it; a proxy's access log records addresses
whole, so a `?token=` would sit in it, live, until somebody used the link. The page posts the
token in a body: first to ask what the link is for, so a dead one says so before a password is
typed into it, then with the name and password, to spend it.

## Only admins let people in

Invite…, under Users, answers with a link good for a day, shown once to whoever made it. A name
may be given; otherwise whoever opens the link chooses one nobody has. Either way they choose the
password, and are signed in. An invitation says whether they will be an admin.
`statio user invite [name] [--admin]` makes the same link from a shell.

Reset password…, on another user's row, takes their password away and ends their sessions at
once, for a password somebody else may know, and answers with a link they set a new one from; so
does `statio user reset <name>`. One's own password is changed with the current one instead:
being signed in is not knowing it, and that keeps a borrowed browser from becoming a taken
account.

A reset link that lapses unused leaves the user locked out until an admin makes a new one. Only
admins with a password count as a way in: the last of them cannot be deleted or stop being an
admin, and with none the startup line offers a link again.

## An admin manages users, not their projects

An admin sees every user, their invitations and how many projects each has, and nobody's
projects but their own. Deleting a user deletes their projects, with every event, visitor and
key, and the dialog says how many projects that is: a project is one user's, and nobody else
could see it afterwards.

## A session is a cookie looked up by its digest, and its user sees where it is

A sign-in is a random cookie, `statio_session`, which statio finds by its digest. It lasts thirty
days from the last visit, and a visit moves that on, and notes the address and the browser it
came from, an hour after the last one that did, or at once from another address. Signing in also
ends the session the browser came with.

Settings → Signing in lists the user's own sessions, the one used last first: the browser and the
platform guessed from its user agent, the agent itself, the address it was last used from, as
fail2ban would name it, and when. Each signs out on its own, this one too, and Sign out
everywhere else ends the rest. Changing one's password ends every session but the one changing
it.

## An API token is a user's, reaches their projects alone, and never makes another

A script or an agent gets a token from Settings rather than the user's password. statio shows it
once and keeps a digest of it. A token is `statio_token_`, an id that finds it, and a secret
checked against the digest.

Each token reads, or reads and writes, and ends after a lifetime and after a time unused, each a
day, a week, 30, 90 or 180 days, a year, or never. Its last use is kept to the minute and written
at most once a minute, so an agent asking every second is not a write every second. A token works
only on `/api/v1`, never on `/api/auth`, where tokens are made and ended: a leaked one cannot make
itself another. A write token can make a project's keys, since an agent wiring up a site needs
one, and a key only ever posts events.

## Letting an agent in is a link that shows a token for five minutes, and the token works for thirty

Agent access, in Settings, asks only whether the agent reads or reads and writes, and makes a
link to paste into it: `/agent-access/…`, a page of markdown saying what this statio is, the
user's projects, how to use `/api/v1`, and the token. The link shows the token for five minutes
and the token works for thirty, both from when the link was made: long enough to paste it and get
going, short enough that the link in a chat's history, a proxy's access log or a link preview is
dead by the time anybody else looks, and the token gone before it is anybody's problem. For more
time, a new link. The token is below the page's opening lines, which are what a chat's preview of
a link shows.

Extend, on an agent's token in the list, gives it thirty minutes more, from wherever somebody
watching it work is, and never more than a day from now: an agent working longer than that has a
token of its own.

The link is not the token. Its code names it in statio's memory and nowhere else: a restart drops
it, which costs a new link, and no code or token text is ever on disk. The token is kept as every
token is, a digest, marked temporary: listed while it works, to revoke, and deleted within the
minute it stops, rather than kept as expired, where there would be one for every time somebody
let an agent in.

## Every wrong password, and every refused token, key or link, is one line, for fail2ban

statio bans nobody itself. Each refused password, each refused token or key, and each password or
agent access link that works no longer, or never did, is logged as

```
{"time":"…","level":"WARN","msg":"password refused","ip":"203.0.113.7","via":"sign-in"}
{"time":"…","level":"WARN","msg":"token refused","ip":"203.0.113.7"}
{"time":"…","level":"WARN","msg":"key refused","ip":"198.51.100.4"}
{"time":"…","level":"WARN","msg":"link refused","ip":"203.0.113.7"}
```

`via` says where a password was tried: `sign-in`, or `current password` when changing one's own.

and a jail on statio's log does the rest:

```ini
# filter.d/statio.local
[Definition]
failregex = ^\{.*"msg":"(?:password|token|key|link) refused".*"ip":"<ADDR>"
ignoreregex =
```

```ini
# jail.d/statio.local
[statio]
enabled   = true
filter    = statio
logpath   = /remotelogs/docker/statio.log
banaction = iptables-allports
chain     = DOCKER-USER
protocol  = all
maxretry  = 5
bantime   = 1d
ignoreip  = 127.0.0.1/8 ::1 198.51.100.4
```

The line names the address and nothing else, not even the name tried: a password typed into the
wrong field is common enough that logging what was typed would log passwords, and a token or a
key pasted wrong is most of one. Sign-ins are also limited to five quick attempts an address,
five a name, and thirty across all of them; refused tokens, keys and links spend the same five an
address.

**A key is refused from a site's server**, which sends on every page it serves. A key deleted
while a site still sends with it is a refused line for each of its pages, and the jail bans the
site's server within five of them. Take the key out of the site first, and name the servers that
send events in `ignoreip`, as `198.51.100.4` above.

## The country file is fetched once a month

`STATIO_GEOIP` says where an address's country comes from:

| value | |
| --- | --- |
| `dbip` | the default: DB-IP's free country file, fetched into `/data/geoip/` |
| a path | an `.mmdb` country database at that path, kept up to date some other way, as MaxMind's GeoLite2 Country, mounted read-only |
| `off` | no countries |

With `dbip`, statio fetches `dbip-country-lite-YYYY-MM.mmdb.gz` from `download.db-ip.com` at
start when it has none or has last month's, and looks again each day until this month's is
there: DB-IP publishes early in the month, and a day or two of last month's file costs nothing.
A failed fetch keeps the file there was and tries again in an hour. The file is read into memory,
and replaced whole once a new one has been read without error. With a path,
statio reads the file again when it changes.

Fetched at runtime rather than built into the image, so an image a year old still knows this
month's addresses. The file is DB-IP's under CC BY 4.0, credited on the dashboard
([dashboard.md](dashboard.md#db-ip-is-credited-on-every-page-that-shows-a-country-from-its-file)).
It is not in a backup: it is fetched again.
