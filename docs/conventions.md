# Conventions

The same as f2b's and appstoreanalytics', so they read as one codebase. Settled once here so it
is not re-argued in review.

## Words

One name per thing, in identifiers, the API, the docs and the interface.

| word | means | in code |
| --- | --- | --- |
| user | somebody who signs in, with a name and a password of their own, and owns projects | `User`, `Users` |
| admin | a user who may also invite, reset and remove users | `Admin`, `IsAdmin` |
| project | a site or an app whose events are counted; one user's | `Project`, `project_id` |
| event type | a kind of event a project counts, as `pageview`, `play` or `like`: a slug, a label and a color | `EventType`, `type` |
| event | one thing a site's server says happened: a type, a name, maybe a link and a tag, a visitor, and when it arrived | `Event`, `events` |
| name | what an event is about: a page's path, a track's title. The lists count by it | `name` |
| link | where an event's name points, opened from the dashboard | `link` |
| tag | a group a site puts events in, as `post` or `category` | `tag` |
| visitor | whom an event is from: the UUID the site sends, or a bot's, made from its user agent. One project's | `Visitor`, `visitor_id` |
| bot | a visitor whose user agent looks like a crawler, a link preview or a script | `Bot` |
| key | what a site's server sends events with; one project's | `Key`, `Keys` |
| token | an API token: what a script or an agent sends to `/api/v1` instead of a password | `Token`, `Tokens` |
| agent access | a link that shows an agent a temporary token, with a brief on using it | `AgentAccess`, `accessBrief` |
| scope | what a token may do: read, or read and write | `ScopeRead`, `ScopeWrite` |
| session | a browser signed in as a user, and where it was last used from | `Session`, `Sessions` |
| password link | what lets somebody set a password, once, for a day: the server's own, an invitation or a reset | `PasswordLink`, `LinkInvitation`, `LinkReset` |
| retention | how long a project's events are kept | `Retention` |
| period | the time the dashboard shows: 24 hours, 7, 30 or 90 days, 12 months, or all | `Period` |
| filter | what narrows the dashboard: a name, a tag, a country, a visitor | `Filter` |
| referrer | the page on another site a visitor came from, kept without its query | `Referrer` |
| campaign | the `utm_*` parameters, and `ref`, of the address an event was for | `Campaign` |
| user agent | the browser's own description of itself, parsed once into browser, system and device | `UserAgent`, `user_agents` |
| country | where an address is, from the country file | `Country` |
| network | who holds an address, as its registry says over RDAP: owner, name, range, country | `Network` |
| live | the last 30 minutes, kept up to date while the page is open | `Live` |

**"User" is whoever signs in, and nobody else.** Whoever an event is from is a visitor, never a
user, even when the site calls them one.

**A key is a project's, a token a user's.** A key posts events and does nothing else; a token
reads or writes through `/api/v1` and never posts events. Never one word for the other.

**A link is where an event's name points.** The link that sets a password is a password link,
never just a link, in code too.

**No event type is special.** `pageview` is a slug a project chose, as `play` is. Nothing in
statio knows what a page, a post or a track is.

## American spelling

`color`, `favorite`, `canceled`. It is the dialect everything this is written against already
spells in, CSS and the DOM included, and one word has one spelling everywhere.

## Comments

**Why, never what.** A comment restating the line under it is noise. A comment recording the
reason a line is written the way it is stops somebody "simplifying" it back into a bug.

**No prose.** A sentence or two. If it needs more, the argument belongs in `docs/` and the
comment points at it.

**No history.** Never "this used to be X". Git holds that. A comment describes the code as it
is, to somebody who has never seen any other version of it.

**No negations.** A comment explains the code that is there, not what is absent and why. A
decision not to do something belongs in `docs/`, where somebody asking the question finds it.

**Say it once.** The same reason in a function, its test and its caller is three copies to keep
true.

**Package doc comments are expected**, and are the right place for the argument a package
exists to make.

## Docs

`docs/` holds the decisions, one file per subject. A heading states the decision and the text
under it gives the reason:

```md
## A key decides the project, and an event names none
```

