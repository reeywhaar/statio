package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// sent is one request statio received.
type sent struct {
	path, authorization, contentType string
	body                             map[string]any
}

// fakeStatio accepts every event and hands each to the test.
func fakeStatio(t *testing.T) (*httptest.Server, chan sent) {
	t.Helper()
	got := make(chan sent, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("statio was sent %q: %v", raw, err)
		}
		got <- sent{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body}
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"accepted": true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func newSite(t *testing.T, statioURL string) *site {
	t.Helper()
	proxies, err := parseProxies("private")
	if err != nil {
		t.Fatal(err)
	}
	return &site{
		statioURL: statioURL,
		statioKey: "statio_key_test",
		siteURL:   "https://harbor.example",
		proxies:   proxies,
		client:    &http.Client{Timeout: 2 * time.Second},
		log:       slog.New(slog.DiscardHandler),
	}
}

func next(t *testing.T, got chan sent) sent {
	t.Helper()
	select {
	case s := <-got:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("statio was sent nothing")
		return sent{}
	}
}

// nothing checks that statio is sent nothing more, for a short while.
func nothing(t *testing.T, got chan sent) {
	t.Helper()
	select {
	case s := <-got:
		t.Errorf("statio was sent %v", s.body)
	case <-time.After(100 * time.Millisecond):
	}
}

const visitor = "0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70"

func TestAPageServedSendsStatioItsPageview(t *testing.T) {
	statio, got := fakeStatio(t)
	s := newSite(t, statio.URL)

	r := httptest.NewRequest(http.MethodGet, "/posts/tape-loops?utm_source=mastodon", nil)
	// Through a proxy on the private network, which heard from the visitor.
	r.RemoteAddr = "10.0.0.2:51234"
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1")
	r.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	r.Header.Set("Referer", "https://mastodon.social/")
	r.Header.Set("Authorization", "Basic aGFyYm9yOnRhcGVz")
	r.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
	r.AddCookie(&http.Cookie{Name: "session", Value: "the visitor's sign-in"})
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "What tape loops taught us") {
		t.Fatalf("served %d: %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()
	if len(cookie) != 1 || cookie[0].Name != visitorCookie || cookie[0].Value != visitor || !cookie[0].HttpOnly ||
		cookie[0].SameSite != http.SameSiteLaxMode || cookie[0].MaxAge != 400*24*60*60 || !cookie[0].Secure {
		t.Errorf("the visitor's cookie was set as %v", w.Header().Values("Set-Cookie"))
	}

	e := next(t, got)
	if e.path != "/api/v1/events" || e.authorization != "Bearer statio_key_test" || e.contentType != "application/json" {
		t.Errorf("sent to %s with %q as %q", e.path, e.authorization, e.contentType)
	}
	want := map[string]any{
		"type":    "pageview",
		"name":    "/posts/tape-loops",
		"link":    "/posts/tape-loops",
		"tag":     "post",
		"visitor": visitor,
		"request": map[string]any{
			"ip":  "203.0.113.9",
			"url": "https://harbor.example/posts/tape-loops?utm_source=mastodon",
			"headers": map[string]any{
				"User-Agent":      []any{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1"},
				"Accept-Language": []any{"de-DE,de;q=0.9"},
				"Referer":         []any{"https://mastodon.social/"},
				"X-Forwarded-For": []any{"203.0.113.9"},
			},
		},
	}
	if !reflect.DeepEqual(e.body, want) {
		got, _ := json.MarshalIndent(e.body, "", "  ")
		t.Errorf("statio was sent\n%s", got)
	}
}

func TestANewVisitorIsGivenAUUIDv7(t *testing.T) {
	statio, got := fakeStatio(t)
	s := newSite(t, statio.URL)

	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	cookie := w.Result().Cookies()
	if len(cookie) != 1 || !uuidShape.MatchString(cookie[0].Value) || cookie[0].Value[14] != '7' || !strings.ContainsRune("89ab", rune(cookie[0].Value[19])) {
		t.Fatalf("a new visitor was given %v", w.Header().Values("Set-Cookie"))
	}
	if e := next(t, got); e.body["visitor"] != cookie[0].Value || e.body["tag"] != "home" || e.body["name"] != "/" {
		t.Errorf("statio was sent %v", e.body)
	}
}

func TestALikeAndAPlayAreCheckedAndSentOn(t *testing.T) {
	statio, got := fakeStatio(t)
	s := newSite(t, statio.URL)
	post := func(path string) int {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, r)
		return w.Code
	}

	if code := post("/like/tape-loops"); code != http.StatusNoContent {
		t.Fatalf("a like was answered %d", code)
	}
	e := next(t, got)
	if e.body["type"] != "like" || e.body["name"] != "/posts/tape-loops" || e.body["link"] != "/posts/tape-loops" ||
		e.body["tag"] != "post" || e.body["visitor"] != visitor {
		t.Errorf("a like was sent as %v", e.body)
	}

	if code := post("/play/lantern"); code != http.StatusNoContent {
		t.Fatalf("a play was answered %d", code)
	}
	e = next(t, got)
	if e.body["type"] != "play" || e.body["name"] != "Lantern" || e.body["link"] != "/music" || e.body["tag"] != "low-water" {
		t.Errorf("a play was sent as %v", e.body)
	}

	for _, path := range []string{"/like/no-such-post", "/play/no-such-track"} {
		if code := post(path); code != http.StatusNotFound {
			t.Errorf("%s was answered %d", path, code)
		}
	}
	nothing(t, got)
}

func TestOnlyAPageServedIsAPageview(t *testing.T) {
	statio, got := fakeStatio(t)
	s := newSite(t, statio.URL)

	for path, code := range map[string]int{"/posts/no-such-post": 404, "/tags/nothing": 404, "/nowhere": 404, "/audio/low-tide": 200} {
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != code {
			t.Errorf("%s was answered %d", path, w.Code)
		}
	}
	nothing(t, got)

	for path, tag := range map[string]string{"/tags/notes": "tag", "/music": "music"} {
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if e := next(t, got); w.Code != http.StatusOK || e.body["name"] != path || e.body["tag"] != tag {
			t.Errorf("%s was answered %d and sent as %v", path, w.Code, e.body)
		}
	}
}

func TestATrackIsAWAVToPlay(t *testing.T) {
	s := newSite(t, "")
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/audio/fog-signal", nil))
	b := w.Body.Bytes()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "audio/wav" || len(b) != 44+2*3*8000 ||
		string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " {
		t.Errorf("served %d, %s, %d bytes", w.Code, w.Header().Get("Content-Type"), len(b))
	}
}

func TestWithoutStatioPagesAreServedAllTheSame(t *testing.T) {
	s := newSite(t, "")
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/posts/hello-harbor", nil))
	if w.Code != http.StatusOK {
		t.Errorf("served %d", w.Code)
	}
}

func TestTheVisitorIsTheFirstHopPastTheTrustedProxies(t *testing.T) {
	for _, c := range []struct {
		proxies, peer, forwarded, want string
	}{
		{"private", "10.0.0.2:1", "203.0.113.9", "203.0.113.9"},
		{"private", "10.0.0.2:1", "198.51.100.1, 203.0.113.9, 172.16.0.5", "203.0.113.9"},
		{"private", "[::1]:1", "2001:db8::9", "2001:db8::9"},
		// A stranger's header is their own claim.
		{"private", "203.0.113.9:1", "198.51.100.1", "203.0.113.9"},
		{"none", "10.0.0.2:1", "203.0.113.9", "10.0.0.2"},
		{"10.0.0.2", "10.0.0.2:1", "10.0.0.3", "10.0.0.3"},
		// Everybody on the way trusted: the furthest is the visitor.
		{"private", "10.0.0.2:1", "192.168.1.20, 10.0.0.3", "192.168.1.20"},
		{"private", "10.0.0.2:1", "", "10.0.0.2"},
		{"private", "10.0.0.2:1", "not an address, 203.0.113.9", "203.0.113.9"},
	} {
		proxies, err := parseProxies(c.proxies)
		if err != nil {
			t.Fatal(err)
		}
		s := &site{proxies: proxies}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.peer
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := s.clientIP(r); got != c.want {
			t.Errorf("from %s through %q trusting %q: %s, wanted %s", c.peer, c.forwarded, c.proxies, got, c.want)
		}
	}
	if _, err := parseProxies("private, nonsense"); err == nil {
		t.Error("nonsense was read as a proxy")
	}
}

func TestASignedInVisitorIsSentWithWhatTheSiteSaysOfThem(t *testing.T) {
	statio, got := fakeStatio(t)
	s := newSite(t, statio.URL)

	r := httptest.NewRequest(http.MethodPost, "/sign-in", strings.NewReader("name=Ines+K"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Referer", "http://example.com/music")
	r.Host = "example.com"
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/music" {
		t.Fatalf("signing in was answered %d, to %q", w.Code, w.Header().Get("Location"))
	}
	var signed *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == memberCookie {
			signed = c
		}
	}
	if signed == nil || !signed.HttpOnly || signed.SameSite != http.SameSiteLaxMode {
		t.Fatalf("signing in set %v", w.Header().Values("Set-Cookie"))
	}

	r = httptest.NewRequest(http.MethodGet, "/music", nil)
	r.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
	r.AddCookie(signed)
	w = httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "Ines K") || !strings.Contains(w.Body.String(), "Sign out") {
		t.Errorf("the page does not say who is signed in: %s", w.Body)
	}
	e := next(t, got)
	want := map[string]any{"id": visitor, "data": map[string]any{"name": "Ines K", "type": "member"}}
	if !reflect.DeepEqual(e.body["visitor"], want) {
		t.Errorf("the visitor was sent as %v", e.body["visitor"])
	}

	r = httptest.NewRequest(http.MethodPost, "/sign-out", nil)
	w = httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Name != memberCookie || c[0].MaxAge >= 0 || w.Header().Get("Location") != "/" {
		t.Errorf("signing out set %v, to %q", w.Header().Values("Set-Cookie"), w.Header().Get("Location"))
	}

	r = httptest.NewRequest(http.MethodPost, "/sign-in", strings.NewReader("name="))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	s.routes().ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("an empty name was answered %d", w.Code)
	}
}
