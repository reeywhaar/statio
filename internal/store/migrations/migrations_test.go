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

// A visitor who came directly first is direct, whatever came after; one whose first visit has
// lapsed keeps where it came from.
func TestWhereAVisitorCameFromIsTheirFirstVisits(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, m := range []Migration{initialSchema, visitorData, visitorBadges, userZone, feedReadersAreBots, visitorIDs} {
		up(t, db, m)
	}
	for _, q := range []string{
		// Visitor 1 came directly at 100, and from referrer 7 at 200, which filled it.
		`INSERT INTO visitors (seq, project_seq, uuid, bot, first_at, last_at, referrer_seq) VALUES (1, 1, 'a', 0, 100, 200, 7)`,
		`INSERT INTO events (project_seq, id, at, type_seq, visitor_seq, bot, name_seq) VALUES (1, x'01', 100, 1, 1, 0, 1)`,
		`INSERT INTO events (project_seq, id, at, type_seq, visitor_seq, bot, name_seq, referrer_seq) VALUES (1, x'02', 200, 1, 1, 0, 1, 7)`,
		// Visitor 2 came from referrer 8 at 50, an event since gone, and directly at 300.
		`INSERT INTO visitors (seq, project_seq, uuid, bot, first_at, last_at, referrer_seq) VALUES (2, 1, 'b', 0, 50, 300, 8)`,
		`INSERT INTO events (project_seq, id, at, type_seq, visitor_seq, bot, name_seq) VALUES (1, x'03', 300, 1, 2, 0, 1)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	up(t, db, firstVisitSaysWhereFrom)
	for seq, want := range map[int]string{1: "direct", 2: "8"} {
		var ref sql.NullInt64
		if err := db.QueryRowContext(ctx, `SELECT referrer_seq FROM visitors WHERE seq = ?`, seq).Scan(&ref); err != nil {
			t.Fatal(err)
		}
		got := "direct"
		if ref.Valid {
			got = fmt.Sprint(ref.Int64)
		}
		if got != want {
			t.Errorf("visitor %d came from %s, want %s", seq, got, want)
		}
	}
}
