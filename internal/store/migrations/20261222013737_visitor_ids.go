package migrations

// visitorIDs is a visitor's other ids, those of visitors merged into them: the same person on
// another browser or device. An event sent with one is theirs. Gone with the visitor.
var visitorIDs = Migration{
	Name: "20261222013737_visitor_ids",
	Up: exec(`
CREATE TABLE visitor_ids (
	project_seq INTEGER NOT NULL,
	uuid        TEXT NOT NULL,
	visitor_seq INTEGER NOT NULL REFERENCES visitors (seq) ON DELETE CASCADE,
	PRIMARY KEY (project_seq, uuid)
) WITHOUT ROWID;
CREATE INDEX visitor_ids_visitor ON visitor_ids (visitor_seq);
`),
}
