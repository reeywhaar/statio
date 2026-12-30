// Package api is the HTTP surface: handlers, the guards, and static serving. See docs/api.md.
//
// It takes an fs.FS, so tests drive an fstest.MapFS and `go test ./...` passes with no
// frontend build present.
package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"statio/internal/app"
	"statio/internal/config"
	"statio/internal/ingest"
	"statio/internal/rdap"
	"statio/internal/store"
)

// bodyMax bounds a JSON request.
const bodyMax = 1 << 20

// Networks is who holds an address, as far as a request can ask: what is known now, with
// lookups for the rest started behind it.
type Networks interface {
	Known(ctx context.Context, ips []string) map[string]rdap.Network
}

// Server holds what every handler needs.
//
// Rate limiters belong on it, not at package level: two instances in one process would
// otherwise share one budget.
type Server struct {
	cfg      *config.Config
	log      *slog.Logger
	store    *store.Store
	spa      *SPA
	ingest   *ingest.Ingest
	networks Networks
	mux      *http.ServeMux

	loginAll  *limiter
	loginIP   *limiter
	loginName *limiter

	mu sync.Mutex
	// links are the agent access links that still show their token, by a digest of their code.
	// Only in memory: a link lasts minutes, a restart that drops one costs a new link, and a code
	// on disk would be a token on disk.
	links map[string]accessLink
}

// New wires the routes. Authorization is decided at registration, so a handler cannot forget
// to check: one registered without its guard is visibly registered without it.
func New(cfg *config.Config, log *slog.Logger, st *store.Store, spa *SPA, in *ingest.Ingest, networks Networks) *Server {
	s := &Server{
		cfg:       cfg,
		log:       log,
		store:     st,
		spa:       spa,
		ingest:    in,
		networks:  networks,
		mux:       http.NewServeMux(),
		loginAll:  newLimiter(30, 2*time.Second),
		loginIP:   newLimiter(5, 20*time.Second),
		loginName: newLimiter(5, 12*time.Second),
		links:     map[string]accessLink{},
	}

	s.mux.HandleFunc("GET /healthz", s.healthz)

	// Signing in, and what a password link opens.
	s.mux.HandleFunc("POST /api/auth/login", s.login)
	s.mux.HandleFunc("POST /api/auth/link/check", s.checkLink)
	s.mux.HandleFunc("POST /api/auth/link", s.useLink)
	s.mux.Handle("POST /api/auth/logout", s.requireSession(s.logout))
	s.mux.Handle("GET /api/auth/me", s.requireSession(s.me))
	s.mux.Handle("PUT /api/auth/password", s.requireSession(s.changePassword))
	s.mux.Handle("PUT /api/auth/zone", s.requireSession(s.setZone))
	s.mux.Handle("GET /api/auth/sessions", s.requireSession(s.listSessions))
	s.mux.Handle("DELETE /api/auth/sessions/{id}", s.requireSession(s.endSession))
	s.mux.Handle("DELETE /api/auth/sessions", s.requireSession(s.endOtherSessions))

	// Tokens are a signed-in browser's to make, never a token's: a leaked one cannot make itself
	// another.
	s.mux.Handle("GET /api/auth/tokens", s.requireSession(s.listTokens))
	s.mux.Handle("POST /api/auth/tokens", s.requireSession(s.issueToken))
	s.mux.Handle("DELETE /api/auth/tokens/{id}", s.requireSession(s.revokeToken))
	s.mux.Handle("POST /api/auth/tokens/{id}/extend", s.requireSession(s.extendToken))
	s.mux.Handle("POST /api/auth/agent-access", s.requireSession(s.agentAccess))
	s.mux.HandleFunc("GET /agent-access/{code}", s.accessPage)

	// Users, an admin's.
	s.mux.Handle("GET /api/auth/users", s.requireAdmin(s.listUsers))
	s.mux.Handle("POST /api/auth/invitations", s.requireAdmin(s.invite))
	s.mux.Handle("DELETE /api/auth/invitations/{id}", s.requireAdmin(s.revokeInvitation))
	s.mux.Handle("POST /api/auth/users/{id}/reset", s.requireAdmin(s.resetUser))
	s.mux.Handle("PATCH /api/auth/users/{id}", s.requireAdmin(s.patchUser))
	s.mux.Handle("DELETE /api/auth/users/{id}", s.requireAdmin(s.deleteUser))

	// Events, from a site's server, with a key.
	s.mux.HandleFunc("POST /api/v1/events", s.postEvent)
	s.mux.HandleFunc("POST /api/v1/events/bulk", s.postEvents)

	// Projects, their types, keys and dashboard, with a session or a token.
	s.mux.Handle("GET /api/v1/projects", s.read(s.listProjects))
	s.mux.Handle("POST /api/v1/projects", s.write(s.createProject))
	s.mux.Handle("GET /api/v1/projects/{id}", s.read(s.getProject))
	s.mux.Handle("PATCH /api/v1/projects/{id}", s.write(s.patchProject))
	s.mux.Handle("DELETE /api/v1/projects/{id}", s.write(s.deleteProject))
	s.mux.Handle("GET /api/v1/projects/{id}/older", s.read(s.older))
	s.mux.Handle("GET /api/v1/projects/{id}/types", s.read(s.listTypes))
	s.mux.Handle("POST /api/v1/projects/{id}/types", s.write(s.createType))
	s.mux.Handle("PUT /api/v1/projects/{id}/types/order", s.write(s.orderTypes))
	s.mux.Handle("PATCH /api/v1/projects/{id}/types/{type}", s.write(s.patchType))
	s.mux.Handle("DELETE /api/v1/projects/{id}/types/{type}", s.write(s.deleteType))
	s.mux.Handle("GET /api/v1/projects/{id}/keys", s.read(s.listKeys))
	s.mux.Handle("POST /api/v1/projects/{id}/keys", s.write(s.createKey))
	s.mux.Handle("DELETE /api/v1/projects/{id}/keys/{key}", s.write(s.deleteKey))
	s.mux.Handle("GET /api/v1/projects/{id}/stats", s.read(s.stats))
	s.mux.Handle("GET /api/v1/projects/{id}/lists/{list}", s.read(s.list))
	s.mux.Handle("GET /api/v1/projects/{id}/events", s.read(s.eventLog))
	s.mux.Handle("PATCH /api/v1/projects/{id}/events", s.write(s.changeEvents))
	s.mux.Handle("DELETE /api/v1/projects/{id}/events/{event}", s.write(s.deleteEvent))
	s.mux.Handle("GET /api/v1/projects/{id}/visitors/{visitor}", s.read(s.visitor))
	s.mux.Handle("POST /api/v1/projects/{id}/visitors/{visitor}/merge", s.write(s.mergeVisitors))
	s.mux.Handle("GET /api/v1/projects/{id}/live", s.read(s.live))

	// What /api/v1 is, for whoever is about to ask for a token to use it.
	s.mux.HandleFunc("GET /api/v1/openapi.json", s.openAPI)

	// Catch-all, so a mistyped API path never falls through to the SPA and reaches a fetch as
	// an HTML document it cannot parse.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		refuse(w, http.StatusNotFound, CodeNotFound, "There is no such endpoint. /api/v1/openapi.json and docs/api.md list them all.")
	})

	s.mux.Handle("/", s.gate(spa))
	return s
}

