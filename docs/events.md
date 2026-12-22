# Events

How a site tells statio what happened, and what statio makes of it.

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
      "headers": {
        "User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) …",
        "Accept-Language": "en-US,en;q=0.9",
        "Referer": "https://mastodon.social/"
      }
    }
  }'
```

```json
{ "accepted": true }
```

## A site's server sends events, never a browser

The key is a secret, and a browser keeps none. The site's server already has the visitor's
request in hand, with the address and headers an event needs, so it sends the event as it
serves the request. What a visitor does in the page, a like or a play, reaches the site's
server as a request first, a `fetch` with `keepalive`, and the server sends the event from
there, after checking it as it checks any request: the track is on that page, the post exists.

So there is no script for a page to load, no cross-origin request, and nothing statio has to
take a browser's word for.

## A key decides the project, and an event names none

A key is one project's, made under the project's Keys, and every event sent with it is that
project's. A project has as many keys as it has places sending, one a server or one an
environment, and deleting one stops only what sends with it.

A key is `statio_key_`, an id that finds it, and a secret checked against a digest, which is all
the database keeps. It is shown once, when it is made. Its last use is kept to the minute.

## An event is a type, a name and a visitor, and the request is under request

| field | | |
| --- | --- | --- |
| `type` | *required* | the slug of an event type the project defines |
| `name` | *required* | what it is about, 1 to 512 characters: a page's path, a track's title |
| `link` | — | where the name points, up to 2048 characters: absolute, or relative to `request.url` |
| `tag` | — | a group the site puts it in, up to 128 characters |
| `visitor` | *required* | the site's id for whoever it is from, a UUID, or `{"id": …, "data": {…}}` with what the site says of them; for a bot, unread |
| `at` | — | when it happened, in Unix seconds, for a history sent later; left out, when it arrives |
| `request` | — | what the site knows of the visitor's request, below |

| `request.` | | |
| --- | --- | --- |
| `ip` | — | the visitor's address, as the site worked it out |
| `url` | — | the address the visitor's request was for, absolute |
| `headers` | — | the visitor's request headers, as the site got them |

The request is apart from the event's own fields, so a field an event gains later never meets one
of the request's, and a site builds `request` from its request object in one place. A field statio
does not know is let go, rather than the event with it: a site written for a later statio still
counts here. The visitor
is the event's: it is the site's word for whom the event is from, not something the request
carried.

An event is when it arrives, unless it says otherwise with `at`: a site importing its history
sends each old event with the moment it happened. An `at` more than a minute ahead of statio's
clock, or older than the project keeps events, is dropped as `invalid`. A site sending events as
they happen leaves it out, so a clock that is wrong on the site changes nothing here.

## A body is one event

`Content-Type: application/json`, at most 64 KiB. The answer is `202`, saying whether the event
was counted:

```json
{ "accepted": false, "code": "unknown_type", "message": "This project has no event type \"lik\"." }
```

The request is refused only when it cannot be read at all: no key or a key that works no longer
(`401`), a body that is not a JSON object (`400`), a body over 64 KiB (`413`), or one that is not
`application/json` (`415`). Refusals are the API's, [`api.md`](api.md#refusals).

## A history goes in bulk

`POST /api/v1/events/bulk`, with a key as for one event, takes a JSON array of up to 1000 events,
each as above, `at` and all, in a body of at most 16 MiB. The events that can be counted are
written in one transaction, which is what makes an import of a few hundred thousand a matter of
minutes, and the answer says which could not:

```json
{ "accepted": 998, "dropped": [{ "index": 3, "code": "unknown_type", "message": "This project has no event type \"lik\"." }] }
```

`index` is the event's place in the array. A body that is not an array, or an array of more than
1000, is refused whole, `400`. A site sending events as they happen sends them one at a time.

## An event that cannot be counted is dropped, not refused

A site sends events beside serving pages, where an error helps nobody at that moment, and an
event the project cannot count is the site's mistake, to find in a log, rather than a request
that failed. The answer says why it was dropped, for a site's own tests and logs:

| code | |
| --- | --- |
| `unknown_type` | the project defines no type with that slug |
| `invalid` | a field missing, too long or of the wrong kind; the message names it |

and statio's log says so too, at most once a minute for a project and a reason, with how many
since the last line:

```json
{"time":"…","level":"WARN","msg":"events dropped","project":"p_3f9a1c0d2b7e","reason":"unknown_type","type":"lik","count":34}
```

Nothing in the interface: a type a site sends and the project lacks is the site's mistake, and
the log is where an operator looks for a site's mistakes.

## The visitor is the site's

The site chooses the id and keeps it: a cookie, an account, a device. It is a UUID, any version,
written as `8-4-4-4-12` hex digits; anything else is dropped as `invalid`. statio stores it as it
came, lowercased, counts it and shows it, and makes no guess of its own: with no cookie, the same
person is a new visitor on every request, as the site said. The same id in two projects is two
visitors.

A UUID is a shape statio can check, put in an address and show the end of, whatever the site
keeps it in. A cookie is enough: a UUIDv7, `HttpOnly`, `SameSite=Lax`, for 400 days, set again
with each page, as [the sample site](../demo/site) does.

## A site can say who a visitor is

`visitor` may be an object of the id and data, strings by key, which the site knows and statio
cannot: that this visitor is an admin, or their name.

```json
"visitor": { "id": "0193b6e2-…", "data": { "type": "admin", "name": "Ines" } }
```

- Up to 20 keys an event, each 1 to 64 letters, digits, underscores and dashes; values up to 256
  characters. A value that is `null` or empty takes the key away. Anything else is `invalid`.
- The data is the visitor's, not the event's: each key keeps its newest value, by the events'
  moments, so a history sent later does not put back a value since changed. Keys an event leaves
  out are kept.
- It holds for all of the visitor's events, those from before it was said too: once the site
  says someone is an admin, `!visitor.data.type:admin` leaves out their visits from before they
  signed in on that browser.
- A bot's is let go: every bot of a user agent is one visitor.
- A visitor merged into another, the same person on another browser, is the other from then on:
  what the site sends with their id is the other's ([api.md](api.md)).
- It goes when the visitor does, with their last event.

A site sends it when it knows, usually once someone signs in, or with every event, whichever is
simpler. A project's visitor badges name the keys whose values its pages show under a visitor's
id: `name`, or `name` and `type`.

## The address is the site's to work out

Only the site knows which proxies stand in front of it, so it sends the address it believes, and
statio reads no `X-Forwarded-For` or `X-Real-IP` from the headers. Without `request.ip`, an event has no
country and its visitor no address.

## From the headers three are read, and the rest let go

| header | for |
| --- | --- |
| `User-Agent` | whether the visitor is a bot; their browser, system and device |
| `Accept-Language` | the visitor's language, its first tag |
| `Referer` | where the visitor came from |

Header names are read in any case, and a value is a string or an array of strings, so Go's
`r.Header` and Node's `req.headers` go as they are. Each value read is cut to 1024 characters.
Every other header is read by nothing, stored nowhere and logged never.

`Cookie` carries the site's own sign-in. statio lets it go unread, but it still travels; a site
that would rather it did not, or `Authorization`, takes them out first, as the examples below do.

## A bot is told by its user agent, and is one visitor a user agent

A user agent that names a crawler, a link preview, a monitor, a feed reader or a script is a
bot, and so is one with a contact link, `(+https://…)`, which is how an automated client says
whose it is:

```
bot|crawl|spider|slurp|archiver|scrape|facebookexternalhit|embedly|preview|headless|lighthouse|
pingdom|uptime|monitor|feed|rss|+http://|+https://|curl/|wget/|python-|go-http-client|okhttp|
axios|node-fetch|libwww|httpclient|java/
```

matched without regard to case, with `cubot`, a phone, taken out first. So is a request whose
headers were sent and hold no `User-Agent`, since every browser sends one. With no headers sent,
nothing is known, and the visitor is whoever the site said.

A bot is named by the word the match is in, `Googlebot`; one matched by its link alone, or by a
bare `RSS`, by the first word of its user agent, `bystander` in `bystander/dev (+https://…)`, and
failing that by the link's host.

A bot's visitor is its user agent, whatever id the site sent: bots keep no cookies, and would be
a new visitor on every request. Its id is a UUID made from the SHA-256 of the user agent, version
8, the version for ids made some way of one's own. Bots are counted and marked, and the dashboard leaves them out
until asked for them.

## A referrer is a page on another site, kept without its query

`Referer` is kept when its host is not `request.url`'s, and always when there is none. It is kept as
its scheme, host and path: a query or a fragment is where a page puts what is nobody else's
business. The dashboard lists referrers by host, and a host's pages under it.

A visitor came from where their first visit came from: a later visit from somewhere changes
nothing, so one who came directly first is direct for good. An event of the site's history from
before their first visit, sent since, is their first visit.

## A campaign is read from the request's url

`utm_source`, `utm_medium`, `utm_campaign`, `utm_term` and `utm_content` of `request.url`, each cut to
128 characters; `ref` counts as the source when there is no `utm_source`. The event keeps them,
and its visitor keeps their first visit's, none if it had none, as a referrer is kept.

## A country is the address's when the event arrives

Looked up in the country file as the event arrives, and kept with it. A newer file does not move
an older event, and an address that moves countries is in each where it was. Before the first
file is fetched, and with `STATIO_GEOIP=off`, events have no country. See
[deploy.md](deploy.md#the-country-file-is-fetched-once-a-month).

## A relative link is made absolute against the request's url

As the event arrives. Without `request.url` a relative link is kept as sent, and shown as text rather
than a link.

## Do Not Track is the site's to honor

statio counts what it is sent. A site that honors `DNT` or `Sec-GPC` does not send the event.

## An event sent twice is counted twice

There is no id to tell a second send from a second event. A site sends each event once, in the
background, with a short limit, and lets one that fails go: a pageview is not worth holding a
page for, and a retry after a timeout is the likeliest way to count one twice. An import run
twice is counted twice too.

## In code

Go, sending a pageview once a page has been served:

```go
func sendEvent(r *http.Request, visitor, typ, name string) {
	headers := r.Header.Clone()
	headers.Del("Cookie")
	headers.Del("Authorization")
	body, _ := json.Marshal(map[string]any{
		"type": typ, "name": name, "link": r.URL.Path,
		"visitor": visitor,
		"request": map[string]any{
			"ip": clientIP(r), "url": siteURL + r.URL.RequestURI(), "headers": headers,
		},
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, statioURL+"/api/v1/events", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+statioKey)
		req.Header.Set("Content-Type", "application/json")
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()
}
```

TypeScript, on Node:

```ts
export function sendEvent(req: IncomingMessage, visitor: string, ip: string, event: { type: string; name: string; link?: string; tag?: string }) {
  const { cookie: _cookie, authorization: _authorization, ...headers } = req.headers
  void fetch(`${STATIO_URL}/api/v1/events`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${STATIO_KEY}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ ...event, visitor, request: { ip, url: new URL(req.url ?? '/', SITE_URL).href, headers } }),
    signal: AbortSignal.timeout(2000),
  }).catch(() => {})
}
```

A visitor who has signed in goes as `{"id": visitor, "data": {"name": …, "type": "member"}}`
instead of the id alone.

[`demo/site`](../demo/site) is a whole site doing it: the visitor's cookie, the address behind a
proxy, a pageview after each page served, likes and plays the page posts to its server, and a
sign-in whose name goes with every event as the visitor's data.
