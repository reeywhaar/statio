package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"statio/internal/config"
	"statio/internal/ingest"
	"statio/internal/store"
)

func TestMain(m *testing.M) {
	store.BcryptCost = bcrypt.MinCost
	os.Exit(m.Run())
}

// syncBuffer is the log, written by handlers and read by a test.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type countries map[string]string

func (c countries) Country(ip netip.Addr) string { return c[ip.String()] }

type harness struct {
	t     *testing.T
	srv   *httptest.Server
	store *store.Store
	log   *syncBuffer
	now   time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	// Now rather than a fixed day: a cookie's Expires is read by the client's jar against the
	// real clock.
	h := &harness{t: t, store: st, log: &syncBuffer{}, now: time.Now().UTC().Truncate(time.Second)}
	st.SetClock(func() time.Time { return h.now })
	public, _ := url.Parse("http://statio.test")
	proxies, _ := config.ParseProxies("private")
	cfg := &config.Config{PublicURL: public, GeoIP: config.GeoIPOff, TrustedProxies: proxies}
	log := slog.New(slog.NewJSONHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	spa, _ := NewSPA(nil)
	in := ingest.New(st, countries{"203.0.113.9": "DE"}, log)
	h.srv = httptest.NewServer(New(cfg, log, st, spa, in, nil))
	t.Cleanup(h.srv.Close)
	return h
}

// client is a browser, with its own cookies, or a script with a bearer.
type client struct {
	h      *harness
	http   *http.Client
	bearer string
	ip     string
}

func (h *harness) browser() *client {
	jar, _ := cookiejar.New(nil)
	return &client{h: h, http: &http.Client{Jar: jar}}
}

func (h *harness) with(bearer string) *client {
	return &client{h: h, http: &http.Client{}, bearer: bearer}
}

type answer struct {
	status int
	body   map[string]any
	raw    string
}

func (c *client) do(method, path string, body any) answer {
	c.h.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.h.srv.URL+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	if c.ip != "" {
		req.Header.Set("X-Forwarded-For", c.ip)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	a := answer{status: res.StatusCode, raw: string(raw)}
	json.Unmarshal(raw, &a.body)
	return a
}

func (a answer) want(t *testing.T, status int) answer {
	t.Helper()
	if a.status != status {
		t.Fatalf("answered %d, want %d: %s", a.status, status, a.raw)
	}
	return a
}

// get walks a path of keys and indexes into a decoded body.
func (a answer) get(path ...any) any {
	var v any = a.body
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func (a answer) str(path ...any) string { s, _ := a.get(path...).(string); return s }
func (a answer) num(path ...any) int    { f, _ := a.get(path...).(float64); return int(f) }

// admin is a browser signed in as the first admin, through the startup link.
func (h *harness) admin() *client {
	h.t.Helper()
	token, _, err := h.store.AdminLink(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	b := h.browser()
	b.do("POST", "/api/auth/link", map[string]any{"token": token, "name": "misha", "password": "secretsecret"}).want(h.t, 204)
	return b
}

// site is a project with pageview and like types, and a key.
type site struct {
	id, key string
}

func (c *client) site(name string) site {
	c.h.t.Helper()
	id := c.do("POST", "/api/v1/projects", map[string]any{"name": name}).want(c.h.t, 201).str("project", "id")
	c.do("POST", "/api/v1/projects/"+id+"/types", map[string]any{"slug": "pageview", "label": "Views"}).want(c.h.t, 201)
	c.do("POST", "/api/v1/projects/"+id+"/types", map[string]any{"slug": "like", "label": "Likes"}).want(c.h.t, 201)
	key := c.do("POST", "/api/v1/projects/"+id+"/keys", map[string]any{"name": "server"}).want(c.h.t, 201).str("secret")
	return site{id: id, key: key}
}

const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1"
const googlebot = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"

func (h *harness) send(s site, e map[string]any) answer {
	h.t.Helper()
	return h.with(s.key).do("POST", "/api/v1/events", e)
}

func TestTheStartupLinkMakesTheFirstAdmin(t *testing.T) {
	h := newHarness(t)
	token, _, _ := h.store.AdminLink(context.Background())
	b := h.browser()
	if got := b.do("POST", "/api/auth/link/check", map[string]any{"token": token}).want(t, 200).str("kind"); got != "admin" {
		t.Fatalf("kind %q", got)
	}
	b.do("POST", "/api/auth/link", map[string]any{"token": token, "name": "Misha", "password": "secretsecret"}).want(t, 204)
	me := b.do("GET", "/api/auth/me", nil).want(t, 200)
	if me.str("user", "name") != "misha" || me.get("user", "admin") != true {
		t.Fatalf("me %s", me.raw)
	}
	h.browser().do("POST", "/api/auth/link/check", map[string]any{"token": token}).want(t, 404)
	if !strings.Contains(h.log.String(), `"msg":"link refused"`) {
		t.Fatal("a spent link was not a line for fail2ban")
	}
}

func TestAnEventIsCountedWithWhatItsRequestSays(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193B6E2-7C1A-7D3E-9F00-2B1C4D5E6F70"
	got := h.send(s, map[string]any{
		"type": "pageview", "name": "/posts/hello", "link": "/posts/hello", "tag": "post", "visitor": visitor,
		"request": map[string]any{
			"ip":  "203.0.113.9",
			"url": "https://example.com/posts/hello?utm_source=mastodon&utm_campaign=launch",
			"headers": map[string]any{
				"User-Agent": iphone, "Accept-Language": "de-DE,de;q=0.9", "Referer": "https://mastodon.social/@someone?secret=1",
				"Cookie": "session=abc",
			},
		},
	}).want(t, 202)
	if got.get("accepted") != true {
		t.Fatalf("not accepted: %s", got.raw)
	}

	stats := a.do("GET", "/api/v1/projects/"+s.id+"/stats?period=24h", nil).want(t, 200)
	if stats.num("totals", "visitors") != 1 || stats.num("totals", "types", "pageview", "events") != 1 {
		t.Fatalf("stats %s", stats.raw)
	}
	names := a.do("GET", "/api/v1/projects/"+s.id+"/lists/names?type=pageview", nil).want(t, 200)
	if names.str("rows", 0, "link") != "https://example.com/posts/hello" {
		t.Fatalf("a relative link was not made absolute: %s", names.raw)
	}
	refs := a.do("GET", "/api/v1/projects/"+s.id+"/lists/referrers?referrer=mastodon.social", nil).want(t, 200)
	if refs.str("rows", 0, "key") != "https://mastodon.social/@someone" {
		t.Fatalf("the referrer kept its query: %s", refs.raw)
	}
	for list, want := range map[string]string{"countries": "DE", "browsers": "Safari", "os": "iOS", "devices": "phone", "campaigns": "mastodon", "tags": "post"} {
		if got := a.do("GET", "/api/v1/projects/"+s.id+"/lists/"+list, nil).want(t, 200).str("rows", 0, "key"); got != want {
			t.Errorf("%s: %q, want %q", list, got, want)
		}
	}
	card := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+strings.ToLower(visitor), nil).want(t, 200)
	if card.str("language") != "de-DE" || card.str("campaign", "campaign") != "launch" || card.str("addresses", 0, "ip") != "203.0.113.9" {
		t.Fatalf("card %s", card.raw)
	}
	if strings.Contains(h.log.String(), "session=abc") || strings.Contains(h.log.String(), visitor) {
		t.Fatal("an event's contents reached the log")
	}
}

func TestANameIsListedWithItsTags(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"
	for _, e := range []map[string]any{
		{"name": "Adam Higgins", "tag": "author"},
		{"name": "Adam Higgins", "tag": "artist"},
		{"name": "Adam Higgins", "tag": "author"},
		{"name": "Home"},
	} {
		e["type"], e["visitor"] = "pageview", visitor
		h.send(s, e).want(t, 202)
	}
	names := a.do("GET", "/api/v1/projects/"+s.id+"/lists/names?type=pageview", nil).want(t, 200)
	if names.str("rows", 0, "key") != "Adam Higgins" || fmt.Sprint(names.get("rows", 0, "tags")) != "[artist author]" {
		t.Fatalf("a name's tags: %s", names.raw)
	}
	if names.str("rows", 1, "key") != "Home" || names.get("rows", 1, "tags") != nil {
		t.Fatalf("a name without a tag: %s", names.raw)
	}
	one := a.do("GET", "/api/v1/projects/"+s.id+"/lists/names?type=pageview&tag=author", nil).want(t, 200)
	if fmt.Sprint(one.get("rows", 0, "tags")) != "[author]" || one.num("total") != 1 {
		t.Fatalf("a tag filter leaves its own: %s", one.raw)
	}
}

func TestABotIsOneVisitorWhateverIdTheSiteSends(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	for _, v := range []string{"0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71", "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72"} {
		h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": v,
			"request": map[string]any{"headers": map[string]any{"User-Agent": googlebot}}}).want(t, 202)
	}
	people := a.do("GET", "/api/v1/projects/"+s.id+"/stats", nil).want(t, 200)
	if people.num("totals", "visitors") != 0 || people.num("totals", "bots") != 1 || people.num("totals", "types", "pageview", "bots") != 2 {
		t.Fatalf("people %s", people.raw)
	}
	bots := a.do("GET", "/api/v1/projects/"+s.id+"/lists/visitors?who=bots", nil).want(t, 200)
	if bots.num("total") != 1 || bots.get("rows", 0, "bot") != true || bots.str("rows", 0, "key")[14] != '8' {
		t.Fatalf("bots %s", bots.raw)
	}
}

func TestHeadersWithoutAUserAgentAreABotAndNoHeadersArePeople(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71",
		"request": map[string]any{"headers": map[string]any{"Accept": "*/*"}}}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72"}).want(t, 202)
	stats := a.do("GET", "/api/v1/projects/"+s.id+"/stats?who=all", nil).want(t, 200)
	if stats.num("totals", "visitors") != 2 || stats.num("totals", "bots") != 1 {
		t.Fatalf("stats %s", stats.raw)
	}
}

