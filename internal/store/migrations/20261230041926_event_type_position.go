package migrations

// eventTypePosition is where each event type stands among its project's, for its owner to put
// them in an order of their own: the dashboard's tiles, its chart and its lists go by it. Null
// for one never arranged, which goes after the arranged ones in the order the types were made.
var eventTypePosition = Migration{
	Name: "20261230041926_event_type_position",
	Up:   exec(`ALTER TABLE event_types ADD COLUMN position INTEGER;`),
}
