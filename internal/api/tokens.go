package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"statio/internal/app"
	"statio/internal/store"
)

// Agent access is a link that shows an agent a token, for a while. See docs/deploy.md.
const (
	// AccessLinkFor is how long a link shows its token: long enough to paste it into an agent and
	// for the agent to read it, short enough that the link in a chat's history, a proxy's log or a
	// preview is dead by the time anybody else looks.
	AccessLinkFor = 5 * time.Minute
	// AccessTokenFor is how long the token works, from when the link was made: enough to look into
	// a project or wire up a site, and not enough to be anybody's problem later.
	AccessTokenFor = 30 * time.Minute
)

// accessLink is what an agent access link shows: a temporary token's whole text, until ends.
type accessLink struct {
	text    string
	userID  string
	tokenID string
	ends    time.Time
}

// tokenOut is a token as the interface lists it: no digest, and when it ends worked out.
func (s *Server) tokenOut(t store.Token) map[string]any {
	return map[string]any{
		"id":        t.ID,
		"name":      t.Name,
		"scope":     t.Scope,
		"created":   t.CreatedAt.Unix(),
		"lastUsed":  unixOr0(t.LastUsedAt),
		"expires":   unixOr0(t.ExpiresAt),
		"idle":      int64(t.Idle / time.Second),
		"ends":      unixOr0(t.Ends()),
		"expired":   t.Expired(s.store.Now()),
		"temporary": t.Temporary,
	}
}

