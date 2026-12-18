package migrations

// userZone is the zone each user reads the dashboard's times in: UTC, or their browser's own.
var userZone = Migration{
	Name: "20261218032150_user_zone",
	Up:   exec(`ALTER TABLE users ADD COLUMN zone TEXT NOT NULL DEFAULT 'utc' CHECK (zone IN ('utc', 'local'))`),
}