func TestAnEventThatCannotBeCountedIsDroppedAndAnsweredWhy(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	for _, c := range []struct {
		event map[string]any
		code  string
	}{
		{map[string]any{"type": "lik", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}, "unknown_type"},
		{map[string]any{"type": "pageview", "name": "/", "visitor": "nobody"}, "invalid"},
		{map[string]any{"type": "pageview", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}, "invalid"},
		{map[string]any{"type": "pageview", "name": 5, "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}, "invalid"},
		{map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71", "request": map[string]any{"ip": "nowhere"}}, "invalid"},
	} {
		got := h.send(s, c.event).want(t, 202)
		if got.get("accepted") != false || got.str("code") != c.code {
			t.Errorf("%v: %s", c.event, got.raw)
		}
	}
	if !strings.Contains(h.log.String(), `"msg":"events dropped","project":"`+s.id+`","reason":"unknown_type","count":1,"type":"lik"`) {
		t.Fatalf("no line for the dropped event: %s", h.log.String())
	}
	h.with(s.key).do("POST", "/api/v1/events", []int{1}).want(t, 400)
}

func TestARefusedKeyIsALineForFail2banAndRunsOutOfTries(t *testing.T) {
	h := newHarness(t)
	c := h.with("statio_key_000000000000_nope")
	c.ip = "198.51.100.4"
	for range 5 {
		c.do("POST", "/api/v1/events", map[string]any{}).want(t, 401)
	}
	c.do("POST", "/api/v1/events", map[string]any{}).want(t, 429)
	if n := strings.Count(h.log.String(), `"msg":"key refused","ip":"198.51.100.4"`); n != 6 {
		t.Fatalf("%d lines for refused keys", n)
	}
}

func TestAWrongPasswordIsALineForFail2ban(t *testing.T) {
	h := newHarness(t)
	h.admin()
	b := h.browser()
	b.ip = "203.0.113.7"
	b.do("POST", "/api/auth/login", map[string]any{"name": "misha", "password": "wrongwrong"}).want(t, 401)
	if !strings.Contains(h.log.String(), `"msg":"password refused","ip":"203.0.113.7","via":"sign-in"`) {
		t.Fatalf("no line: %s", h.log.String())
	}
	if strings.Contains(h.log.String(), "wrongwrong") {
		t.Fatal("the password reached the log")
	}
}

func TestTokensAndKeysEachDoTheirOwnThing(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	read := a.do("POST", "/api/auth/tokens", map[string]any{"name": "script", "scope": "read", "expiresIn": "30d", "idleFor": "never"}).want(t, 201).str("secret")
	write := a.do("POST", "/api/auth/tokens", map[string]any{"name": "agent", "scope": "write", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")

	h.with(read).do("GET", "/api/v1/projects/"+s.id+"/stats", nil).want(t, 200)
	h.with(read).do("POST", "/api/v1/projects", map[string]any{"name": "x"}).want(t, 403)
	h.with(write).do("POST", "/api/v1/projects", map[string]any{"name": "x"}).want(t, 201)
	h.with(write).do("GET", "/api/auth/tokens", nil).want(t, 401)
	h.with(write).do("POST", "/api/v1/events", map[string]any{}).want(t, 403)
	h.with(s.key).do("GET", "/api/v1/projects", nil).want(t, 403)
}

func TestAnEventSentByMistakeIsDeleted(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	kept, mistaken := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70", "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	earlier := h.now.Add(-2 * time.Hour).Unix()
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": kept, "at": float64(earlier)}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/test", "visitor": kept, "at": float64(h.now.Add(-time.Hour).Unix())}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/test", "visitor": mistaken}).want(t, 202)
	var tests []string
	for _, e := range a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200).get("events").([]any) {
		if e := e.(map[string]any); e["name"] == "/test" {
			tests = append(tests, e["id"].(string))
		}
	}
	if len(tests) != 2 {
		t.Fatalf("%d test events logged", len(tests))
	}
	read := a.do("POST", "/api/auth/tokens", map[string]any{"name": "script", "scope": "read", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	h.with(read).do("DELETE", "/api/v1/projects/"+s.id+"/events/"+tests[0], nil).want(t, 403)
	write := a.do("POST", "/api/auth/tokens", map[string]any{"name": "agent", "scope": "write", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	for _, id := range tests {
		h.with(write).do("DELETE", "/api/v1/projects/"+s.id+"/events/"+id, nil).want(t, 204)
	}
	h.with(write).do("DELETE", "/api/v1/projects/"+s.id+"/events/"+tests[0], nil).want(t, 404)
	h.with(write).do("DELETE", "/api/v1/projects/"+s.id+"/events/nonsense", nil).want(t, 400)

	logged := a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200).get("events").([]any)
	if len(logged) != 1 || logged[0].(map[string]any)["name"] != "/" {
		t.Fatalf("logged after: %v", logged)
	}
	if got := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+kept, nil).want(t, 200).num("lastSeen"); int64(got) != earlier {
		t.Fatalf("last seen %d, want %d, the event left", got, earlier)
	}
	// The visitor whose only event it was goes with it.
	a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+mistaken, nil).want(t, 404)
}

func TestVisitorsMergedAreOneWithEveryIdTheyHad(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	laptop, phone := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70", "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	firefox := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:146.0) Gecko/20100101 Firefox/146.0"
	first, then := h.now.Add(-3*time.Hour).Unix(), h.now.Add(-time.Hour).Unix()
	// The phone came first, from a link; the laptop since, and says who it is.
	h.send(s, map[string]any{"type": "pageview", "name": "/", "at": float64(first),
		"visitor": map[string]any{"id": phone, "data": map[string]any{"device": "phone"}},
		"request": map[string]any{"ip": "203.0.113.9", "headers": map[string]any{"User-Agent": iphone, "Referer": "https://mastodon.social/@someone"}}}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/posts", "at": float64(then),
		"visitor": map[string]any{"id": laptop, "data": map[string]any{"name": "Ines"}},
		"request": map[string]any{"ip": "198.51.100.7", "headers": map[string]any{"User-Agent": firefox}}}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72",
		"request": map[string]any{"headers": map[string]any{"User-Agent": googlebot}}}).want(t, 202)
	bot := "/api/v1/projects/" + s.id + "/lists/visitors?who=bots"
	botID := a.do("GET", bot, nil).want(t, 200).str("rows", 0, "key")

	merge := "/api/v1/projects/" + s.id + "/visitors/" + laptop + "/merge"
	read := a.do("POST", "/api/auth/tokens", map[string]any{"name": "script", "scope": "read", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	h.with(read).do("POST", merge, map[string]any{"visitors": []string{phone}}).want(t, 403)
	a.do("POST", merge, map[string]any{"visitors": []string{botID}}).want(t, 400)
	a.do("POST", merge, map[string]any{"visitors": []string{"0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6fff"}}).want(t, 404)
	a.do("POST", merge, map[string]any{"visitors": []string{}}).want(t, 400)

	card := a.do("POST", merge, map[string]any{"visitors": []string{strings.ToUpper(phone)}}).want(t, 200)
	if card.str("id") != laptop || fmt.Sprint(card.get("ids")) != "["+phone+"]" {
		t.Fatalf("merged: %s", card.raw)
	}
	if int64(card.num("firstSeen")) != first || int64(card.num("lastSeen")) != then || card.str("referrer") != "https://mastodon.social/@someone" {
		t.Fatalf("seen and came from: %s", card.raw)
	}
	if card.str("data", "name") != "Ines" || card.str("data", "device") != "phone" || len(card.get("userAgents").([]any)) != 2 || len(card.get("addresses").([]any)) != 2 {
		t.Fatalf("what each said and was seen with: %s", card.raw)
	}
	// Either id names them, and the filter by either holds all their events.
	if got := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+phone, nil).want(t, 200).str("id"); got != laptop {
		t.Fatalf("the phone's id is %s's card", got)
	}
	for _, id := range []string{laptop, phone} {
		if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events?visitor="+id, nil).want(t, 200).get("events").([]any)); n != 2 {
			t.Fatalf("visitor=%s: %d events", id, n)
		}
	}
	// What the phone sends from now on is theirs too, and merging again changes nothing.
	h.send(s, map[string]any{"type": "pageview", "name": "/later", "visitor": phone}).want(t, 202)
	a.do("POST", merge, map[string]any{"visitors": []string{phone}}).want(t, 200)
	if n := a.do("GET", "/api/v1/projects/"+s.id+"/lists/visitors", nil).want(t, 200).num("total"); n != 1 {
		t.Fatalf("%d visitors after the merge", n)
	}
	if got := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+laptop, nil).want(t, 200).num("lastSeen"); int64(got) != h.now.Unix() {
		t.Fatalf("last seen %d, not with the phone's event since", got)
	}
}