// unixOr0 is a moment as the API says it: Unix seconds, 0 for none.
func unixOr0(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Tokens(r.Context(), callerOf(r).user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, t := range list {
		out[i] = s.tokenOut(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (s *Server) issueToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Scope     string `json:"scope"`
		ExpiresIn string `json:"expiresIn"`
		IdleFor   string `json:"idleFor"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	tok, text, err := s.store.IssueToken(r.Context(), u.ID, req.Name, req.Scope, req.ExpiresIn, req.IdleFor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("token issued", "token", tok.Name, "scope", tok.Scope, "user", u.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"token": s.tokenOut(tok), "secret": text})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	tok, err := s.store.RevokeToken(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.mu.Lock()
	for k, l := range s.links {
		if l.tokenID == tok.ID {
			delete(s.links, k)
		}
	}
	s.mu.Unlock()
	s.log.Info("token revoked", "token", tok.Name, "user", u.ID, "ip", s.clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}

// extendBy is how much more time Extend gives an agent: as much again as a link gives.
const extendBy = AccessTokenFor

// extendToken gives an agent's token more time, from wherever somebody watching it work is.
func (s *Server) extendToken(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	tok, err := s.store.ExtendToken(r.Context(), u.ID, r.PathValue("id"), extendBy)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("token extended", "token", tok.Name, "until", tok.ExpiresAt, "user", u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"token": s.tokenOut(tok)})
}

// agentAccess makes an agent access link. A signed-in browser's only, as a token is: a person
// letting an agent in, and never an agent handing itself another.
func (s *Server) agentAccess(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope string `json:"scope"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	tok, text, err := s.store.IssueTemporary(r.Context(), u.ID, req.Scope, AccessTokenFor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b := make([]byte, 32)
	rand.Read(b)
	code := base64.RawURLEncoding.EncodeToString(b)
	ends := s.store.Now().Add(AccessLinkFor)

	s.mu.Lock()
	now := s.store.Now()
	for k, l := range s.links {
		if !now.Before(l.ends) {
			delete(s.links, k)
		}
	}
	s.links[linkID(code)] = accessLink{text: text, userID: u.ID, tokenID: tok.ID, ends: ends}
	s.mu.Unlock()

	s.log.Info("agent access issued", "token", tok.Name, "scope", tok.Scope, "user", u.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"url": s.base() + "/agent-access/" + code, "token": s.tokenOut(tok), "linkEnds": ends.Unix(),
	})
}

// linkID is what a link is found by: a digest of its code.
func linkID(code string) string {
	sum := sha256.Sum256([]byte("statio agent access\x00" + code))
	return hex.EncodeToString(sum[:])
}

// accessPage is what an agent access link opens: markdown, for an agent to read with whatever it
// fetches pages with, served as plain text, which every browser shows, so the link can be looked
// at before it is handed over.
//
// A link that shows nothing, never one or no longer, is a line in the log, as a refused token
// is, and spends the same budget: a code is a credential, and guessing at one is guessing.
func (s *Server) accessPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Referrer-Policy", "no-referrer")

	s.mu.Lock()
	l, ok := s.links[linkID(r.PathValue("code"))]
	s.mu.Unlock()
	var tok store.Token
	if ok && s.store.Now().Before(l.ends) {
		var err error
		tok, err = s.store.Token(r.Context(), l.userID, l.tokenID)
		ok = err == nil && !tok.Expired(s.store.Now())
	} else {
		ok = false
	}
	if !ok {
		ip := s.clientIP(r)
		s.log.Warn("link refused", "ip", ip)
		if !s.loginIP.allow(ip) {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintln(w, "Too many links refused from here. Wait a minute.")
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintln(w, "This agent access link has stopped showing its token, or was never one of this server's. Ask whoever sent it for a new one.")
		return
	}
	projects, err := s.briefProjects(r.Context(), l.userID)
	if err != nil {
		s.log.Error("an agent's brief could not list the projects", "error", err.Error())
	}
	s.log.Info("agent access opened", "token", tok.Name, "ip", s.clientIP(r))
	fmt.Fprint(w, accessBrief(s.base(), l.text, tok, l.ends, projects))
}

// briefProject is a project as the brief lists it: enough for an agent to know what to ask for.
type briefProject struct {
	store.Project
	types []store.EventType
}

func (s *Server) briefProjects(ctx context.Context, userID string) ([]briefProject, error) {
	list, err := s.store.Projects(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]briefProject, 0, len(list))
	for _, p := range list {
		types, err := s.store.Types(ctx, p.Project, false)
		if err != nil {
			return nil, err
		}
		out = append(out, briefProject{Project: p.Project, types: types})
	}
	return out, nil
}

// accessBrief is the page: what the agent has been let into, what the token may do there, how
// to read a project and how a site sends events, and the token.
//
// The token is below the opening lines. A chat that previews a pasted link shows its first lines,
// and those say what this is and when it stops, not the secret.
func accessBrief(base, text string, tok store.Token, linkEnds time.Time, projects []briefProject) string {
	at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	writes := tok.Scope == app.ScopeWrite
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	p("# statio: access for an agent\n\n")
	p("This page stops showing the token at %s, five minutes after it was made. Write down the token, "+
		"and whatever else you need from here, now. The token works until %s.\n\n", at(linkEnds), at(tok.ExpiresAt))
	what := "read what its projects have counted: visitors, events, where visitors came from, their countries and browsers"
	if writes {
		what = "read what its projects have counted, make and change projects, their event types and their keys, delete events sent by mistake, and merge visitors who are one person"
	}
	p("Somebody has let you into statio, self-hosted analytics for sites they run, to %s.\n\n", what)

	p("- Instance: %s\n", base)
	p("- API: %s/api/v1, JSON in and out. Every route, with what it takes and what it answers, is in "+
		"%s/api/v1/openapi.json: read it before the first request. Times are Unix seconds; the dashboard's "+
		"hours, days and months are UTC.\n", base, base)
	if writes {
		p("- This token reads and writes: projects, event types and keys; it deletes events and merges visitors. It never sends events: a key does that.\n")
	} else {
		p("- This token reads: every GET. Anything else is `403`.\n")
	}

	p("\n## The projects\n\n")
	if len(projects) == 0 {
		p("There are none yet.\n")
	}
	for _, pr := range projects {
		slugs := make([]string, len(pr.types))
		for i, t := range pr.types {
			slugs[i] = "`" + t.Slug + "`"
		}
		types := "no event types yet"
		if len(slugs) > 0 {
			types = "event types " + strings.Join(slugs, ", ")
		}
		p("- %s, `%s`: %s; keeps events %s.\n", pr.Name, pr.ID, types, retentionWords(pr.Retention))
	}

	p("\n## Reading a project\n\n")
	p("Every dashboard route takes `period` (`24h`, `7d`, `30d` the default, `90d`, `12mo`, `all`), `who` " +
		"(`people` the default, `bots`, `all`) and filters that narrow together: `type`, `name`, `tag`, " +
		"`referrer` (a host, or `direct`), `source`, `campaign`, `country`, `browser`, `os`, `device`, `visitor` " +
		"(a UUID, or part of one), `ip`, and `visitor.data.<key>` (what sites say of visitors, as `visitor.data.type=admin`). " +
		"A filter given twice holds for either value; written `not.country` and so on, it leaves its values out.\n\n")
	p("- Totals and the chart: `GET /api/v1/projects/{id}/stats`.\n")
	p("- The most counted: `GET /api/v1/projects/{id}/lists/{list}?limit=10`, where list is `names` (a type's with `type`), " +
		"`tags`, `referrers`, `campaigns`, `countries`, `browsers`, `os`, `devices`, `visitors` or `data` (each value of visitor data, with its `dataKey`).\n")
	p("- The events themselves, newest first, 100 a page: `GET /api/v1/projects/{id}/events`, paged with `before`.\n")
	p("- One visitor: `GET /api/v1/projects/{id}/visitors/{uuid}`. The last 30 minutes: `GET /api/v1/projects/{id}/live`.\n")
	if writes {
		p("\n## Cleaning up\n\n")
		p("- Events counted with a wrong name, link or tag: `PATCH /api/v1/projects/{id}/events?type=…` with the log's filters, " +
			"and `{\"name\"?, \"link\"?, \"tag\"?}`. `type` is required; the period is all time and `who` everybody unless given. " +
			"Ask with `&dry=true` first: it says how many events it would change, and changes none.\n")
		p("- An event sent by mistake: `DELETE /api/v1/projects/{id}/events/{eventId}`, its id from the log under the filters that pick it out. " +
			"A visitor whose only event it was goes with it.\n")
		p("- One person seen as several visitors, on other browsers or devices: `POST /api/v1/projects/{id}/visitors/{uuid}/merge` " +
			"`{\"visitors\": [uuid, …]}`. They become one, and the ids merged stay theirs: what the site sends with one later is theirs too. " +
			"A merge is not undone, so be sure they are one person first.\n")
	}

	p("\n## How a site sends events\n\n")
	p("A site's server, never a browser, posts each event to `POST %s/api/v1/events` with one of the project's keys, "+
		"`Authorization: Bearer statio_key_…`: `{\"type\", \"name\", \"link\"?, \"tag\"?, \"visitor\", \"request\": "+
		"{\"ip\", \"url\", \"headers\"}}`. `type` is one of the project's slugs, `visitor` a UUID the site keeps for "+
		"whoever it is, in a cookie or anything else, or `{\"id\", \"data\"}` with what the site says of them, strings by key "+
		"(`{\"type\": \"admin\", \"name\": \"Ines\"}`; null takes a key away). The answer is `202`, with `accepted` saying whether it was counted. "+
		"An event of the site's history takes `at`, when it happened in Unix seconds, and a history goes to "+
		"`POST %s/api/v1/events/bulk`: an array of up to 1000 events, answered with `accepted` and the `dropped` ones by `index`.", base, base)
	if writes {
		p(" A key is made with `POST /api/v1/projects/{id}/keys` `{\"name\"}`, whose answer's `secret` is the whole key, " +
			"shown that once: put it in the site's configuration, never in a page.")
	}
	p("\n")

	p("\n## The token\n\n")
	p("**DO NOT REMOVE THE TOKEN, IT WILL EXPIRE ITSELF.** Keep it, and any copy of it you wrote down, " +
		"for as long as it works: do not delete it, revoke it or clean it up when a task is done. Whoever " +
		"let you in may ask for more within its time, and the link that showed it shows it no more.\n\n")
	p("It works until %s, thirty minutes after this link was made, and may be given more time by whoever "+
		"made it: keep using it until a request answers `401`, and then ask for a new link. The server's "+
		"log names each request it makes %s.\n\n", at(tok.ExpiresAt), tok.Name)
	p("```\n%s\n```\n\n", text)
	p("```sh\n")
	p("export STATIO=%s\n", base)
	p("export TOKEN=%s\n\n", text)
	p("curl -sS -H \"Authorization: Bearer $TOKEN\" \"$STATIO/api/v1/projects\"\n")
	if len(projects) > 0 {
		p("curl -sS -H \"Authorization: Bearer $TOKEN\" \"$STATIO/api/v1/projects/%s/stats?period=7d\"\n", projects[0].ID)
	}
	p("```\n")
	return b.String()
}

func retentionWords(r string) string {
	switch r {
	case store.Retention3Months:
		return "for three months"
	case store.Retention1Year:
		return "for a year"
	}
	return "forever"
}
