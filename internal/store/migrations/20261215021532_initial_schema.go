package migrations

// initialSchema is every table statio starts with. See docs/storage.md.
//
// Users, sessions, tokens and password links are few, and keyed by the ids the API shows.
// Projects, event types, visitors and the strings events repeat are named by an INTEGER seq,
// which is what an event row holds, so a row is a handful of numbers.
var initialSchema = Migration{
	Name: "20261215021532_initial_schema",
	Up: exec(`
CREATE TABLE users (
	id            TEXT PRIMARY KEY,
	name          TEXT NOT NULL UNIQUE COLLATE NOCASE,
	-- '' while a reset link is out, or for nobody yet: such a user cannot sign in.
	password_hash TEXT NOT NULL DEFAULT '',
	admin         INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
	created_at    INTEGER NOT NULL,
	last_seen_at  INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;

CREATE TABLE password_links (
	id         TEXT PRIMARY KEY,
	digest     TEXT NOT NULL UNIQUE,
	kind       TEXT NOT NULL CHECK (kind IN ('admin', 'invitation', 'reset')),
	-- A reset's user; NULL for the others.
	user_id    TEXT REFERENCES users (id) ON DELETE CASCADE,
	-- An invitation's name, '' when the invitee chooses.
	name       TEXT NOT NULL DEFAULT '',
	admin      INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
	-- Who made it; NULL from the command line or the startup line.
	by_id      TEXT REFERENCES users (id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
) WITHOUT ROWID;

CREATE TABLE sessions (
	id           TEXT PRIMARY KEY,
	digest       TEXT NOT NULL UNIQUE,
	user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	created_at   INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL,
	ip           TEXT NOT NULL DEFAULT '',
	user_agent   TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE tokens (
	id           TEXT PRIMARY KEY,
	user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	scope        TEXT NOT NULL CHECK (scope IN ('read', 'write')),
	digest       TEXT NOT NULL,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL DEFAULT 0,
	-- 0 for never; idle_for is seconds unused, 0 for no limit.
	expires_at   INTEGER NOT NULL DEFAULT 0,
	idle_for     INTEGER NOT NULL DEFAULT 0,
	temporary    INTEGER NOT NULL DEFAULT 0 CHECK (temporary IN (0, 1))
) WITHOUT ROWID;
CREATE UNIQUE INDEX tokens_name ON tokens (user_id, name COLLATE NOCASE);

CREATE TABLE projects (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	-- NULL once its user is deleted, as deleted_at says: its rows go in batches after.
	user_id    TEXT REFERENCES users (id) ON DELETE SET NULL,
	name       TEXT NOT NULL,
	retention  TEXT NOT NULL CHECK (retention IN ('3mo', '1y', 'forever')),
	created_at INTEGER NOT NULL,
	deleted_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX projects_user ON projects (user_id);

CREATE TABLE event_types (
	seq         INTEGER PRIMARY KEY,
	id          TEXT NOT NULL UNIQUE,
	project_seq INTEGER NOT NULL REFERENCES projects (seq) ON DELETE CASCADE,
	slug        TEXT NOT NULL,
	label       TEXT NOT NULL,
	color       INTEGER NOT NULL CHECK (color >= 1),
	created_at  INTEGER NOT NULL,
	deleted_at  INTEGER NOT NULL DEFAULT 0
);
-- A deleted type keeps its row until its events are gone, and frees its slug at once.
CREATE UNIQUE INDEX event_types_slug ON event_types (project_seq, slug) WHERE deleted_at = 0;

CREATE TABLE keys (
	id           TEXT PRIMARY KEY,
	project_seq  INTEGER NOT NULL REFERENCES projects (seq) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	digest       TEXT NOT NULL,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
CREATE UNIQUE INDEX keys_name ON keys (project_seq, name COLLATE NOCASE);

-- What events repeat, kept once. names, tags and links are a project's, and go with it.
CREATE TABLE names (
	seq         INTEGER PRIMARY KEY,
	project_seq INTEGER NOT NULL,
	value       TEXT NOT NULL,
	UNIQUE (project_seq, value)
);
CREATE TABLE tags (
	seq         INTEGER PRIMARY KEY,
	project_seq INTEGER NOT NULL,
	value       TEXT NOT NULL,
	UNIQUE (project_seq, value)
);
CREATE TABLE links (
	seq         INTEGER PRIMARY KEY,
	project_seq INTEGER NOT NULL,
	value       TEXT NOT NULL,
	UNIQUE (project_seq, value)
);
CREATE TABLE referrers (
	seq   INTEGER PRIMARY KEY,
	url   TEXT NOT NULL UNIQUE,
	host  TEXT NOT NULL
);
CREATE INDEX referrers_host ON referrers (host);
CREATE TABLE campaigns (
	seq     INTEGER PRIMARY KEY,
	source  TEXT NOT NULL,
	medium  TEXT NOT NULL,
	name    TEXT NOT NULL,
	term    TEXT NOT NULL,
	content TEXT NOT NULL,
	UNIQUE (source, medium, name, term, content)
);
CREATE TABLE user_agents (
	seq     INTEGER PRIMARY KEY,
	value   TEXT NOT NULL UNIQUE,
	browser TEXT NOT NULL,
	os      TEXT NOT NULL,
	device  TEXT NOT NULL,
	bot     INTEGER NOT NULL CHECK (bot IN (0, 1))
);

CREATE TABLE visitors (
	seq          INTEGER PRIMARY KEY,
	project_seq  INTEGER NOT NULL,
	uuid         TEXT NOT NULL,
	bot          INTEGER NOT NULL CHECK (bot IN (0, 1)),
	first_at     INTEGER NOT NULL,
	last_at      INTEGER NOT NULL,
	-- Where they first came from: set with the first event that had one, and kept.
	referrer_seq INTEGER,
	campaign_seq INTEGER,
	language     TEXT NOT NULL DEFAULT '',
	country      TEXT NOT NULL DEFAULT '',
	UNIQUE (project_seq, uuid)
);
CREATE INDEX visitors_last ON visitors (project_seq, last_at);

CREATE TABLE visitor_addresses (
	visitor_seq INTEGER NOT NULL REFERENCES visitors (seq) ON DELETE CASCADE,
	ip          TEXT NOT NULL,
	country     TEXT NOT NULL,
	last_at     INTEGER NOT NULL,
	PRIMARY KEY (visitor_seq, ip)
) WITHOUT ROWID;

CREATE TABLE visitor_agents (
	visitor_seq INTEGER NOT NULL REFERENCES visitors (seq) ON DELETE CASCADE,
	agent_seq   INTEGER NOT NULL,
	last_at     INTEGER NOT NULL,
	PRIMARY KEY (visitor_seq, agent_seq)
) WITHOUT ROWID;

-- An event is a row of numbers; see docs/storage.md. Keyed by its project and its id, a UUIDv7
-- of when it arrived, so a project's events over a period are one run of rows in the file, read
-- in order with no lookups elsewhere. No foreign keys: a project's events go in batches, by the
-- sweep, rather than in one cascade that would hold the writer for as long as it takes.
CREATE TABLE events (
	project_seq  INTEGER NOT NULL,
	id           BLOB NOT NULL,
	at           INTEGER NOT NULL,
	type_seq     INTEGER NOT NULL,
	visitor_seq  INTEGER NOT NULL,
	-- The visitor's, kept here too so a count leaves bots out without reading visitors.
	bot          INTEGER NOT NULL,
	name_seq     INTEGER NOT NULL,
	tag_seq      INTEGER,
	link_seq     INTEGER,
	referrer_seq INTEGER,
	campaign_seq INTEGER,
	agent_seq    INTEGER,
	ip           TEXT NOT NULL DEFAULT '',
	country      TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (project_seq, id)
) WITHOUT ROWID;
CREATE INDEX events_visitor ON events (visitor_seq, at);

-- Who holds an address, as its registry said over RDAP.
CREATE TABLE networks (
	ip         TEXT PRIMARY KEY,
	owner      TEXT NOT NULL DEFAULT '',
	name       TEXT NOT NULL DEFAULT '',
	ip_range   TEXT NOT NULL DEFAULT '',
	country    TEXT NOT NULL DEFAULT '',
	failed     INTEGER NOT NULL DEFAULT 0 CHECK (failed IN (0, 1)),
	fetched_at INTEGER NOT NULL
) WITHOUT ROWID;

-- What the process keeps of itself between runs: when the last backup was accepted.
CREATE TABLE state (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
) WITHOUT ROWID;
`),
}