func TestAVisitorCameFromWhereTheirFirstVisitDid(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"
	card := "/api/v1/projects/" + s.id + "/visitors/" + visitor
	from := func(referrer string, at time.Time) map[string]any {
		headers := map[string]any{"User-Agent": iphone}
		if referrer != "" {
			headers["Referer"] = referrer
		}
		return map[string]any{"type": "pageview", "name": "/", "visitor": visitor, "at": float64(at.Unix()),
			"request": map[string]any{"url": "https://blog.example.com/", "headers": headers}}
	}
	// Directly first, from Mastodon after: direct.
	h.send(s, from("", h.now.Add(-2*time.Hour))).want(t, 202)
	h.send(s, from("https://mastodon.social/@someone", h.now.Add(-time.Hour))).want(t, 202)
	if got := a.do("GET", card, nil).want(t, 200).str("referrer"); got != "" {
		t.Fatalf("came from %q after coming directly first", got)
	}
	// A visit from before, sent since, is the first.
	h.send(s, from("https://web.telegram.org/", h.now.Add(-3*time.Hour))).want(t, 202)
	if got := a.do("GET", card, nil).want(t, 200).str("referrer"); got != "https://web.telegram.org/" {
		t.Fatalf("came from %q, not where the visit from before did", got)
	}
	// And with it deleted, the direct one is first again.
	var telegram string
	for _, e := range a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200).get("events").([]any) {
		if e := e.(map[string]any); int64(e["at"].(float64)) == h.now.Add(-3*time.Hour).Unix() {
			telegram = e["id"].(string)
		}
	}
	a.do("DELETE", "/api/v1/projects/"+s.id+"/events/"+telegram, nil).want(t, 204)
	if got := a.do("GET", card, nil).want(t, 200).str("referrer"); got != "" {
		t.Fatalf("came from %q once the first visit was deleted", got)
	}
}

