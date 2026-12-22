package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	_ "modernc.org/sqlite"
)

// A feed reader's user agent, kept from before it was a bot, is one after; a browser's stays
// as it was.
func TestFeedReadersAreBotsOnceTheUserAgentsAreParsedAgain(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, m := range []Migration{initialSchema, visitorData, visitorBadges, userZone} {
		up(t, db, m)
	}
	reader := "bystander/dev (+https://github.com/reeywhaar/bystander; +https://bystander.vyrtsev.com)"
	firefox := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:146.0) Gecko/20100101 Firefox/146.0"
	if _, err := db.ExecContext(ctx, `INSERT INTO user_agents (value, browser, os, device, bot) VALUES (?, '', '', 'unknown', 0), (?, 'Firefox', 'macOS', 'desktop', 0)`, reader, firefox); err != nil {
		t.Fatal(err)
	}
	up(t, db, feedReadersAreBots)
	for value, want := range map[string]string{reader: "bystander unknown 1", firefox: "Firefox desktop 0"} {
		var browser, device string
		var bot int
		if err := db.QueryRowContext(ctx, `SELECT browser, device, bot FROM user_agents WHERE value = ?`, value).Scan(&browser, &device, &bot); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%s %s %d", browser, device, bot); got != want {
			t.Errorf("%q is %q, want %q", value, got, want)
		}
	}
}

func up(t *testing.T, db *sql.DB, m Migration) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(context.Background(), tx); err != nil {
		tx.Rollback()
		t.Fatalf("%s: %v", m.Name, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
