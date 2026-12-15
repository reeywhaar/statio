package demo

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"statio/internal/ingest"
	"statio/internal/store"
	"statio/internal/useragent"
)

var quiet = slog.New(slog.DiscardHandler)

var stilled = time.Date(2026, 3, 14, 15, 0, 0, 0, time.UTC)

func newRand() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

var ids atomic.Int64

func newRandID() string { return fmt.Sprintf("visitor-%d", ids.Add(1)) }

func TestThePastIsTheSameForTheSameMoment(t *testing.T) {
	a := past(uint64(stilled.Unix()), &harborTapes, "http://site.localhost:8081", stilled, 3)
	b := past(uint64(stilled.Unix()), &harborTapes, "http://site.localhost:8081", stilled, 3)
	if len(a) == 0 || !reflect.DeepEqual(a, b) {
		t.Fatalf("one moment made %d events and then %d, not the same", len(a), len(b))
	}
	later := stilled.Add(24 * time.Hour)
	if c := past(uint64(later.Unix()), &harborTapes, "http://site.localhost:8081", later, 3); reflect.DeepEqual(a, c) {
		t.Error("another moment made the same past")
	}
	// New stills the clock at the moment and seeds from it.
	d := New(Config{At: stilled}, quiet)
	if got := d.Clock()(); !got.Equal(stilled) || d.seed != uint64(stilled.Unix()) {
		t.Errorf("stilled at %v with seed %d", got, d.seed)
	}
}

func TestThePastHasTheShapeTheDemoPromises(t *testing.T) {
	const days = 14
	events := past(1, &harborTapes, "http://site.localhost:8081", stilled, days)
	start := stilled.Add(-days * 24 * time.Hour)

	var (
		bots, letters, aggregated, plays, likes int
		devices                                 = map[string]map[string]bool{}
		countries                               = map[string]bool{}
		daysSeen                                = map[string]map[string]bool{}
	)
	for i, e := range events {
		if i > 0 && e.At.Before(events[i-1].At) {
			t.Fatalf("event %d is out of order", i)
		}
		if e.At.Before(start) || !e.At.Before(stilled) {
			t.Fatalf("an event at %v is outside the past", e.At)
		}
		if !strings.HasPrefix(e.Link, "http://site.localhost:8081/") {
			t.Fatalf("an event links to %q", e.Link)
		}
		if addr := netip.MustParseAddr(e.IP); func() bool { b, ok := blockOf(addr); return !ok || b.country != e.Country }() {
			t.Fatalf("%s is given %q", e.IP, e.Country)
		}
		if e.Bot {
			bots++
			if e.Visitor != ingest.BotVisitor(e.UserAgent.Value) || !e.UserAgent.Bot {
				t.Fatalf("a bot is visitor %s", e.Visitor)
			}
			continue
		}
		if useragent.Parse(e.UserAgent.Value).Bot {
			t.Fatalf("a person came as a bot: %s", e.UserAgent.Value)
		}
		if devices[e.UserAgent.Device] == nil {
			devices[e.UserAgent.Device] = map[string]bool{}
		}
		devices[e.UserAgent.Device][e.Visitor] = true
		countries[e.Country] = true
		if daysSeen[e.Visitor] == nil {
			daysSeen[e.Visitor] = map[string]bool{}
		}
		daysSeen[e.Visitor][e.At.Format(time.DateOnly)] = true
		switch {
		case e.Campaign.Source == "newsletter":
			letters++
		case e.ReferrerHost == "news.ycombinator.com":
			aggregated++
		}
		switch e.Type.Slug {
		case "play":
			plays++
		case "like":
			likes++
		}
	}

	returning := 0
	for _, seen := range daysSeen {
		if len(seen) > 1 {
			returning++
		}
	}
	t.Logf("%d events, %d visitors, %d returning on another day, %d bots, %d from the newsletter, %d from the aggregator, %d plays, %d likes",
		len(events), len(daysSeen), returning, bots, letters, aggregated, plays, likes)
	switch {
	case bots < days*24:
		t.Errorf("%d bot events in %d days: crawlers come every hour", bots, days)
	case len(devices[useragent.Phone]) <= len(devices[useragent.Desktop]):
		t.Errorf("%d phones and %d desktops", len(devices[useragent.Phone]), len(devices[useragent.Desktop]))
	case letters == 0:
		t.Error("the newsletter brought nobody")
	case aggregated == 0:
		t.Error("nothing went round on the aggregator")
	case plays == 0 || likes == 0:
		t.Errorf("%d plays and %d likes", plays, likes)
	case len(countries) < 10:
		t.Errorf("visitors from %d countries", len(countries))
	case returning < len(daysSeen)/20:
		t.Errorf("%d of %d visitors came back on another day", returning, len(daysSeen))
	}

	// The rhythm of ordinary hours, which a spike or a newsletter lands on top of.
	g := &pastOf{start: start, end: stilled}
	tuesday := time.Date(2026, 3, 10, 19, 0, 0, 0, time.UTC)
	sunday := time.Date(2026, 3, 8, 19, 0, 0, 0, time.UTC)
	night := time.Date(2026, 3, 10, 6, 0, 0, 0, time.UTC)
	if !(g.rhythm(tuesday) > g.rhythm(sunday) && g.rhythm(sunday) > g.rhythm(night)) {
		t.Errorf("a Tuesday evening is %.2f, a Sunday evening %.2f, a Tuesday night %.2f", g.rhythm(tuesday), g.rhythm(sunday), g.rhythm(night))
	}
}

