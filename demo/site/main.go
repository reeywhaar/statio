// Command site is a little invented site that tells statio what happens on it, from its own
// server: a pageview after each page it serves, and the likes and plays its pages post back to
// it. It is the example docs/events.md points at, so it uses the standard library alone.
//
//	STATIO_URL=https://statio.example.com STATIO_KEY=statio_key_… go run ./demo/site
package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type site struct {
	statioURL string
	statioKey string
	siteURL   string // the site's public origin, which request.url starts with
	proxies   []netip.Prefix
	client    *http.Client
	log       *slog.Logger
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	proxies, err := parseProxies(env("TRUSTED_PROXIES", "private"))
	if err != nil {
		log.Error("TRUSTED_PROXIES", "error", err)
		os.Exit(1)
	}
	s := &site{
		statioURL: strings.TrimSuffix(os.Getenv("STATIO_URL"), "/"),
		statioKey: os.Getenv("STATIO_KEY"),
		siteURL:   strings.TrimSuffix(env("SITE_URL", "http://site.localhost:8081"), "/"),
		proxies:   proxies,
		client:    &http.Client{Timeout: 2 * time.Second},
		log:       log,
	}
	if s.statioURL == "" || s.statioKey == "" {
		log.Warn("STATIO_URL or STATIO_KEY is unset, so pages are served and their events go nowhere")
	}

	addr := ":" + env("PORT", "8081")
	server := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	log.Info("serving", "addr", addr, "site", s.siteURL)
	if err := server.ListenAndServe(); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func (s *site) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		s.page(w, r, "home", "home", "Notes", posts)
	})
	mux.HandleFunc("GET /posts/{post}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := findPost(r.PathValue("post"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.page(w, r, "post", "post", p.Title, p)
	})
	mux.HandleFunc("GET /tags/{tag}", func(w http.ResponseWriter, r *http.Request) {
		tag := r.PathValue("tag")
		tagged := postsTagged(tag)
		if len(tagged) == 0 {
			http.NotFound(w, r)
			return
		}
		s.page(w, r, "tag", "tag", tag, map[string]any{"Tag": tag, "Posts": tagged})
	})
	mux.HandleFunc("GET /music", func(w http.ResponseWriter, r *http.Request) {
		s.page(w, r, "music", "music", "Music", tracks)
	})
	mux.HandleFunc("GET /audio/{track}", func(w http.ResponseWriter, r *http.Request) {
		t, ok := findTrack(r.PathValue("track"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		// ServeContent answers the range requests an <audio> element makes.
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, t.Slug+".wav", time.Time{}, bytes.NewReader(wav(t.Notes)))
	})

	// Signing in is a name and nothing more, as this site has no accounts: enough for its events
	// to say who the visitor is. A real site reads its own session instead.
	mux.HandleFunc("POST /sign-in", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.PostFormValue("name"))
		if name == "" || utf8.RuneCountInString(name) > 40 {
			http.Error(w, "A name is 1 to 40 characters.", http.StatusBadRequest)
			return
		}
		s.setMember(w, name, 400*24*60*60)
		http.Redirect(w, r, back(r), http.StatusSeeOther)
	})
	mux.HandleFunc("POST /sign-out", func(w http.ResponseWriter, r *http.Request) {
		s.setMember(w, "", -1)
		http.Redirect(w, r, back(r), http.StatusSeeOther)
	})

	// What a visitor does in the page comes here first, and goes on to statio once this server
	// has checked it, as it checks any request.
	mux.HandleFunc("POST /like/{post}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := findPost(r.PathValue("post"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		visitor := s.who(w, r)
		w.WriteHeader(http.StatusNoContent)
		s.send(r, event{Type: "like", Name: "/posts/" + p.Slug, Link: "/posts/" + p.Slug, Tag: "post", Visitor: visitor})
	})
	mux.HandleFunc("POST /play/{track}", func(w http.ResponseWriter, r *http.Request) {
		t, ok := findTrack(r.PathValue("track"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		visitor := s.who(w, r)
		w.WriteHeader(http.StatusNoContent)
		s.send(r, event{Type: "play", Name: t.Title, Link: "/music", Tag: t.Album, Visitor: visitor})
	})
	return mux
}

// view is what a page's template is given: its title, who is signed in, and the page's own.
type view struct {
	Title, Member string
	Data          any
}

// page serves a page, and once it has been served, sends its pageview.
func (s *site) page(w http.ResponseWriter, r *http.Request, tag, name, title string, data any) {
	var body bytes.Buffer
	if err := pages.ExecuteTemplate(&body, name, view{Title: title, Member: member(r), Data: data}); err != nil {
		s.log.Error("page not rendered", "page", name, "error", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	visitor := s.who(w, r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(body.Bytes())
	s.send(r, event{Type: "pageview", Name: r.URL.Path, Link: r.URL.Path, Tag: tag, Visitor: visitor})
}

const memberCookie = "site_member"

// member is the name the visitor signed in with, "" for none.
func member(r *http.Request) string {
	c, err := r.Cookie(memberCookie)
	if err != nil {
		return ""
	}
	name, err := url.QueryUnescape(c.Value)
	if err != nil || utf8.RuneCountInString(name) > 40 {
		return ""
	}
	return name
}

// setMember keeps the name for maxAge seconds, or takes it away with -1.
func (s *site) setMember(w http.ResponseWriter, name string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     memberCookie,
		Value:    url.QueryEscape(name),
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(s.siteURL, "https://"),
	})
}

// who is the visitor as an event names them: their id, and once they have signed in, what the
// site says of them, so statio can show their name and leave members out. Signing out leaves
// what was said: the visitor was that person, and the next to sign in on the browser says anew.
func (s *site) who(w http.ResponseWriter, r *http.Request) any {
	id := s.visitor(w, r)
	if name := member(r); name != "" {
		return knownVisitor{ID: id, Data: map[string]string{"name": name, "type": "member"}}
	}
	return id
}

// back is where a form posted from a page returns to: that page, or the home page.
func back(r *http.Request) string {
	if ref, err := url.Parse(r.Header.Get("Referer")); err == nil && ref.Host == r.Host && strings.HasPrefix(ref.Path, "/") {
		return ref.RequestURI()
	}
	return "/"
}

const visitorCookie = "site_visitor"

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// visitor is the id in the visitor's cookie, or a new one, and sets the cookie again, so it
// lasts 400 days from the latest visit.
func (s *site) visitor(w http.ResponseWriter, r *http.Request) string {
	var id string
	if c, err := r.Cookie(visitorCookie); err == nil && uuidShape.MatchString(c.Value) {
		id = strings.ToLower(c.Value)
	} else {
		id = newUUIDv7()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     visitorCookie,
		Value:    id,
		Path:     "/",
		MaxAge:   400 * 24 * 60 * 60,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(s.siteURL, "https://"),
	})
	return id
}

// newUUIDv7 is a UUID whose first 48 bits are the time in milliseconds, so ids sort as visitors
// first came, and the rest random.
func newUUIDv7() string {
	var b [16]byte
	rand.Read(b[:])
	ms := time.Now().UnixMilli()
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = 0x70 | b[6]&0x0f // version 7
	b[8] = 0x80 | b[8]&0x3f // RFC 9562's variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// clientIP is the visitor's address. Each proxy appends who it heard from to X-Forwarded-For, so
// the header is read from the right, past the proxies this site trusts, and the first hop that is
// not one is the visitor. From anybody else the header is their own claim, and whoever connected
// is the visitor.
func (s *site) clientIP(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	addr := peer.Addr().Unmap()
	if !s.trusts(addr) {
		return addr.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = hop.Unmap()
		if !s.trusts(addr) {
			break
		}
	}
	return addr.String()
}

func (s *site) trusts(addr netip.Addr) bool {
	for _, p := range s.proxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// parseProxies reads addresses, ranges, "private" and "none", split by commas or spaces.
// "private" is where a proxy on the same host or Docker network connects from.
func parseProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' }) {
		switch {
		case f == "none":
		case f == "private":
			for _, p := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "127.0.0.0/8", "::1/128"} {
				out = append(out, netip.MustParsePrefix(p))
			}
		case strings.Contains(f, "/"):
			p, err := netip.ParsePrefix(f)
			if err != nil {
				return nil, fmt.Errorf("%q is not a range", f)
			}
			out = append(out, p.Masked())
		default:
			a, err := netip.ParseAddr(f)
			if err != nil {
				return nil, fmt.Errorf("%q is not an address, a range, \"private\" or \"none\"", f)
			}
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out, nil
}
