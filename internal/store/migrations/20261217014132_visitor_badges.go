package migrations

import (
	"context"
	"database/sql"
)

// visitorBadges names the column for what it holds now: the keys of visitor data shown as badges
// under a visitor's id, any number of them, rather than one badge in place of the id. A database
// made in the minutes when visitorData named it so already has it, and is left as it is.
var visitorBadges = Migration{
	Name: "20261217014132_visitor_badges",
	Up: func(ctx context.Context, tx *sql.Tx) error {
		var old int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('projects') WHERE name = 'visitor_badge'`).Scan(&old); err != nil {
			return err
		}
		if old == 0 {
			return nil
		}
		_, err := tx.ExecContext(ctx, `ALTER TABLE projects RENAME COLUMN visitor_badge TO visitor_badges`)
		return err
	},
}
