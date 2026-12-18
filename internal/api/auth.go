package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"statio/internal/app"
	"statio/internal/store"
	"statio/internal/useragent"
)

// CookieName is the one cookie statio sets.
const CookieName = "statio_session"

// caller is who a request is: a user, through a session or one of their tokens.
type caller struct {
	user store.User
	// token is the token the request came with, nil for a session.
	token *store.Token
	// session is the session's id, "" for a token.
	session string
}

// scope is what the caller may do: a token's, or everything for a session.
func (c caller) scope() string {
	if c.token != nil {
		return c.token.Scope
	}
	return app.ScopeWrite
}

func callerOf(r *http.Request) caller {
	c, _ := r.Context().Value(ctxCaller).(caller)
	return c
}

func (s *Server) with(w http.ResponseWriter, r *http.Request, c caller) *http.Request {
	if sv, ok := w.(*served); ok {
		sv.user = c.user.ID
		if c.token != nil {
			sv.token = c.token.Name
		}
	}
	return r.WithContext(context.WithValue(r.Context(), ctxCaller, c))
}

// cookie is the session cookie a request carries, or "".
func cookie(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// setCookie sets the session cookie to last until expires, by the store's clock. Max-Age rather
// than Expires, which a browser reads against its own clock: the stilled demo's is not it.
func (s *Server) setCookie(w http.ResponseWriter, value string, expires int64) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: s.cfg.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(expires - s.store.Now().Unix()),
	})
}

func (s *Server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.cfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) client(r *http.Request) store.Client {
	return store.Client{IP: s.clientIP(r), UserAgent: r.UserAgent()}
}

// signedIn is the request with its user, when it carries a live session. A visit that moves the
// session's end on sets the cookie again.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) (*http.Request, bool, error) {
	value := cookie(r)
	if value == "" {
		return r, false, nil
	}
	u, v, err := s.store.Session(r.Context(), value, s.client(r))
	if errors.Is(err, store.ErrNoSession) {
		// Cleared here, so the next request is not another lookup that fails the same way.
		s.clearCookie(w)
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	if v.Refresh != 0 {
		s.setCookie(w, value, v.Refresh)
	}
	return s.with(w, r, caller{user: u, session: v.ID}), true, nil
}

// requireSession admits a request that carries a live session, and nothing else.
//
// Never a redirect: a 302 to an HTML page is the least useful thing a fetch can receive. The
// island reads the 401 and navigates itself.
func (s *Server) requireSession(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, ok, err := s.signedIn(w, r)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "Sign in first.")
			return
		}
		next(w, r)
	})
}

// requireAdmin admits a signed-in admin.
func (s *Server) requireAdmin(next http.HandlerFunc) http.Handler {
	return s.requireSession(func(w http.ResponseWriter, r *http.Request) {
		if !callerOf(r).user.Admin {
			refuse(w, http.StatusForbidden, CodeForbidden, "Only an admin sees to users.")
			return
		}
		next(w, r)
	})
}

// read admits a request with a live session or a working token of either scope.
func (s *Server) read(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, ok := s.v1Caller(w, r)
		if ok {
			next(w, r)
		}
	})
}

// write admits a request with a live session or a working token that may write.
func (s *Server) write(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, ok := s.v1Caller(w, r)
		if !ok {
			return
		}
		if callerOf(r).scope() != app.ScopeWrite {
			refuse(w, http.StatusForbidden, CodeForbidden, "This token can read, and this changes something. It takes a token that can read and write.")
			return
		}
		next(w, r)
	})
}

// v1Caller is who a request to /api/v1 is: a token's user, or a session's.
func (s *Server) v1Caller(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		r, ok, err := s.signedIn(w, r)
		if err != nil {
			s.fail(w, r, err)
			return r, false
		}
		if !ok {
			refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "Send an API token, as Authorization: Bearer statio_token_…, or sign in. Settings in the interface issues tokens.")
		}
		return r, ok
	}
	text, bearer := strings.CutPrefix(auth, "Bearer ")
	text = strings.TrimSpace(text)
	if bearer && store.IsKey(text) {
		refuse(w, http.StatusForbidden, CodeForbidden, "A key sends events to POST /api/v1/events and does nothing else. Reading and changing projects takes an API token.")
		return r, false
	}
	tok, ok, err := s.store.VerifyToken(r.Context(), text)
	if err != nil {
		s.fail(w, r, err)
		return r, false
	}
	if !bearer || !ok {
		if !s.refused(w, r, "token refused") {
			return r, false
		}
		refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "That token is not one this server issued, or it was revoked, or it has expired.")
		return r, false
	}
	u, err := s.store.User(r.Context(), tok.UserID)
	if err != nil {
		s.fail(w, r, err)
		return r, false
	}
	return s.with(w, r, caller{user: u, token: &tok}), true
}

// refused writes down a token, a key or a link refused at the door, with who it came from, for
// fail2ban to count, and spends a try of the address's: false when there were none left, and
// the 429 is written. See docs/deploy.md.
//
// One shape, so a filter is one expression: level WARN, a fixed message, and the address. Never
// what was sent: a token pasted wrong is most of a token.
func (s *Server) refused(w http.ResponseWriter, r *http.Request, what string) bool {
	ip := s.clientIP(r)
	s.log.Warn(what, "ip", ip)
	if !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many refused from here. Wait a minute.")
		return false
	}
	return true
}

