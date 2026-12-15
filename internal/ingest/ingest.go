// Package ingest reads an event as a site's server sent it and makes of it what docs/events.md
// says: the visitor, whether a bot, the referrer, the campaign, the country, the browser.
package ingest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"statio/internal/store"
	"statio/internal/useragent"
)

// Limits on what a site sends, from docs/events.md.
const (
	nameMax     = 512
	linkMax     = 2048
	tagMax      = 128
	urlMax      = 2048
	headerMax   = 1024
	campaignMax = 128
	languageMax = 35
	dataKeys    = 20
	dataKeyMax  = 64
	dataMax     = 256
)

// Codes an event is dropped with.
const (
	CodeUnknownType = "unknown_type"
	CodeInvalid     = "invalid"
)

// Countries is where an address is.
type Countries interface {
	Country(ip netip.Addr) string
}

// Result is what the answer to a site says of its event.
type Result struct {
	Accepted bool   `json:"accepted"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

// ErrNotObject is a body that is not a JSON object: the request refused, rather than the event
// dropped.
var ErrNotObject = errors.New("not a JSON object")

// Ingest records events.
type Ingest struct {
	store     *store.Store
	countries Countries
	log       *slog.Logger
	now       func() time.Time

	mu    sync.Mutex
	drops map[dropKey]*drops
}

// New records into st, with countries from countries, nil for none.
func New(st *store.Store, countries Countries, log *slog.Logger) *Ingest {
	return &Ingest{store: st, countries: countries, log: log, now: time.Now, drops: map[dropKey]*drops{}}
}

type dropKey struct{ project, code string }

type drops struct {
	count  int
	typ    string
	logged time.Time
}

// dropEvery is how often a project's dropped events are a line in the log, for each reason: a
// typo on a busy site would otherwise be a line for every page it serves.
const dropEvery = time.Minute

// dropped notes an event dropped, and writes the line when a minute has passed since the last.
func (in *Ingest) dropped(p store.Project, r Result, typ string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	k := dropKey{p.ID, r.Code}
	d := in.drops[k]
	if d == nil {
		d = &drops{}
		in.drops[k] = d
	}
	d.count++
	d.typ = typ
	if now := in.now(); now.Sub(d.logged) >= dropEvery {
		in.logDrops(k, d)
		d.logged = now
	}
}

func (in *Ingest) logDrops(k dropKey, d *drops) {
	attrs := []any{"project", k.project, "reason", k.code, "count", d.count}
	if k.code == CodeUnknownType {
		attrs = append(attrs, "type", d.typ)
	}
	in.log.Warn("events dropped", attrs...)
	d.count = 0
}

// Run writes the lines of drops still unsaid each minute, until ctx ends.
func (in *Ingest) Run(ctx context.Context) {
	tick := time.NewTicker(dropEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		in.mu.Lock()
		now := in.now()
		for k, d := range in.drops {
			switch {
			case d.count > 0 && now.Sub(d.logged) >= dropEvery:
				in.logDrops(k, d)
				d.logged = now
			case d.count == 0 && now.Sub(d.logged) >= dropEvery:
				delete(in.drops, k)
			}
		}
		in.mu.Unlock()
	}
}

// Accept reads one event for p from body and records it, or says why it was dropped. An error is
// the request's: ErrNotObject, or the store's.
func (in *Ingest) Accept(ctx context.Context, p store.Project, body []byte) (Result, error) {
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&fields); err != nil || fields == nil {
		return Result{}, ErrNotObject
	}
	e, typ, r := in.read(ctx, p, fields)
	if r.Code != "" {
		in.dropped(p, r, typ)
		return r, nil
	}
	if _, err := in.store.Record(ctx, p, e); err != nil {
		return Result{}, err
	}
	return Result{Accepted: true}, nil
}

// BulkMax is how many events one bulk request carries at most: a page of a history, enough that an
// import is a few hundred requests, few enough that one is answered in a second or two.
const BulkMax = 1000

// ErrNotArray is a bulk body that is not a JSON array, and ErrTooMany one of more than BulkMax:
// the request refused, rather than its events dropped.
var (
	ErrNotArray = errors.New("not a JSON array")
	ErrTooMany  = fmt.Errorf("more than %d events", BulkMax)
)

// Dropped is an event of a bulk request that was not counted: its place in the array, and why.
type Dropped struct {
	Index   int    `json:"index"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// BulkResult is what the answer to a bulk request says: how many were counted, and which were not.
type BulkResult struct {
	Accepted int       `json:"accepted"`
	Dropped  []Dropped `json:"dropped"`
}

// AcceptMany reads an array of events for p from body and records those it can in one
// transaction, which is what makes an import quick. An error is the request's: ErrNotArray,
// ErrTooMany, or the store's.
func (in *Ingest) AcceptMany(ctx context.Context, p store.Project, body []byte) (BulkResult, error) {
	var raws []json.RawMessage
	if err := json.Unmarshal(body, &raws); err != nil || raws == nil {
		return BulkResult{}, ErrNotArray
	}
	if len(raws) > BulkMax {
		return BulkResult{}, ErrTooMany
	}
	out := BulkResult{Dropped: []Dropped{}}
	events := make([]store.NewEvent, 0, len(raws))
	for i, raw := range raws {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			r := invalid("An event is a JSON object.")
			in.dropped(p, r, "")
			out.Dropped = append(out.Dropped, Dropped{Index: i, Code: r.Code, Message: r.Message})
			continue
		}
		e, typ, r := in.read(ctx, p, fields)
		if r.Code != "" {
			in.dropped(p, r, typ)
			out.Dropped = append(out.Dropped, Dropped{Index: i, Code: r.Code, Message: r.Message})
			continue
		}
		events = append(events, e)
	}
	if len(events) > 0 {
		if err := in.store.RecordMany(ctx, p, events); err != nil {
			return BulkResult{}, err
		}
	}
	out.Accepted = len(events)
	return out, nil
}