func TestEventsAlreadyCountedArePutRight(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Vyrtsev")
	a.do("POST", "/api/v1/projects/"+s.id+"/types", map[string]any{"slug": "play", "label": "Plays"}).want(t, 201)
	play := func(name string, at time.Time, ua string) {
		h.send(s, map[string]any{"type": "play", "name": name, "link": "https://vyrtsev.com/albums/one", "tag": "album",
			"visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70", "at": float64(at.Unix()),
			"request": map[string]any{"headers": map[string]any{"User-Agent": ua}}}).want(t, 202)
	}
	// Three of the old name, one long ago and one a bot's; two of the right one; and a view.
	play("My Song 212", h.now.Add(-time.Hour), iphone)
	play("My Song 212", h.now.AddDate(0, -2, 0), iphone)
	play("My Song 212", h.now.Add(-time.Hour), googlebot)
	play("Oliko", h.now.Add(-time.Hour), iphone)
	play("Oliko", h.now.Add(-2*time.Hour), iphone)
	h.send(s, map[string]any{"type": "pageview", "name": "My Song 212", "link": "https://vyrtsev.com/albums/one",
		"visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"}).want(t, 202)
	events := "/api/v1/projects/" + s.id + "/events"
	names := func(typ string) map[string]string {
		out := map[string]string{}
		list := a.do("GET", "/api/v1/projects/"+s.id+"/lists/names?type="+typ+"&period=all&who=all", nil).want(t, 200)
		for _, r := range list.get("rows").([]any) {
			r := r.(map[string]any)
			out[r["key"].(string)] = fmt.Sprintf("%v %v", r["events"], r["link"])
		}
		return out
	}

	read := a.do("POST", "/api/auth/tokens", map[string]any{"name": "script", "scope": "read", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	h.with(read).do("PATCH", events+"?type=play", map[string]any{"link": "https://vyrtsev.com/music"}).want(t, 403)
	a.do("PATCH", events, map[string]any{"link": "https://vyrtsev.com/music"}).want(t, 400)
	a.do("PATCH", events+"?type=play", map[string]any{}).want(t, 400)
	a.do("PATCH", events+"?type=play", map[string]any{"link": "/music"}).want(t, 400)
	a.do("PATCH", events+"?type=play", map[string]any{"name": " "}).want(t, 400)

	// Counted first, and nothing changed by it; then every play, of all time and bots' too.
	dry := a.do("PATCH", events+"?type=play&dry=true", map[string]any{"link": "https://vyrtsev.com/music"}).want(t, 200)
	if dry.num("events") != 5 || dry.get("dry") != true || names("play")["Oliko"] != "2 https://vyrtsev.com/albums/one" {
		t.Fatalf("dry: %s, names %v", dry.raw, names("play"))
	}
	if n := a.do("PATCH", events+"?type=play", map[string]any{"link": "https://vyrtsev.com/music"}).want(t, 200).num("events"); n != 5 {
		t.Fatalf("%d plays relinked", n)
	}
	if n := a.do("PATCH", events+"?type=play&name="+url.QueryEscape("My Song 212"), map[string]any{"name": "Oliko", "tag": ""}).want(t, 200).num("events"); n != 3 {
		t.Fatalf("%d plays renamed", n)
	}
	if got := names("play"); len(got) != 1 || got["Oliko"] != "5 https://vyrtsev.com/music" {
		t.Fatalf("plays after: %v", got)
	}
	if got := names("pageview"); got["My Song 212"] != "1 https://vyrtsev.com/albums/one" {
		t.Fatalf("a view was changed: %v", got)
	}
	// The rest of each event as it was: the renamed ones lost their tag, the others kept it.
	tags := a.do("GET", "/api/v1/projects/"+s.id+"/lists/tags?type=play&period=all&who=all", nil).want(t, 200)
	if tags.str("rows", 0, "key") != "album" || tags.num("rows", 0, "events") != 2 {
		t.Fatalf("tags after: %s", tags.raw)
	}
}

func TestEventTypesArePutInTheOrderGiven(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	a.do("POST", "/api/v1/projects/"+s.id+"/types", map[string]any{"slug": "play", "label": "Plays"}).want(t, 201)
	types := "/api/v1/projects/" + s.id + "/types"
	slugs := func(got answer) string {
		var out []string
		for _, ty := range got.get("types").([]any) {
			out = append(out, ty.(map[string]any)["slug"].(string))
		}
		return strings.Join(out, " ")
	}
	ids := map[string]string{}
	for _, ty := range a.do("GET", types, nil).want(t, 200).get("types").([]any) {
		ty := ty.(map[string]any)
		ids[ty["slug"].(string)] = ty["id"].(string)
	}
	if got := slugs(a.do("GET", types, nil).want(t, 200)); got != "pageview like play" {
		t.Fatalf("made in the order %s", got)
	}
	order := types + "/order"
	read := a.do("POST", "/api/auth/tokens", map[string]any{"name": "script", "scope": "read", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	h.with(read).do("PUT", order, map[string]any{"types": []string{ids["play"]}}).want(t, 403)
	a.do("PUT", order, map[string]any{"types": []string{}}).want(t, 400)
	a.do("PUT", order, map[string]any{"types": []string{ids["play"], ids["play"]}}).want(t, 400)
	a.do("PUT", order, map[string]any{"types": []string{"ty_000000000000"}}).want(t, 404)

	// Those listed first, the rest after as they were; the answer and every read are in it.
	if got := slugs(a.do("PUT", order, map[string]any{"types": []string{ids["play"], ids["pageview"]}}).want(t, 200)); got != "play pageview like" {
		t.Fatalf("answered in the order %s", got)
	}
	if got := slugs(a.do("GET", types, nil).want(t, 200)); got != "play pageview like" {
		t.Fatalf("listed in the order %s", got)
	}
	// One made since goes last.
	a.do("POST", types, map[string]any{"slug": "share", "label": "Shares"}).want(t, 201)
	if got := slugs(a.do("GET", types, nil).want(t, 200)); got != "play pageview like share" {
		t.Fatalf("a new type in the order %s", got)
	}
}

func TestSomebodyElsesProjectIsNotFound(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	link := a.do("POST", "/api/auth/invitations", map[string]any{"name": "sam"}).want(t, 201).str("link")
	sam := h.browser()
	_, token, _ := strings.Cut(link, "#")
	sam.do("POST", "/api/auth/link", map[string]any{"token": token, "password": "secretsecret"}).want(t, 204)
	sam.do("GET", "/api/v1/projects/"+s.id, nil).want(t, 404)
	sam.do("GET", "/api/v1/projects/"+s.id+"/stats", nil).want(t, 404)
	if n := len(sam.do("GET", "/api/v1/projects", nil).want(t, 200).get("projects").([]any)); n != 0 {
		t.Fatalf("sam sees %d projects", n)
	}
	sam.do("GET", "/api/auth/users", nil).want(t, 403)
}

func TestTheLastAdminWhoCanSignInStays(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	id := a.do("GET", "/api/auth/me", nil).want(t, 200).str("user", "id")
	a.do("PATCH", "/api/auth/users/"+id, map[string]any{"admin": false}).want(t, 409)
	a.do("DELETE", "/api/auth/users/"+id, nil).want(t, 409)
}

func TestRetentionDeletesOldEventsAndVisitorsLeftWithNone(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	a.do("PATCH", "/api/v1/projects/"+s.id, map[string]any{"retention": "3mo"}).want(t, 200)
	h.send(s, map[string]any{"type": "pageview", "name": "/old", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71",
		"request": map[string]any{"ip": "203.0.113.9"}}).want(t, 202)
	h.now = h.now.AddDate(0, 4, 0)
	a = h.browser()
	a.do("POST", "/api/auth/login", map[string]any{"name": "misha", "password": "secretsecret"}).want(t, 204)
	h.send(s, map[string]any{"type": "pageview", "name": "/new", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72"}).want(t, 202)
	if n := a.do("GET", "/api/v1/projects/"+s.id+"/older?retention=3mo", nil).want(t, 200).num("events"); n != 1 {
		t.Fatalf("older says %d", n)
	}
	out, err := h.store.Sweep(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.Events != 1 || out.Visitors != 1 {
		t.Fatalf("swept %+v", out)
	}
	a.do("GET", "/api/v1/projects/"+s.id+"/visitors/0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71", nil).want(t, 404)
	if got := a.do("GET", "/api/v1/projects/"+s.id+"/stats?period=all", nil).want(t, 200).num("totals", "types", "pageview", "events"); got != 1 {
		t.Fatalf("%d events left", got)
	}
}

func TestADeletedProjectStopsAtOnceAndGoesInTheSweep(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}).want(t, 202)
	a.do("DELETE", "/api/v1/projects/"+s.id, nil).want(t, 204)
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}).want(t, 401)
	a.do("GET", "/api/v1/projects/"+s.id, nil).want(t, 404)
	out, err := h.store.Sweep(context.Background())
	if err != nil || out.Events != 1 || out.Projects != 1 {
		t.Fatalf("swept %+v, %v", out, err)
	}
}

func TestTheLogPagesByEventID(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	for i := range 105 {
		h.send(s, map[string]any{"type": "pageview", "name": fmt.Sprintf("/%d", i), "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}).want(t, 202)
	}
	first := a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200)
	if n := len(first.get("events").([]any)); n != 100 || first.str("events", 0, "name") != "/104" || first.get("newer") != nil {
		t.Fatalf("first page: %d events, newest %s, newer %v", n, first.str("events", 0, "name"), first.get("newer"))
	}
	older := a.do("GET", "/api/v1/projects/"+s.id+"/events?before="+first.str("older"), nil).want(t, 200)
	if n := len(older.get("events").([]any)); n != 5 || older.get("older") != nil || older.str("newer") == "" {
		t.Fatalf("older page: %s", older.raw)
	}
	back := a.do("GET", "/api/v1/projects/"+s.id+"/events?after="+older.str("newer"), nil).want(t, 200)
	if n := len(back.get("events").([]any)); n != 100 || back.str("events", 0, "name") != "/104" {
		t.Fatalf("newer page: %d, newest %s", n, back.str("events", 0, "name"))
	}
}

func TestAgentAccessShowsItsTokenForFiveMinutes(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	a.site("Blog")
	got := a.do("POST", "/api/auth/agent-access", map[string]any{"scope": "read"}).want(t, 201)
	path := strings.TrimPrefix(got.str("url"), "http://statio.test")
	page := h.browser().do("GET", path, nil).want(t, 200)
	if !strings.Contains(page.raw, "statio_token_") || !strings.Contains(page.raw, "Blog") {
		t.Fatalf("brief: %s", page.raw)
	}
	h.now = h.now.Add(6 * time.Minute)
	h.browser().do("GET", path, nil).want(t, 404)
}

func TestASignInOutlivesAStilledClock(t *testing.T) {
	h := newHarness(t)
	h.now = time.Date(2026, 3, 14, 15, 0, 0, 0, time.UTC)
	a := h.admin()
	a.do("GET", "/api/auth/me", nil).want(t, 200)
}

func TestAnEventCanSayWhenItHappenedForAHistorySentLater(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	then := h.now.AddDate(0, 0, -10)
	h.send(s, map[string]any{"type": "pageview", "name": "/old", "visitor": visitor, "at": float64(then.Unix()) + 0.25}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/new", "visitor": visitor}).want(t, 202)

	stats := a.do("GET", "/api/v1/projects/"+s.id+"/stats", nil).want(t, 200)
	day := time.Date(then.Year(), then.Month(), then.Day(), 0, 0, 0, 0, time.UTC).Unix()
	for _, b := range stats.get("buckets").([]any) {
		m := b.(map[string]any)
		if int64(m["at"].(float64)) == day && m["types"].(map[string]any)["pageview"].(float64) != 1 {
			t.Fatalf("the old event is not on its day: %v", m)
		}
	}
	log := a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200)
	if log.str("events", 0, "name") != "/new" || log.str("events", 1, "name") != "/old" || log.num("events", 1, "at") != int(then.Unix()) {
		t.Fatalf("log %s", log.raw)
	}
	if card := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+visitor, nil).want(t, 200); card.num("firstSeen") != int(then.Unix()) {
		t.Fatalf("first seen %d, want %d", card.num("firstSeen"), then.Unix())
	}

	for at, why := range map[any]string{
		float64(h.now.Add(time.Hour).Unix()): "future",
		"yesterday":                          "Unix seconds",
	} {
		got := h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": visitor, "at": at}).want(t, 202)
		if got.get("accepted") != false || !strings.Contains(got.str("message"), why) {
			t.Errorf("at %v: %s", at, got.raw)
		}
	}
	a.do("PATCH", "/api/v1/projects/"+s.id, map[string]any{"retention": "3mo"}).want(t, 200)
	got := h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": visitor, "at": float64(h.now.AddDate(0, -4, 0).Unix())}).want(t, 202)
	if got.get("accepted") != false || !strings.Contains(got.str("message"), "older than this project keeps") {
		t.Fatalf("an event past retention: %s", got.raw)
	}
}

func TestABulkRequestCountsWhatItCanAndSaysWhichItCouldNot(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	var events []any
	for i := range 5 {
		events = append(events, map[string]any{"type": "pageview", "name": fmt.Sprintf("/%d", i), "visitor": visitor,
			"at": float64(h.now.AddDate(0, 0, -i).Unix())})
	}
	events = append(events, map[string]any{"type": "lik", "name": "/", "visitor": visitor}, "not an event")
	got := h.with(s.key).do("POST", "/api/v1/events/bulk", events).want(t, 202)
	if got.num("accepted") != 5 || got.num("dropped", 0, "index") != 5 || got.str("dropped", 0, "code") != "unknown_type" ||
		got.num("dropped", 1, "index") != 6 || got.str("dropped", 1, "code") != "invalid" {
		t.Fatalf("answer %s", got.raw)
	}
	if n := a.do("GET", "/api/v1/projects/"+s.id+"/stats?period=7d", nil).want(t, 200).num("totals", "types", "pageview", "events"); n != 5 {
		t.Fatalf("%d events counted", n)
	}

	h.with(s.key).do("POST", "/api/v1/events/bulk", map[string]any{"type": "pageview"}).want(t, 400)
	many := make([]any, 1001)
	for i := range many {
		many[i] = map[string]any{"type": "pageview", "name": "/", "visitor": visitor}
	}
	h.with(s.key).do("POST", "/api/v1/events/bulk", many).want(t, 400)
	token := a.do("POST", "/api/auth/tokens", map[string]any{"name": "importer", "scope": "write", "expiresIn": "1d", "idleFor": "never"}).want(t, 201).str("secret")
	h.with(token).do("POST", "/api/v1/events/bulk", events).want(t, 403)
}

func TestADeletedTypesEventsAndVisitorsLeaveTheDashboardAtOnce(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}).want(t, 202)
	h.send(s, map[string]any{"type": "like", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72"}).want(t, 202)
	types := a.do("GET", "/api/v1/projects/"+s.id+"/types", nil).want(t, 200)
	like := types.str("types", 1, "id")
	a.do("DELETE", "/api/v1/projects/"+s.id+"/types/"+like, nil).want(t, 204)

	if n := a.do("GET", "/api/v1/projects/"+s.id+"/stats", nil).want(t, 200).num("totals", "visitors"); n != 1 {
		t.Fatalf("%d visitors after the type went", n)
	}
	if n := a.do("GET", "/api/v1/projects/"+s.id+"/lists/visitors", nil).want(t, 200).num("total"); n != 1 {
		t.Fatalf("%d visitors listed after the type went", n)
	}
	if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200).get("events").([]any)); n != 1 {
		t.Fatalf("%d events logged after the type went", n)
	}
	if n := a.do("GET", "/api/v1/projects", nil).want(t, 200).num("projects", 0, "visitors"); n != 1 {
		t.Fatalf("the projects list says %d visitors", n)
	}

	select {
	case <-h.store.SweepWake():
	default:
		t.Fatal("deleting the type did not wake the sweep")
	}
	if out, err := h.store.Sweep(context.Background()); err != nil || out.Events != 1 || out.Visitors != 1 {
		t.Fatalf("swept %+v, %v", out, err)
	}
	a.do("GET", "/api/v1/projects/"+s.id+"/visitors/0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72", nil).want(t, 404)
}

func TestTheLogKeepsToTheTypesAsked(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": visitor}).want(t, 202)
	h.send(s, map[string]any{"type": "like", "name": "/", "visitor": visitor}).want(t, 202)
	for q, want := range map[string]int{"": 2, "?types=pageview": 1, "?types=pageview,like": 2, "?types=nothing": 0} {
		if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events"+q, nil).want(t, 200).get("events").([]any)); n != want {
			t.Errorf("%q: %d events, want %d", q, n, want)
		}
	}
}

