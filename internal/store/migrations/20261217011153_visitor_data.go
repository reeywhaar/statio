package migrations

// visitorData is what a site says of a visitor, as keys and values: {"type": "admin"}. The
// newest event's value of a key is kept; at is that event's moment, so a history sent later
// does not put back a value since changed. Gone with its visitor. A project's visitor_badge is
// the keys whose values its pages show for a visitor, separated by commas; renamed since.
var visitorData = Migration{
	Name: "20261217011153_visitor_data",
	Up: exec(`
CREATE TABLE visitor_data (
	visitor_seq INTEGER NOT NULL REFERENCES visitors (seq) ON DELETE CASCADE,
	key         TEXT NOT NULL,
	value       TEXT NOT NULL,
	at          INTEGER NOT NULL,
	PRIMARY KEY (visitor_seq, key)
) WITHOUT ROWID;
CREATE INDEX visitor_data_value ON visitor_data (key, value);
ALTER TABLE projects ADD COLUMN visitor_badge TEXT NOT NULL DEFAULT '';
`),
}
