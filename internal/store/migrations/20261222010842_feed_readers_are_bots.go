package migrations

import (
	"context"
	"database/sql"

	"statio/internal/useragent"
)

// feedReadersAreBots parses the user agents again now that feed readers, and whatever leaves a
// contact link, (+https://…), are bots: what the lists say of each, and whether it is a bot. The
// events stay as they were, so a reader's earlier visits are still counted as people's.
var feedReadersAreBots = Migration{
	Name: "20261222010842_feed_readers_are_bots",
	Up:   agentsParsedAgain,
}

// agentsParsedAgain parses every user agent kept again, for a parser that has learned more.
// Read whole first: the transaction is one connection, which a statement cannot use while rows
// are still being read from it.
func agentsParsedAgain(ctx context.Context, tx *sql.Tx) error {
	type agent struct {
		seq   int64
		value string
	}
	rows, err := tx.QueryContext(ctx, `SELECT seq, value FROM user_agents`)
	if err != nil {
		return err
	}
	var all []agent
	for rows.Next() {
		var a agent
		if err := rows.Scan(&a.seq, &a.value); err != nil {
			rows.Close()
			return err
		}
		all = append(all, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	update, err := tx.PrepareContext(ctx, `UPDATE user_agents SET browser = ?, os = ?, device = ?, bot = ? WHERE seq = ?`)
	if err != nil {
		return err
	}
	defer update.Close()
	for _, a := range all {
		p := useragent.Parse(a.value)
		if _, err := update.ExecContext(ctx, p.Browser, p.OS, p.Device, p.Bot, a.seq); err != nil {
			return err
		}
	}
	return nil
}