func TestEveryInventedAddressHasACountryAndANetwork(t *testing.T) {
	d := New(Config{At: stilled}, quiet)
	countries, err := d.Countries()
	if err != nil {
		t.Fatal(err)
	}
	r := newRand()
	for _, b := range blocks {
		addr := b.host(r)
		if !b.prefix.Contains(addr) || addr == b.prefix.Addr() {
			t.Errorf("%s is no host of %s", addr, b.prefix)
		}
		if got := countries.Country(addr); got != b.country {
			t.Errorf("%s is in %q, and its block in %s", addr, got, b.country)
		}
		n, err := d.Network(context.Background(), addr)
		if err != nil || n.Owner != b.owner || n.Name != b.name || n.Country != b.country {
			t.Errorf("%s is held by %+v, %v", addr, n, err)
		}
	}
	if n, err := d.Network(context.Background(), netip.MustParseAddr("192.0.2.40")); n.Range != "192.0.2.32 - 192.0.2.63" || err != nil {
		t.Errorf("192.0.2.40's range is %q, %v", n.Range, err)
	}
	if n, err := d.Network(context.Background(), netip.MustParseAddr("2001:db8:4000::1")); n.Range != "2001:db8:4000:: - 2001:db8:5fff:ffff:ffff:ffff:ffff:ffff" || err != nil {
		t.Errorf("2001:db8:4000::1's range is %q, %v", n.Range, err)
	}
	if _, err := d.Network(context.Background(), netip.MustParseAddr("8.8.8.8")); err == nil {
		t.Error("an address outside the invented networks has a holder")
	}
}

