package api

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"statio/internal/rdap"
	"statio/internal/store"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// filterValues is a filter's values in a query, given once or more, each trimmed and once.
func filterValues(q url.Values, key string, norm func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range q[key] {
		v = strings.TrimSpace(v)
		if norm != nil {
			v = norm(v)
		}
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// filterOf reads the dashboard's filters from a query, or writes why not. A filter may be given
// more than once, and holds for any of its values; not.country and the like leave its values out.
func filterOf(w http.ResponseWriter, q url.Values) (store.Filter, bool) {
	f := store.Filter{Who: q.Get("who")}
	var ok bool
	if f.Values, ok = valuesOf(w, q, ""); !ok {
		return f, false
	}
	if f.Not, ok = valuesOf(w, q, "not."); !ok {
		return f, false
	}
	for _, t := range strings.Split(q.Get("types"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			f.Types = append(f.Types, t)
		}
	}
	if len(f.Types) > 100 {
		refuse(w, http.StatusBadRequest, CodeInvalid, "A filter is 100 values at most.")
		return f, false
	}
	f.Match = strings.TrimSpace(q.Get("match"))
	if len([]rune(f.Match)) > 100 {
		refuse(w, http.StatusBadRequest, CodeInvalid, "match is 100 characters at most.")
		return f, false
	}
	switch f.Who {
	case "", store.WhoPeople, store.WhoBots, store.WhoAll:
	default:
		refuse(w, http.StatusBadRequest, CodeInvalid, "who is people, bots or all.")
		return f, false
	}
	return f, true
}

// valuesOf reads the filters named with prefix from a query, "" or "not.", or writes why not.
func valuesOf(w http.ResponseWriter, q url.Values, prefix string) (store.Values, bool) {
	get := func(key string, norm func(string) string) []string {
		return filterValues(q, prefix+key, norm)
	}
	v := store.Values{
		Type:     get("type", nil),
		Name:     get("name", nil),
		Tag:      get("tag", nil),
		Referrer: get("referrer", strings.ToLower),
		Source:   get("source", nil),
		Campaign: get("campaign", nil),
		Country: get("country", func(v string) string {
			if strings.EqualFold(v, store.Unknown) {
				return store.Unknown
			}
			return strings.ToUpper(v)
		}),
		Browser: get("browser", nil),
		OS:      get("os", nil),
		Device:  get("device", nil),
		Visitor: get("visitor", strings.ToLower),
		IP:      get("ip", nil),
	}
	for k := range q {
		if key, ok := strings.CutPrefix(k, prefix+"visitor.data."); ok {
			if v.Data == nil {
				v.Data = map[string][]string{}
			}
			v.Data[key] = get("visitor.data."+key, nil)
		}
	}
	if len(v.Data) > 20 {
		refuse(w, http.StatusBadRequest, CodeInvalid, "visitor.data is 20 keys at most.")
		return v, false
	}
	for _, values := range v.Data {
		if len(values) > 100 {
			refuse(w, http.StatusBadRequest, CodeInvalid, "A filter is 100 values at most.")
			return v, false
		}
	}
	for _, values := range [][]string{v.Type, v.Name, v.Tag, v.Referrer, v.Source, v.Campaign, v.Country, v.Browser, v.OS, v.Device, v.Visitor, v.IP} {
		if len(values) > 100 {
			refuse(w, http.StatusBadRequest, CodeInvalid, "A filter is 100 values at most.")
			return v, false
		}
	}
	// A value no event can have, as country:Germany, finds none rather than being refused: what
	// was typed shows no data. An address is written as events keep it, so ::ffff:1.2.3.4 finds
	// 1.2.3.4.
	for i, ip := range v.IP {
		if addr, err := netip.ParseAddr(ip); err == nil {
			v.IP[i] = addr.Unmap().WithZone("").String()
		}
	}
	return v, true
}

// dashboard is the project, period and filters a dashboard request names, or a refusal written.
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) (store.Project, store.Range, store.Filter, bool) {
	p, ok := s.project(w, r)
	if !ok {
		return p, store.Range{}, store.Filter{}, false
	}
	q := r.URL.Query()
	f, ok := filterOf(w, q)
	if !ok {
		return p, store.Range{}, f, false
	}
	rng, err := s.store.Period(r.Context(), p, q.Get("period"))
	if err != nil {
		s.fail(w, r, err)
		return p, rng, f, false
	}
	return p, rng, f, true
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	p, rng, f, ok := s.dashboard(w, r)
	if !ok {
		return
	}
	types, err := s.store.Types(r.Context(), p, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.store.Stats(r.Context(), p, types, rng, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	p, rng, f, ok := s.dashboard(w, r)
	if !ok {
		return
	}
	limit := 10
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 10 || n > 1000 {
			refuse(w, http.StatusBadRequest, CodeInvalid, "limit is 10 to 1000.")
			return
		}
		limit = n
	}
	rows, total, err := s.store.List(r.Context(), p, rng, f, r.PathValue("list"), limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

// eventID reads an event id from a query parameter, nil when there is none.
func (s *Server) eventID(w http.ResponseWriter, r *http.Request, name string) ([]byte, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, true
	}
	id, err := store.EventID(v)
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return id, true
}

// networksOf is who holds each address, as far as it is known now; the lookups for the rest
// finish behind the answer, for the next load.
func (s *Server) networksOf(r *http.Request, ips []string) map[string]rdap.Network {
	if s.networks == nil || len(ips) == 0 {
		return nil
	}
	return s.networks.Known(r.Context(), ips)
}

func (s *Server) withNetworks(r *http.Request, events []store.LogEvent) {
	ips := make([]string, 0, len(events))
	for _, e := range events {
		if e.IP != "" {
			ips = append(ips, e.IP)
		}
	}
	known := s.networksOf(r, ips)
	for i := range events {
		if n, ok := known[events[i].IP]; ok && !n.Failed {
			events[i].Network = map[string]string{"owner": n.Owner, "country": n.Country}
		}
	}
}

func (s *Server) eventLog(w http.ResponseWriter, r *http.Request) {
	p, rng, f, ok := s.dashboard(w, r)
	if !ok {
		return
	}
	before, ok := s.eventID(w, r, "before")
	if !ok {
		return
	}
	after, ok := s.eventID(w, r, "after")
	if !ok {
		return
	}
	page, err := s.store.Log(r.Context(), p, rng, f, before, after)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.withNetworks(r, page.Events)
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) visitor(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("visitor"))
	if !uuidPattern.MatchString(id) {
		refuse(w, http.StatusBadRequest, CodeInvalid, "A visitor is a UUID.")
		return
	}
	s.visitorCard(w, r, p, id)
}

// mergeVisitors makes the visitors named one with the visitor of the path, and answers with
// their card.
func (s *Server) mergeVisitors(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Visitors []string `json:"visitors"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("visitor"))
	others := make([]string, len(req.Visitors))
	for i, v := range req.Visitors {
		others[i] = strings.ToLower(v)
	}
	for _, v := range append([]string{id}, others...) {
		if !uuidPattern.MatchString(v) {
			refuse(w, http.StatusBadRequest, CodeInvalid, "A visitor is a UUID.")
			return
		}
	}
	if err := s.store.MergeVisitors(r.Context(), p, id, others); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("visitors merged", "user", callerOf(r).user.ID, "project", p.ID, "into", id, "count", len(others))
	s.visitorCard(w, r, p, id)
}

// visitorCard answers with a visitor's card, with who holds each of their addresses as far as it
// is known now.
func (s *Server) visitorCard(w http.ResponseWriter, r *http.Request, p store.Project, id string) {
	v, err := s.store.Visitor(r.Context(), p, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ips := make([]string, len(v.Addresses))
	for i, a := range v.Addresses {
		ips[i] = a.IP
	}
	known := s.networksOf(r, ips)
	for i := range v.Addresses {
		if n, ok := known[v.Addresses[i].IP]; ok && !n.Failed {
			v.Addresses[i].Network = map[string]string{"owner": n.Owner, "name": n.Name, "range": n.Range, "country": n.Country}
		}
	}
	writeJSON(w, http.StatusOK, v)
}

// deleteEvent deletes one event, one sent by mistake.
func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	id, err := store.EventID(r.PathValue("event"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.DeleteEvent(r.Context(), p, id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("event deleted", "user", callerOf(r).user.ID, "project", p.ID, "event", r.PathValue("event"))
	w.WriteHeader(http.StatusNoContent)
}

// changeEvents sets the name, link or tag of the events the log's filters pick, a site's mistake
// put right, and says how many there were; with dry=true it only counts them. type is required,
// so no query changes a whole project, and the period is all of it and who is everybody unless
// given: a change that quietly left the older events or the bots' behind would not be one.
func (s *Server) changeEvents(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name *string `json:"name"`
		Link *string `json:"link"`
		Tag  *string `json:"tag"`
	}
	if !decode(w, r, &req) {
		return
	}
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	for key, all := range map[string]string{"period": "all", "who": store.WhoAll} {
		if q.Get(key) == "" {
			q.Set(key, all)
		}
	}
	f, ok := filterOf(w, q)
	if !ok {
		return
	}
	if len(f.Values.Type) == 0 {
		refuse(w, http.StatusBadRequest, CodeInvalid, "A change names the type of the events it changes, as type=play.")
		return
	}
	c := store.EventChange{Name: trimmed(req.Name), Link: trimmed(req.Link), Tag: trimmed(req.Tag)}
	switch {
	case c.Name == nil && c.Link == nil && c.Tag == nil:
		refuse(w, http.StatusBadRequest, CodeInvalid, "A change sets name, link or tag.")
		return
	case c.Name != nil && (*c.Name == "" || utf8.RuneCountInString(*c.Name) > 512):
		refuse(w, http.StatusBadRequest, CodeInvalid, "name is 1 to 512 characters.")
		return
	case c.Tag != nil && utf8.RuneCountInString(*c.Tag) > 128:
		refuse(w, http.StatusBadRequest, CodeInvalid, "tag is 128 characters at most, or \"\" to take it away.")
		return
	case c.Link != nil && *c.Link != "" && !absoluteLink(*c.Link):
		refuse(w, http.StatusBadRequest, CodeInvalid, "link is a whole http or https address of 2048 characters at most, or \"\" to take it away.")
		return
	}
	rng, err := s.store.Period(r.Context(), p, q.Get("period"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dry := q.Get("dry") == "true"
	n, err := s.store.ChangeEvents(r.Context(), p, rng, f, c, dry)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !dry {
		s.log.Info("events changed", "user", callerOf(r).user.ID, "project", p.ID, "count", n)
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": n, "dry": dry})
}

// trimmed is v without the spaces around it, nil kept nil.
func trimmed(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	return &t
}

// absoluteLink is whether v is a whole http or https address, as an event's link is kept.
func absoluteLink(v string) bool {
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && utf8.RuneCountInString(v) <= 2048
}

func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	p, ok := s.project(w, r)
	if !ok {
		return
	}
	f, ok := filterOf(w, r.URL.Query())
	if !ok {
		return
	}
	after, ok := s.eventID(w, r, "after")
	if !ok {
		return
	}
	out, err := s.store.Live(r.Context(), p, f, after)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.withNetworks(r, out.Events)
	writeJSON(w, http.StatusOK, out)
}
