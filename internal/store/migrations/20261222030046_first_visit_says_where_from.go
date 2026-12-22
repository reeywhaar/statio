package migrations

// firstVisitSaysWhereFrom makes where each visitor came from, and with which campaign, their
// first visit's, nowhere for a direct one: a later visit from somewhere filled it before, and no
// longer does. Only where that first visit is still kept; where retention took it, what was kept
// from it stays.
var firstVisitSaysWhereFrom = Migration{
	Name: "20261222030046_first_visit_says_where_from",
	Up: exec(`
UPDATE visitors SET
	referrer_seq = (SELECT referrer_seq FROM events WHERE visitor_seq = visitors.seq ORDER BY at, id LIMIT 1),
	campaign_seq = (SELECT campaign_seq FROM events WHERE visitor_seq = visitors.seq ORDER BY at, id LIMIT 1)
WHERE first_at = (SELECT min(at) FROM events WHERE visitor_seq = visitors.seq);
`),
}