Not `## Keys`. A reader scanning the headings learns what was decided without opening a
section. A decision is written down in the change that makes it.

## Commits

**One or two lines.** A declarative sentence saying what the change accomplishes. Capitalized,
no trailing period, no prefix, no conventional-commit tag, no ticket number. No trailers, no
`Co-Authored-By`, no generated-with footer.

```
An event of a type the project does not define is dropped and logged
```

## Go

- `gofmt` clean; CI fails on anything it would rewrite.
- Tests beside sources as `*_test.go`, named as sentences:
  `TestABotIsOneVisitorWhateverIdTheSiteSends`.
- Errors wrap with `%w` and name what was being done. What a person is shown is written for
  them, in `store.Invalid`/`NotFound`/`Conflict`, mapped onto a status in one place.
- `context.Context` first on anything that can block, and every wait bounded: a lookup, a
  download, a backup.
- Injectable clocks, so a test drives time rather than sleeping through it, and the demo can
  stand still.
- `internal/store` is the only package that writes SQL. `internal/geo` is the only one that
  reads the country file, and `internal/rdap` the only one that asks a registry.

## Interface

**Every add or change happens in a dialog or an editor that holds it until Save.** Save sends the
whole change at once; a refusal leaves everything as it was typed, with the server's sentence.
Leaving a dialog with changes in it asks first.

A delete asks first, in the application's own dialog, and says what goes with it: a type's
events, a project's everything. A button whose label ends in "…" asks for confirmation before it
acts: Delete…, Revoke…, Sign out…. One that opens a dialog to do something (New token, Add type,
Edit) or acts at once has no "…". "…" after a word that is not a button says something is in
progress: Searching…, Making….

A secret, a key or a token, is shown once, in the dialog that made it, with a button to copy it.

## TypeScript

- Prettier, default settings; oxlint.
- Components are `PascalCase.tsx`; everything else is `camelCase.ts`.
- Imports use the `@app/*` alias, never `../../`.
- `strict`, `noUncheckedIndexedAccess`, `noUnusedLocals`, `noUnusedParameters`,
  `verbatimModuleSyntax`.
- Server state is TanStack Query's; where the app is, the period and the filters included, is the
  address bar's. Nothing else holds state that outlives a component.
- Colors are semantic tokens in `web/src/main.css`. A component names what a color is for
  (`series-3`, `bot`), never a hex.

## Ids

An id statio makes is a prefix saying what it names and 12 random hex characters: `u_` a user,
`p_` a project, `ty_` an event type, `k_` a key, `tk_` a token, `s_` a session, `i_` an
invitation. An event's id is a UUIDv7, so ids sort as events arrived. A visitor's id is the UUID
the site sent, or a bot's, made from its user agent. An id is checked for its shape before it
reaches a query, so a typo is a `400` rather than an empty answer.

## Time

- `main.go` pins `time.Local = time.UTC`. Every moment stored and logged is UTC.
- **A moment is Unix seconds in an `INTEGER` column**: when an event arrived, when a session
  lapses. The API speaks Unix seconds.
- **The dashboard's days and months are UTC's.** Every other time it shows, the log's, the 24
  hours' chart's and Live's minutes too, is in the zone the user chose, UTC by default or their
  browser's own: only the page converts them, and the API answers the same either way.
- Dates are shown as ISO 8601 writes them, `2026-11-14`, whatever the locale.

## Migrations

Named `<timestamp>_<snake_case_name>.go`, the timestamp being the UTC moment the file was
written, `date -u +%Y%m%d%H%M%S`, which is their order. **Never edit a released migration**:
every database past it has recorded it as applied.

## Logging

`log/slog`, JSON, one line a record, on stderr. Log what an operator needs: a sign-in, a key, a
token or a password link refused and from where, events dropped and why, the country file
fetched or not, a backup sent or not, how many events retention deleted.

**Never** a password, a cookie, a token, a key, or a request's query. **Never an event's
contents**: a visitor's id, address or headers, or an event's name, link or tag are the project's
business. A project is named by its id, a dropped event by its project, the reason and the type
it named.