const signInPath = "/login"

// gate decides who gets which document, before the bundle loads.
//
// A signed-out visitor handed the application shell sees the whole interface draw and then
// every panel in it fail. Only shells are gated: a file is served to anybody, which is what lets
// the sign-in page load its own stylesheet.
func (s *Server) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sh := s.spa.shellFor(r.URL.Path)
		if sh == nil {
			next.ServeHTTP(w, r)
			return
		}
		_, ok, err := s.signedIn(w, r)
		switch {
		case err != nil:
			s.log.Error("a session could not be read", "error", err.Error())
			http.Error(w, "The sign-in could not be read.", http.StatusInternalServerError)
		case !ok && !sh.public:
			redirect(w, r, signInPath)
		case ok && r.URL.Path == signInPath:
			redirect(w, r, "/")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// redirect sends a navigation elsewhere, uncached, or a browser would keep redirecting after
// the sign-in that fixed it.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to, http.StatusFound)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(context.WithValue(r.Context(), ctxStart, time.Now()))
	sv := &served{ResponseWriter: w}
	defer s.logRequest(r, sv)
	s.guard(s.mux).ServeHTTP(sv, r)
}

// served is what a request's line in the log says: the status it was answered with, and who
// asked, by user and token.
type served struct {
	http.ResponseWriter
	status int
	user   string
	token  string
}

func (sv *served) WriteHeader(code int) {
	if sv.status == 0 {
		sv.status = code
	}
	sv.ResponseWriter.WriteHeader(code)
}