func invalid(format string, a ...any) Result {
	return Result{Code: CodeInvalid, Message: fmt.Sprintf(format, a...)}
}

// read is the event fields say, checked, or why it is dropped; typ is the type it named.
func (in *Ingest) read(ctx context.Context, p store.Project, fields map[string]json.RawMessage) (store.NewEvent, string, Result) {
	var e store.NewEvent
	typ, r := text(fields, "type", true, 64)
	if r.Code != "" {
		return e, typ, r
	}
	t, ok, err := in.store.TypeBySlug(ctx, p, typ)
	if err != nil {
		return e, typ, invalid("The event type could not be looked up.")
	}
	if !ok {
		return e, typ, Result{Code: CodeUnknownType, Message: fmt.Sprintf("This project has no event type %q.", typ)}
	}
	e.Type = t
	if e.Name, r = text(fields, "name", true, nameMax); r.Code != "" {
		return e, typ, r
	}
	if e.Link, r = text(fields, "link", false, linkMax); r.Code != "" {
		return e, typ, r
	}
	if e.Tag, r = text(fields, "tag", false, tagMax); r.Code != "" {
		return e, typ, r
	}
	visitor, data, r := visitorOf(fields)
	if r.Code != "" {
		return e, typ, r
	}
	if e.Visitor, ok = canonicalUUID(visitor); !ok {
		return e, typ, invalid("visitor is a UUID, as 0193b6e2-7c1a-7d3e-9f00-2b1c4d5e6f70.")
	}
	e.Data = data
	if e.At, r = in.at(p, fields); r.Code != "" {
		return e, typ, r
	}

	var req struct {
		IP      string             `json:"ip"`
		URL     string             `json:"url"`
		Headers map[string]headers `json:"headers"`
	}
	if raw, ok := fields["request"]; ok && !isNull(raw) {
		if err := json.Unmarshal(raw, &req); err != nil {
			return e, typ, invalid("request is an object of ip, url and headers, each a string but headers, whose values are strings or arrays of strings.")
		}
	}
	var page *url.URL
	if req.URL != "" {
		u, err := url.Parse(req.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(req.URL) > urlMax {
			return e, typ, invalid("request.url is an absolute http or https address of up to %d characters.", urlMax)
		}
		page = u
	}
	if req.IP != "" {
		addr, err := netip.ParseAddr(strings.TrimSpace(req.IP))
		if err != nil {
			return e, typ, invalid("request.ip is an IPv4 or IPv6 address.")
		}
		addr = addr.Unmap().WithZone("")
		e.IP = addr.String()
		if in.countries != nil {
			e.Country = in.countries.Country(addr)
		}
	}

	h := lower(req.Headers)
	ua := h.get("user-agent")
	if ua != "" {
		a := useragent.Parse(ua)
		e.UserAgent = store.UserAgent{Value: ua, Browser: a.Browser, OS: a.OS, Device: a.Device, Bot: a.Bot}
	}
	// Headers sent with no user agent at all are a script's: every browser sends one. With no
	// headers sent, nothing is known, and the visitor is whoever the site said.
	if (req.Headers != nil && ua == "") || e.UserAgent.Bot {
		e.Bot = true
		e.Visitor = BotVisitor(ua)
		// Every bot of a user agent is one visitor, whom no site's data is about.
		e.Data = nil
	}
	e.Language = language(h.get("accept-language"))
	e.Referrer, e.ReferrerHost = referrer(h.get("referer"), page)
	if page != nil {
		e.Campaign = campaign(page.Query())
		if e.Link != "" {
			if l, err := url.Parse(e.Link); err == nil && !l.IsAbs() {
				e.Link = page.ResolveReference(l).String()
			}
		}
	}
	return e, typ, Result{}
}

// futureSkew is how far ahead of this clock an event's at may be: a site's clock a little fast
// is a site's clock, and further is a mistake.
const futureSkew = time.Minute

// at is when an event happened, for a site's history sent later: Unix seconds, zero when the
// event says nothing, which is when it arrives.
func (in *Ingest) at(p store.Project, fields map[string]json.RawMessage) (time.Time, Result) {
	raw, ok := fields["at"]
	if !ok || isNull(raw) {
		return time.Time{}, Result{}
	}
	var sec float64
	if err := json.Unmarshal(raw, &sec); err != nil || sec <= 0 {
		return time.Time{}, invalid("at is when it happened, in Unix seconds.")
	}
	at := time.Unix(0, int64(sec*float64(time.Second))).UTC()
	now := in.store.Now()
	if at.After(now.Add(futureSkew)) {
		return time.Time{}, invalid("at is in the future.")
	}
	if cutoff := store.Cutoff(p.Retention, now); !cutoff.IsZero() && at.Before(cutoff) {
		return time.Time{}, invalid("at is older than this project keeps events.")
	}
	return at, Result{}
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

// visitorOf is the visitor field: a UUID, or an object of the UUID and what the site says of
// them, {"id": …, "data": {"type": "admin"}}. A key whose value is null or empty is taken away.
func visitorOf(fields map[string]json.RawMessage) (string, map[string]*string, Result) {
	raw := bytes.TrimSpace(fields["visitor"])
	if len(raw) == 0 || raw[0] != '{' {
		id, r := text(fields, "visitor", true, 36)
		return id, nil, r
	}
	var v struct {
		ID   json.RawMessage            `json:"id"`
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", nil, invalid("visitor is a UUID, or an object of id and data.")
	}
	f := map[string]json.RawMessage{}
	if v.ID != nil {
		f["visitor.id"] = v.ID
	}
	id, r := text(f, "visitor.id", true, 36)
	if r.Code != "" {
		return "", nil, r
	}
	if len(v.Data) > dataKeys {
		return "", nil, invalid("visitor.data is %d keys at most.", dataKeys)
	}
	var data map[string]*string
	for k, raw := range v.Data {
		if !store.DataKey(k) {
			return "", nil, invalid("A key of visitor.data is 1 to %d letters, digits, underscores and dashes, which %q is not.", dataKeyMax, k)
		}
		if data == nil {
			data = map[string]*string{}
		}
		if isNull(raw) {
			data[k] = nil
			continue
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", nil, invalid("visitor.data.%s is a string, or null to take it away.", k)
		}
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) > dataMax {
			return "", nil, invalid("visitor.data.%s is %d characters at most.", k, dataMax)
		}
		if s == "" {
			data[k] = nil
		} else {
			data[k] = &s
		}
	}
	return id, data, Result{}
}

// text is a string field, trimmed, of up to max characters; required when it has to be there.
func text(fields map[string]json.RawMessage, name string, required bool, max int) (string, Result) {
	raw, ok := fields[name]
	if !ok || isNull(raw) {
		if required {
			return "", invalid("%s is missing.", name)
		}
		return "", Result{}
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", invalid("%s is a string.", name)
	}
	v = strings.TrimSpace(v)
	switch {
	case v == "" && required:
		return "", invalid("%s is empty.", name)
	case utf8.RuneCountInString(v) > max:
		return "", invalid("%s is %d characters at most.", name, max)
	}
	return v, Result{}
}

// headers is a header's values: a string, as Node's req.headers has it, or an array of strings,
// as Go's r.Header has it.
type headers []string

func (h *headers) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*h = headers{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*h = many
	return nil
}

type headerMap map[string]headers

func lower(in map[string]headers) headerMap {
	out := headerMap{}
	for k, v := range in {
		k = strings.ToLower(k)
		out[k] = append(out[k], v...)
	}
	return out
}

// get is a header's first value, cut to what is kept.
func (h headerMap) get(name string) string {
	v := h[name]
	if len(v) == 0 {
		return ""
	}
	return cut(strings.TrimSpace(v[0]), headerMax)
}

// cut keeps at most n bytes of s, and never half a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// canonicalUUID is a UUID as 8-4-4-4-12 hex digits, lowercased, of any version.
func canonicalUUID(s string) (string, bool) {
	if len(s) != 36 {
		return "", false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return "", false
			}
		}
	}
	return strings.ToLower(s), true
}