func TestSeedingFillsAnEmptyStoreOnce(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const key = "statio_key_0123456789ab_the-sample-sites-secret"
	d := New(Config{At: stilled, Key: key, SiteURL: "http://site.localhost:8081", Days: 2}, quiet)
	st.SetClock(d.Clock())

	if err := d.Seed(ctx, st); err != nil {
		t.Fatal(err)
	}
	demo, err := st.Authenticate(ctx, User, Password)
	if err != nil || !demo.Admin {
		t.Fatalf("demo signs in as %+v: %v", demo, err)
	}
	users, _, err := st.Users(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, u := range users {
		names = append(names, fmt.Sprintf("%s admin=%v projects=%d", u.Name, u.Admin, u.Projects))
	}
	if want := []string{"demo admin=true projects=2", "ines admin=false projects=1", "tomas admin=false projects=0"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the users are %v", names)
	}
	projects, err := st.Projects(ctx, demo.ID)
	if err != nil || len(projects) != 2 || projects[0].Name != "Harbor Tapes" || projects[1].Name != "Slow Kitchen" {
		t.Fatalf("demo has %+v, %v", projects, err)
	}
	for _, p := range projects {
		if p.Events == 0 || p.Visitors == 0 {
			t.Errorf("%s has %d events from %d visitors", p.Name, p.Events, p.Visitors)
		}
	}
	if p, ok, err := st.VerifyKey(ctx, key); !ok || err != nil || p.Name != "Harbor Tapes" {
		t.Errorf("the sample site's key sends to %+v, %v, %v", p, ok, err)
	}
	if !st.Now().Equal(stilled) {
		t.Errorf("the clock is left at %v", st.Now())
	}

	// A restart finds the past there and leaves it.
	if err := New(Config{At: stilled.Add(time.Hour), Key: key, Days: 2}, quiet).Seed(ctx, st); err != nil {
		t.Fatal(err)
	}
	again, err := st.Projects(ctx, demo.ID)
	if err != nil || !reflect.DeepEqual(again, projects) {
		t.Errorf("seeding again made %+v", again)
	}
}

func TestTheStandInBrowsesTheSiteAsVisitorsBehindAProxy(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []*http.Request
		cookies  = map[string]string{} // a visitor's address, by the cookie the site gave them
	)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r)
		if c, err := r.Cookie("site_visitor"); err == nil {
			if ip, ok := cookies[c.Value]; ok && ip != r.Header.Get("X-Forwarded-For") {
				t.Errorf("one cookie came from %s and %s", ip, r.Header.Get("X-Forwarded-For"))
			}
			cookies[c.Value] = r.Header.Get("X-Forwarded-For")
		} else {
			http.SetCookie(w, &http.Cookie{Name: "site_visitor", Value: newRandID(), Path: "/"})
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/sign-in":
			// As the sample site answers: back to a page, which the stand-in follows.
			r.ParseForm()
			http.Redirect(w, r, "/", http.StatusSeeOther)
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer site.Close()

	d := New(Config{Site: site.URL, SiteURL: "http://site.localhost:8081"}, quiet)
	d.step = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		d.Visit(ctx)
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(requests)
		mu.Unlock()
		if n >= 60 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stand-in kept browsing after its context ended")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) < 60 {
		t.Fatalf("the site was asked %d times", len(requests))
	}
	paths := map[string]bool{}
	for _, r := range harborTapes.pages {
		paths[r.path] = true
	}
	for _, r := range requests {
		addr, err := netip.ParseAddr(r.Header.Get("X-Forwarded-For"))
		if _, ok := blockOf(addr); err != nil || !ok {
			t.Errorf("a visitor came from %q", r.Header.Get("X-Forwarded-For"))
		}
		if r.UserAgent() == "" {
			t.Error("a visitor came with no user agent")
		}
		switch {
		case r.Method == http.MethodGet && paths[r.URL.Path]:
		case r.Method == http.MethodPost && (strings.HasPrefix(r.URL.Path, "/like/") || strings.HasPrefix(r.URL.Path, "/play/")):
		case r.Method == http.MethodPost && r.URL.Path == "/sign-in" && slices.Contains(members, r.PostForm.Get("name")):
		default:
			t.Errorf("the site was asked for %s %s", r.Method, r.URL)
		}
	}
	if len(cookies) == 0 {
		t.Error("nobody came back with the site's cookie")
	}
}

func TestTheWholePastIsWrittenInAFewSeconds(t *testing.T) {
	if testing.Short() || os.Getenv("STATIO_DEMO_TIMING") == "" {
		t.Skip("set STATIO_DEMO_TIMING to time seeding 90 days")
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d := New(Config{At: stilled, SiteURL: "http://site.localhost:8081"}, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	began := time.Now()
	if err := d.Seed(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	t.Logf("90 days written in %v", time.Since(began))
}