// passwordRefused is the line a refused password leaves: the address it came from, and where it
// was tried. Never the name typed, which is now and then a password in the wrong field.
func (s *Server) passwordRefused(ip, via string) {
	s.log.Warn("password refused", "ip", ip, "via", via)
}

// issue signs a user in and sets the cookie, in place of any session the request came with.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, u store.User) error {
	if old := cookie(r); old != "" {
		if err := s.store.EndSession(r.Context(), old); err != nil {
			return err
		}
	}
	value, expires, err := s.store.StartSession(r.Context(), u.ID, s.client(r))
	if err != nil {
		return err
	}
	s.setCookie(w, value, expires)
	return nil
}

// login checks a name and a password, and issues a cookie.
//
// Three buckets, with three jobs: the global one bounds how fast anybody guesses at all, the
// per-address one stops one caller working through a list, and the per-name one stops many
// callers working through one user's.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	ip := s.clientIP(r)
	if !s.loginAll.allow("") || !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many sign-in attempts. Wait a minute.")
		return
	}
	if !s.loginName.allow(strings.ToLower(strings.TrimSpace(req.Name))) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many sign-in attempts for that name. Wait a minute.")
		return
	}
	u, err := s.store.Authenticate(r.Context(), req.Name, req.Password)
	if errors.Is(err, store.ErrRefused) {
		s.passwordRefused(ip, "sign-in")
		s.fail(w, r, err)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.issue(w, r, u); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("signed in", "user", u.ID, "ip", ip)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.store.EndSession(r.Context(), cookie(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	s.clearCookie(w)
	s.log.Info("signed out", "user", callerOf(r).user.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": app.Version,
		"user":    callerOf(r).user,
		"geoip":   s.cfg.GeoIP,
	})
}

// setZone is the zone the signed-in user reads the dashboard's times in, UTC or their browser's
// own, kept with them so that it follows them to another browser.
func (s *Server) setZone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Zone string `json:"zone"`
	}
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.SetZone(r.Context(), callerOf(r).user.ID, req.Zone)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// changePassword replaces the signed-in user's own password, the current one first: being signed
// in is not knowing it, and that is what keeps a borrowed browser from becoming a taken account.
// Every other session of theirs is signed out; this one stays.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	if !s.loginName.allow(u.Name) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many tries. Wait a minute.")
		return
	}
	if err := s.store.CheckPassword(r.Context(), u.ID, req.Current); errors.Is(err, store.ErrInvalid) {
		s.passwordRefused(s.clientIP(r), "current password")
		s.fail(w, r, err)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetPassword(r.Context(), u.ID, req.Password, cookie(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("password changed", "user", u.ID, "ip", s.clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}

// LinkPath is where a password link opens; its token is in the fragment, which no request
// carries. See docs/deploy.md.
func LinkPath(token string) string { return "/password#" + token }

func (s *Server) linkURL(token string) string { return s.base() + LinkPath(token) }

// linkRefused is a link that works no longer, or never did: a line, as a wrong password is,
// since a token is one, and the same budget spent.
func (s *Server) linkRefused(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if !s.refused(w, r, "link refused") {
		return
	}
	s.fail(w, r, err)
}

// checkLink tells the page what a link is for before somebody types a password into it. A POST,
// because the token belongs in a body.
func (s *Server) checkLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	l, err := s.store.Link(r.Context(), req.Token)
	if err != nil {
		s.linkRefused(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// useLink spends a link and signs its user in: a sign-in form straight after would ask somebody
// to prove what they just proved.
func (s *Server) useLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		// Name is read only when the link asks for one.
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	ip := s.clientIP(r)
	if !s.loginAll.allow("") || !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many attempts. Wait a minute.")
		return
	}
	u, err := s.store.UseLink(r.Context(), req.Token, req.Name, req.Password)
	if err != nil {
		s.linkRefused(w, r, err)
		return
	}
	if err := s.issue(w, r, u); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("password link used", "user", u.ID, "ip", ip)
	w.WriteHeader(http.StatusNoContent)
}

// listSessions is every browser the user is signed in on. The device is a guess, shown beside
// the user agent it was guessed from.
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	list, err := s.store.Sessions(r.Context(), c.user.ID, c.session)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := range list {
		list[i].Device = useragent.Describe(list[i].UserAgent)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

// endSession signs one of the user's sessions out, the current one included.
func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	id := r.PathValue("id")
	if err := s.store.EndSessionByID(r.Context(), c.user.ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	if id == c.session {
		// The cookie names a row that is gone: the page that follows is signed out already.
		s.clearCookie(w)
	}
	s.log.Info("session signed out", "user", c.user.ID, "session", id)
	w.WriteHeader(http.StatusNoContent)
}

// endOtherSessions signs out every session of the user's but this one.
func (s *Server) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	n, err := s.store.EndOtherSessions(r.Context(), u.ID, cookie(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("other sessions signed out", "user", u.ID, "count", n)
	w.WriteHeader(http.StatusNoContent)
}