func TestAListKeepsToTheRowsThatHoldAMatch(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	for _, name := range []string{"/posts/hello", "/posts/Hello-again", "/about", "/100%_done"} {
		h.send(s, map[string]any{"type": "pageview", "name": name, "visitor": "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"}).want(t, 202)
	}
	for match, want := range map[string]int{"hello": 2, "%": 1, "_": 1, "nothing": 0, "": 4} {
		got := a.do("GET", "/api/v1/projects/"+s.id+"/lists/names?type=pageview&limit=10&match="+url.QueryEscape(match), nil).want(t, 200)
		if got.num("total") != want {
			t.Errorf("%q: %s", match, got.raw)
		}
	}
}

func TestAFilterGivenTwiceHoldsForEitherValue(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	if _, ok := a.do("POST", "/api/v1/projects/"+s.id+"/types", map[string]any{"slug": "play", "label": "Plays"}).want(t, 201).body["type"]; !ok {
		t.Fatal("no type")
	}
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f71"
	for _, typ := range []string{"pageview", "like", "play"} {
		h.send(s, map[string]any{"type": typ, "name": "/", "visitor": visitor, "request": map[string]any{"ip": "203.0.113.9"}}).want(t, 202)
	}
	for q, want := range map[string]int{
		"?type=like":                          1,
		"?type=like&type=play":                2,
		"?type=like&type=play&country=DE":     2,
		"?type=like&type=play&country=FR":     0,
		"?country=FR&country=DE":              3,
		"?country=unknown&country=DE":         3,
		"?referrer=direct&referrer=a.example": 3,
	} {
		if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events"+q, nil).want(t, 200).get("events").([]any)); n != want {
			t.Errorf("%s: %d events, want %d", q, n, want)
		}
	}
}