func (sv *served) Write(b []byte) (int, error) {
	if sv.status == 0 {
		sv.status = http.StatusOK
	}
	return sv.ResponseWriter.Write(b)
}

func (sv *served) Unwrap() http.ResponseWriter { return sv.ResponseWriter }

// logRequest says what was changed, from which address, and how it was answered: writes at info,
// reads at debug, so the dashboard reading every five seconds does not fill the log. Not the query,
// not the bundle's files or the health check, and not events, which arrive with every page a site
// serves and say what they need to in their own lines when dropped.
func (s *Server) logRequest(r *http.Request, sv *served) {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") {
		return
	}
	status := cmp.Or(sv.status, http.StatusOK)
	level := slog.LevelDebug
	switch {
	case status >= 500:
		level = slog.LevelWarn
	case path == "/api/v1/events" || path == "/api/v1/events/bulk":
	case r.Method != http.MethodGet:
		level = slog.LevelInfo
	}
	attrs := []any{"ip", s.clientIP(r), "method", r.Method, "path", path, "status", status, "took", elapsed(r)}
	if sv.user != "" {
		attrs = append(attrs, "user", sv.user)
	}
	if sv.token != "" {
		attrs = append(attrs, "token", sv.token)
	}
	s.log.Log(r.Context(), level, "request answered", attrs...)
}

type ctxKey int

const (
	ctxStart ctxKey = iota
	ctxCaller
)

func elapsed(r *http.Request) time.Duration {
	if at, ok := r.Context().Value(ctxStart).(time.Time); ok {
		return time.Since(at).Round(100 * time.Microsecond)
	}
	return 0
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": app.Version})
}

// guard is the CSRF defense: SameSite on the cookie, Sec-Fetch-Site, and a declared content
// type. It leans on this origin being the only one the browser talks to: no
// Access-Control-Allow-Origin is ever sent, and events come from servers, which need none.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		// A browser sets this; a script cannot forge it.
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			refuse(w, http.StatusForbidden, CodeForbidden, "That request came from somewhere else.")
			return
		}
		// Only when a body is present: a write with nothing to say carries none.
		if r.ContentLength != 0 && !isJSON(r.Header.Get("Content-Type")) {
			refuse(w, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, "Send application/json.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// decode reads a JSON body into v, refusing anything it does not recognize: a caller's typo'd
// field is a refusal saying so rather than an ignored intention.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	// MaxBytesReader rather than LimitReader: a limit that cuts the body short silently reads as
	// JSON that ends early. Hitting this limit says so.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, bodyMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			refuse(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, fmt.Sprintf("That request body is over %d MB.", bodyMax>>20))
			return false
		}
		refuse(w, http.StatusBadRequest, CodeInvalid, "That request body is not the JSON this expects: "+err.Error())
		return false
	}
	return true
}

// fail maps a store error onto a status and a code, in the one place that does.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		refuse(w, http.StatusNotFound, CodeNotFound, sentence(err, "There is no such thing."))
	case errors.Is(err, store.ErrConflict):
		refuse(w, http.StatusConflict, CodeConflict, sentence(err, "That already exists."))
	case errors.Is(err, store.ErrInvalid):
		refuse(w, http.StatusBadRequest, CodeInvalid, sentence(err, "That request is not valid."))
	case errors.Is(err, store.ErrRefused):
		refuse(w, http.StatusUnauthorized, CodeUnauthenticated, sentence(err, "That name and password do not match."))
	case errors.Is(err, context.Canceled):
		// The caller left, or the process is stopping: nobody reads an answer.
	default:
		// An unclassified error is a bug, and the message that reaches the caller deliberately
		// does not say what it was.
		s.log.Error("request failed with an error nothing here explains", "method", r.Method, "path", r.URL.Path, "error", err.Error())
		refuse(w, http.StatusInternalServerError, CodeInternal, "Something went wrong here.")
	}
}

// sentence is the error's own text when it carries one written for a reader.
func sentence(err error, fallback string) string {
	switch msg := err.Error(); msg {
	case "", store.ErrNotFound.Error(), store.ErrConflict.Error(), store.ErrInvalid.Error(), store.ErrRefused.Error():
		return fallback
	default:
		return msg
	}
}

func isJSON(ct string) bool {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.TrimSpace(ct) == "application/json"
}

// base is the address links are made with.
func (s *Server) base() string { return s.cfg.PublicURL.String() }