// BotVisitor is a bot's visitor: a UUID made from the SHA-256 of its user agent, version 8, the
// version for ids made some way of one's own.
func BotVisitor(ua string) string {
	sum := sha256.Sum256([]byte(ua))
	b := sum[:16]
	b[6] = b[6]&0x0f | 0x80
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// language is the first tag of Accept-Language.
func language(v string) string {
	first, _, _ := strings.Cut(v, ",")
	first, _, _ = strings.Cut(first, ";")
	first = strings.TrimSpace(first)
	if first == "*" || len(first) > languageMax {
		return ""
	}
	return first
}

// referrer is a page on another site, kept as its scheme, host and path, and its host: a query or
// a fragment is where a page puts what is nobody else's business. Without the page's own address,
// any is another site's.
func referrer(v string, page *url.URL) (string, string) {
	if v == "" {
		return "", ""
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", ""
	}
	host := strings.ToLower(u.Hostname())
	if page != nil && strings.EqualFold(page.Hostname(), host) {
		return "", ""
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return cut(strings.ToLower(u.Scheme)+"://"+strings.ToLower(u.Host)+path, headerMax), host
}

// campaign is the utm_* parameters of the page's address; ref is the source when utm_source is
// not there.
func campaign(q url.Values) store.Campaign {
	get := func(k string) string { return cut(strings.TrimSpace(q.Get(k)), campaignMax) }
	c := store.Campaign{
		Source: get("utm_source"), Medium: get("utm_medium"), Name: get("utm_campaign"),
		Term: get("utm_term"), Content: get("utm_content"),
	}
	if c.Source == "" {
		c.Source = get("ref")
	}
	return c
}