func TestAnAddressNarrowsToItsEvents(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	visitor := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f72"
	for _, ip := range []string{"203.0.113.9", "203.0.113.9", "198.51.100.7", "2001:db8::1"} {
		h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": visitor, "request": map[string]any{"ip": ip}}).want(t, 202)
	}
	for q, want := range map[string]int{
		"?ip=203.0.113.9":                 2,
		"?ip=::ffff:203.0.113.9":          2,
		"?ip=203.0.113.9&ip=198.51.100.7": 3,
		"?ip=2001:0db8:0:0:0:0:0:1":       1,
		"?ip=192.0.2.1":                   0,
	} {
		if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events"+q, nil).want(t, 200).get("events").([]any)); n != want {
			t.Errorf("%s: %d events, want %d", q, n, want)
		}
	}
	if n := len(a.do("GET", "/api/v1/projects/"+s.id+"/events?ip=nonsense", nil).want(t, 200).get("events").([]any)); n != 0 {
		t.Errorf("an address no event has: %d events, want 0", n)
	}
}

func TestNotLeavesOutWhatAFilterWouldKeep(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	one := "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f73"
	two := "0193b6e2-7c1a-7d3e-9f00-aaaabbbbcccc"
	h.send(s, map[string]any{"type": "pageview", "name": "/", "tag": "home", "visitor": one, "request": map[string]any{"ip": "203.0.113.9"}}).want(t, 202)
	h.send(s, map[string]any{"type": "like", "name": "/a", "visitor": one, "request": map[string]any{"ip": "198.51.100.7"}}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/b", "visitor": two}).want(t, 202)
	count := func(q string) int {
		return len(a.do("GET", "/api/v1/projects/"+s.id+"/events"+q, nil).want(t, 200).get("events").([]any))
	}
	// What a filter keeps and what not leaves are every event between them, events with no tag,
	// no address or no referrer among them.
	for _, f := range []string{"type=like", "visitor=" + one, "ip=203.0.113.9", "tag=home", "country=unknown", "referrer=direct", "visitor=4d5e6f73", "name=/a&name=/b"} {
		kept, left := count("?"+f), count("?"+strings.ReplaceAll("not."+f, "&", "&not."))
		if kept+left != 3 {
			t.Errorf("%s keeps %d and not leaves %d, of 3", f, kept, left)
		}
	}
	for q, want := range map[string]int{
		"?type=pageview&not.visitor=" + one:      1,
		"?not.type=like&not.type=pageview":       0,
		"?visitor=4d5e6f73":                      2, // a part of a UUID: the end a badge shows
		"?visitor=0193B6E2":                      3,
		"?visitor=aaaabbbbcccc&visitor=4d5e6f73": 3,
		"?not.visitor=aaaa":                      2,
		// What no event can have finds nothing, and is no error.
		"?visitor=%25":         0,
		"?country=Germany":     0,
		"?ip=nonsense":         0,
		"?not.country=Germany": 3,
	} {
		if n := count(q); n != want {
			t.Errorf("%s: %d events, want %d", q, n, want)
		}
	}
}

func TestASiteSaysWhoAVisitorIs(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	admin := "0193b6e2-7c1a-7d3e-9f00-000000000001"
	user := "0193b6e2-7c1a-7d3e-9f00-000000000002"
	anon := "0193b6e2-7c1a-7d3e-9f00-000000000003"
	who := func(id string, data map[string]any) map[string]any {
		return map[string]any{"id": id, "data": data}
	}
	// Before the admin says who they are, then after: their data holds for both events.
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": admin}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/a", "visitor": who(admin, map[string]any{"type": "admin", "name": "Ines", "plan": "pro"})}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/b", "visitor": who(user, map[string]any{"type": "user", "name": "Tomas"})}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/c", "visitor": anon}).want(t, 202)
	// null takes a key away; a value said by an event older than it changes nothing.
	h.send(s, map[string]any{"type": "pageview", "name": "/d", "visitor": who(admin, map[string]any{"plan": nil})}).want(t, 202)
	h.send(s, map[string]any{"type": "pageview", "name": "/e", "visitor": who(user, map[string]any{"type": "admin"}), "at": float64(h.now.Add(-time.Hour).Unix())}).want(t, 202)
	// A bot's data is nobody's.
	h.send(s, map[string]any{"type": "pageview", "name": "/f", "visitor": who(anon, map[string]any{"type": "admin"}),
		"request": map[string]any{"headers": map[string]any{"User-Agent": "Googlebot/2.1"}}}).want(t, 202)
	got := h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": who(anon, map[string]any{"no good": "x"})}).want(t, 202)
	if got.get("accepted") != false {
		t.Errorf("a key with a space: %v", got.body)
	}

	count := func(q string) int {
		return len(a.do("GET", "/api/v1/projects/"+s.id+"/events"+q, nil).want(t, 200).get("events").([]any))
	}
	for q, want := range map[string]int{
		"?visitor.data.type=admin":                         3,
		"?not.visitor.data.type=admin":                     3,
		"?visitor.data.type=admin&visitor.data.type=user":  5,
		"?visitor.data.name=Tomas":                         2,
		"?visitor.data.plan=pro":                           0,
		"?visitor.data.type=admin&visitor.data.name=Tomas": 0,
		"?who=all&visitor.data.type=admin":                 3,
	} {
		if n := count(q); n != want {
			t.Errorf("%s: %d events, want %d", q, n, want)
		}
	}

	data := a.do("GET", "/api/v1/projects/"+s.id+"/lists/data", nil).want(t, 200)
	var said []string
	for _, r := range data.get("rows").([]any) {
		row := r.(map[string]any)
		said = append(said, fmt.Sprintf("%s=%s:%v", row["dataKey"], row["key"], row["visitors"]))
	}
	sort.Strings(said)
	if strings.Join(said, " ") != "name=Ines:1 name=Tomas:1 type=admin:1 type=user:1" {
		t.Errorf("data list: %v", said)
	}

	card := a.do("GET", "/api/v1/projects/"+s.id+"/visitors/"+admin, nil).want(t, 200)
	if card.str("data", "type") != "admin" || card.str("data", "name") != "Ines" || card.get("data", "plan") != nil {
		t.Errorf("card's data: %v", card.get("data"))
	}

	// A visitor's badges are the values of the keys the project names, in its order.
	a.do("PATCH", "/api/v1/projects/"+s.id, map[string]any{"visitorBadges": []string{"name", "type"}}).want(t, 200)
	a.do("PATCH", "/api/v1/projects/"+s.id, map[string]any{"visitorBadges": []string{"no good"}}).want(t, 400)
	log := a.do("GET", "/api/v1/projects/"+s.id+"/events", nil).want(t, 200)
	badges := map[string]string{}
	for _, e := range log.get("events").([]any) {
		v := e.(map[string]any)["visitor"].(map[string]any)
		badges[v["id"].(string)] = fmt.Sprint(v["badges"])
	}
	if badges[admin] != "[map[key:name value:Ines] map[key:type value:admin]]" || badges[user] != "[map[key:name value:Tomas] map[key:type value:user]]" || badges[anon] != "<nil>" {
		t.Errorf("badges: %v", badges)
	}
	who2 := a.do("GET", "/api/v1/projects/"+s.id+"/lists/visitors", nil).want(t, 200)
	for _, r := range who2.get("rows").([]any) {
		row := r.(map[string]any)
		if row["key"] == admin && fmt.Sprint(row["badges"]) != "[map[key:name value:Ines] map[key:type value:admin]]" {
			t.Errorf("who's badges: %v", row)
		}
	}
	if got := a.do("GET", "/api/v1/projects/"+s.id, nil).want(t, 200).get("project", "visitorBadges"); fmt.Sprint(got) != "[name type]" {
		t.Errorf("project's badges: %v", got)
	}
}

