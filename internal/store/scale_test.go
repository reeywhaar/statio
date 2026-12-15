package store

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"testing"
	"time"
)

// TestTheDashboardOverAYearOfABusySite times the dashboard's queries over half a million events,
// the year a busy site makes: a check run by hand, `STATIO_SCALE=1 go test -run Year -v`, when a
// query or the table's layout changes.
func TestTheDashboardOverAYearOfABusySite(t *testing.T) {
	if os.Getenv("STATIO_SCALE") == "" {
		t.Skip("set STATIO_SCALE to run")
	}
	ctx := context.Background()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	st.SetClock(func() time.Time { return now })
	u, _ := st.EnsureUser(ctx, "misha", "secretsecret", true)
	p, _ := st.CreateProject(ctx, u.ID, "Blog", "forever")
	view, _ := st.CreateType(ctx, p, "pageview", "Views", 0)
	play, _ := st.CreateType(ctx, p, "play", "Plays", 0)
	r := rand.New(rand.NewPCG(1, 2))
	start := time.Now()
	const n = 500000
	batch := make([]NewEvent, 0, 5000)
	agents := []UserAgent{{Value: "a", Browser: "Safari", OS: "iOS", Device: "phone"}, {Value: "b", Browser: "Chrome", OS: "macOS", Device: "desktop"}, {Value: "c", Browser: "Googlebot", Device: "unknown", Bot: true}}
	for i := range n {
		a := agents[r.IntN(3)]
		typ := view
		if r.IntN(20) == 0 {
			typ = play
		}
		e := NewEvent{Type: typ, Name: fmt.Sprintf("/posts/%d", r.IntN(800)), Tag: "post",
			Visitor: fmt.Sprintf("0193b6e2-7c1a-7d3e-9f00-%012d", r.IntN(60000)), Bot: a.Bot,
			IP: fmt.Sprintf("203.0.113.%d", r.IntN(250)), Country: []string{"DE", "US", "RU", "FR"}[r.IntN(4)],
			UserAgent: a, At: now.Add(-time.Duration(n-i) * time.Minute)}
		if r.IntN(10) == 0 {
			e.Referrer, e.ReferrerHost = fmt.Sprintf("https://ref%d.example/", r.IntN(50)), fmt.Sprintf("ref%d.example", r.IntN(50))
		}
		batch = append(batch, e)
		if len(batch) == cap(batch) {
			if err := st.RecordMany(ctx, p, batch); err != nil {
				t.Fatal(err)
			}
			batch = batch[:0]
		}
	}
	t.Logf("seeded %d events in %s", n, time.Since(start))
	types, _ := st.Types(ctx, p, false)
	for _, period := range []string{"30d", "12mo", "all"} {
		rng, _ := st.Period(ctx, p, period)
		at := time.Now()
		if _, err := st.Stats(ctx, p, types, rng, Filter{}); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s stats: %s", period, time.Since(at))
		for _, l := range []string{"names", "referrers", "countries", "browsers", "visitors"} {
			at = time.Now()
			if _, _, err := st.List(ctx, p, rng, Filter{Values: Values{Type: []string{"pageview"}}}, l, 10); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s list %s: %s", period, l, time.Since(at))
		}
		at = time.Now()
		if _, err := st.Log(ctx, p, rng, Filter{Values: Values{Country: []string{"DE"}}}, nil, nil); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s log: %s", period, time.Since(at))
	}
	at := time.Now()
	st.Projects(ctx, u.ID)
	t.Logf("projects: %s", time.Since(at))
	at = time.Now()
	st.Types(ctx, p, true)
	t.Logf("types with counts: %s", time.Since(at))
	at = time.Now()
	st.Live(ctx, p, Filter{}, nil)
	t.Logf("live: %s", time.Since(at))
}