// Each request is logged with the address it came from.
func TestARequestIsLoggedWithTheAddressItCameFrom(t *testing.T) {
	h := newHarness(t)
	h.browser().do("GET", "/api/nope", nil)
	want := `"msg":"request answered","ip":"127.0.0.1","method":"GET","path":"/api/nope"`
	if !strings.Contains(h.log.String(), want) {
		t.Errorf("no %s in:\n%s", want, h.log.String())
	}
}

func TestTheProjectsListCarriesThirtyDaysOfVisitors(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	s := a.site("Blog")
	for _, v := range []string{"0193b6e2-7c1a-7d3e-9f00-000000000011", "0193b6e2-7c1a-7d3e-9f00-000000000012"} {
		h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": v}).want(t, 202)
	}
	h.send(s, map[string]any{"type": "pageview", "name": "/", "visitor": "0193b6e2-7c1a-7d3e-9f00-000000000011",
		"at": float64(h.now.AddDate(0, 0, -3).Unix())}).want(t, 202)
	list := a.do("GET", "/api/v1/projects", nil).want(t, 200)
	daily := list.get("projects", 0, "daily").([]any)
	if len(daily) != 30 || daily[29] != float64(2) || daily[26] != float64(1) {
		t.Errorf("daily: %v", daily)
	}
}

func TestAUsersZoneIsKeptWithThem(t *testing.T) {
	h := newHarness(t)
	a := h.admin()
	if z := a.do("GET", "/api/auth/me", nil).want(t, 200).str("user", "zone"); z != "utc" {
		t.Fatalf("a new user's zone is %q", z)
	}
	if z := a.do("PUT", "/api/auth/zone", map[string]any{"zone": "local"}).want(t, 200).str("user", "zone"); z != "local" {
		t.Fatalf("set: %q", z)
	}
	if z := a.do("GET", "/api/auth/me", nil).want(t, 200).str("user", "zone"); z != "local" {
		t.Fatalf("kept: %q", z)
	}
	a.do("PUT", "/api/auth/zone", map[string]any{"zone": "Europe/Berlin"}).want(t, 400)
}
