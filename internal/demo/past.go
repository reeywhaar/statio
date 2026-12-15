package demo

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"time"

	"statio/internal/ingest"
	"statio/internal/store"
)

// visitor is an invented person, kept so they can come back.
type visitor struct {
	id       string
	agent    store.UserAgent
	block    *block
	ip       string
	language string
	last     time.Time
	// data is what the site says of them once they have an account: one in twenty-five does.
	data map[string]*string
}

// members are the names the demo's account holders go by.
var members = []string{"Ines", "Tomas", "Mara", "Jonas", "Lea", "Ravi", "Noor", "Elif", "Kenji", "Sofia", "Oskar", "Ana"}

// dataOf is what the site says of a visitor with an account, from their id rather than the
// random source, so the past stays the same with or without it: a name and that they are a
// member, and for one of them, that they are an admin.
func dataOf(id string) map[string]*string {
	h := fnv.New32a()
	h.Write([]byte(id))
	n := h.Sum32()
	if n%25 != 0 {
		return nil
	}
	name, kind := members[(n/25)%uint32(len(members))], "member"
	if (n/25)%37 == 0 {
		kind = "admin"
	}
	return map[string]*string{"name": &name, "type": &kind}
}

// source is where a visit came from: a page elsewhere, a campaign, and the page it lands on.
type source struct {
	referrer string
	campaign store.Campaign
	landing  *page
}

// spike is a post going round on a link aggregator.
type spike struct {
	at   time.Time
	page page
	peak float64 // visits in its first hour
}

// pastOf is one site's past while it is invented.
type pastOf struct {
	r      *rand.Rand
	site   *site
	origin string
	start  time.Time
	end    time.Time
	pool   []*visitor
	out    []store.NewEvent
}

// past invents what a site's server sent in the days before end, ordered by time, with each
// event's type named by its slug alone. origin is where its links point. The same seed, site, end
// and days give the same events.
func past(seed uint64, s *site, origin string, end time.Time, days int) []store.NewEvent {
	h := fnv.New64a()
	h.Write([]byte(s.project))
	g := &pastOf{
		r:      rand.New(rand.NewPCG(seed, h.Sum64())),
		site:   s,
		origin: strings.TrimSuffix(origin, "/"),
		start:  end.Add(-time.Duration(days) * 24 * time.Hour),
		end:    end,
	}
	spikes := g.spikes(days)
	for hour := g.start.Truncate(time.Hour); hour.Before(end); hour = hour.Add(time.Hour) {
		g.hour(hour, spikes)
	}
	out := slices.DeleteFunc(g.out, func(e store.NewEvent) bool { return e.At.Before(g.start) || !e.At.Before(end) })
	slices.SortStableFunc(out, func(a, b store.NewEvent) int { return a.At.Compare(b.At) })
	return out
}

// spikes are a post going round about once a month, never in the last half day, so a spike is a
// rise and its fall.
func (g *pastOf) spikes(days int) []spike {
	var out []spike
	for range max(1, days/30) {
		span := g.end.Sub(g.start) - 12*time.Hour
		if span <= 0 {
			break
		}
		at := g.start.Add(time.Duration(g.r.Int64N(int64(span)))).Truncate(time.Hour)
		out = append(out, spike{at: at, page: g.post(), peak: 25 + 20*g.r.Float64()})
	}
	return out
}

// rhythm is how busy an hour is against the busiest: evenings in Europe more than nights, weekdays
// more than weekends, and a site a little busier at the end of the past than at its start.
func (g *pastOf) rhythm(hour time.Time) float64 {
	h := float64(hour.Hour())
	day := 0.3 + 0.7*(1+math.Cos(2*math.Pi*(h-19)/24))/2
	week := 1.0
	switch hour.Weekday() {
	case time.Saturday:
		week = 0.68
	case time.Sunday:
		week = 0.75
	case time.Friday:
		week = 0.9
	}
	grown := float64(hour.Sub(g.start)) / float64(g.end.Sub(g.start))
	return day * week * (0.8 + 0.2*grown)
}

func (g *pastOf) hour(hour time.Time, spikes []spike) {
	for range poisson(g.r, g.site.rate*g.rhythm(hour)) {
		g.visit(g.within(hour), g.ordinary())
	}
	for _, s := range spikes {
		if since := hour.Sub(s.at); since >= 0 && since < 36*time.Hour {
			for range poisson(g.r, s.peak*math.Exp(-since.Hours()/5)) {
				p := s.page
				g.visit(g.within(hour), source{referrer: aggregator, landing: &p})
			}
		}
	}
	// The newsletter goes out on Thursday mornings, and is read for a day or two.
	sent := thursdayBefore(hour)
	if since := hour.Sub(sent); since < 48*time.Hour {
		letter := store.Campaign{Source: "newsletter", Medium: "email", Name: "letter-" + sent.Format("2006-01-02")}
		for range poisson(g.r, g.site.letter*math.Exp(-since.Hours()/4)) {
			p := g.newest()
			g.visit(g.within(hour), source{campaign: letter, landing: &p})
		}
	}
	g.crawl(hour)
}

// thursdayBefore is the last Thursday, 09:00 UTC, at or before t.
func thursdayBefore(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 9, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Thursday || d.After(t) {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// within is a moment in the hour, to the millisecond, so events sort as they happened.
func (g *pastOf) within(hour time.Time) time.Time {
	return hour.Add(time.Duration(g.r.Int64N(int64(time.Hour/time.Millisecond))) * time.Millisecond)
}

// ordinary is where a visit on an ordinary hour comes from.
func (g *pastOf) ordinary() source {
	switch x := g.r.Float64(); {
	case x < 0.36:
		if g.r.Float64() < 0.7 {
			return source{landing: &g.site.pages[0]}
		}
		return source{}
	case x < 0.66:
		p := g.post()
		return source{referrer: pick(g.r, search), landing: &p}
	case x < 0.82:
		p := g.post()
		return source{referrer: pick(g.r, social), landing: &p}
	case x < 0.92:
		return source{referrer: pick(g.r, elsewhere)}
	default:
		p := g.post()
		return source{
			referrer: "https://mastodon.social/",
			campaign: store.Campaign{Source: "mastodon", Medium: "social", Name: "winter"},
			landing:  &p,
		}
	}
}

func pick[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

func (g *pastOf) post() page {
	var posts []page
	for _, p := range g.site.pages {
		if p.post() {
			posts = append(posts, p)
		}
	}
	return pick(g.r, posts)
}

// newest is the post a newsletter links to: the last in the site's list.
func (g *pastOf) newest() page {
	for _, p := range slices.Backward(g.site.pages) {
		if p.post() {
			return p
		}
	}
	return g.site.pages[0]
}

// visit is a visitor reading a page or a few, from src, maybe liking a post or playing a track.
func (g *pastOf) visit(at time.Time, src source) {
	v := g.visitor(at)
	p := g.site.pages[g.r.IntN(len(g.site.pages))]
	if src.landing != nil {
		p = *src.landing
	}
	pages := 1
	for pages < 6 && g.r.Float64() < 0.45 {
		pages++
	}
	t := at
	for i := range pages {
		e := g.event(v, "pageview", p.path, p.path, p.tag, t)
		if i == 0 {
			e.Referrer, e.ReferrerHost = referrer(src.referrer)
			e.Campaign = src.campaign
		}
		g.out = append(g.out, e)
		if p.post() && g.hasType("like") && g.r.Float64() < 0.07 {
			g.out = append(g.out, g.event(v, "like", p.path, p.path, "post", t.Add(g.seconds(5, 90))))
		}
		if p.music() {
			played := t
			for _, tr := range g.site.tracks {
				if g.r.Float64() < 0.4 {
					played = played.Add(g.seconds(3, 200))
					g.out = append(g.out, g.event(v, "play", tr.title, "/music", tr.album, played))
				}
			}
		}
		t = t.Add(g.seconds(15, 240))
		p = g.site.pages[g.r.IntN(len(g.site.pages))]
	}
	v.last = t
}

func (g *pastOf) seconds(from, to int) time.Duration {
	return time.Duration(from*1000+g.r.IntN((to-from)*1000)) * time.Millisecond
}

func (g *pastOf) hasType(slug string) bool {
	return slices.ContainsFunc(g.site.types, func(t [2]string) bool { return t[0] == slug })
}

// visitor is somebody who came before, about a third of the time, or somebody new.
func (g *pastOf) visitor(at time.Time) *visitor {
	if n := len(g.pool); n > 0 && g.r.Float64() < 0.33 {
		// The recent ones the likeliest: a reader comes back within days more than months.
		back := min(n, 1500)
		v := g.pool[n-1-int(float64(back)*math.Pow(g.r.Float64(), 2))]
		if v.last.Before(at) {
			// A phone moves between networks of its country now and then.
			if g.r.Float64() < 0.15 {
				v.ip = v.block.host(g.r).String()
			}
			return v
		}
	}
	b := pickBlock(g.r)
	lang := languages[b.country]
	if g.r.Float64() < 0.12 {
		lang = "en-US"
	}
	v := &visitor{
		id:       uuidV7(g.r, at),
		agent:    pickAgent(g.r, people).parsed(),
		block:    b,
		ip:       b.host(g.r).String(),
		language: lang,
	}
	v.data = dataOf(v.id)
	g.pool = append(g.pool, v)
	return v
}

func (g *pastOf) event(v *visitor, typ, name, link, tag string, at time.Time) store.NewEvent {
	return store.NewEvent{
		Type:      store.EventType{Slug: typ},
		Name:      name,
		Link:      g.origin + link,
		Tag:       tag,
		Visitor:   v.id,
		IP:        v.ip,
		Country:   v.block.country,
		UserAgent: v.agent,
		Language:  v.language,
		Data:      v.data,
		At:        at,
	}
}

// crawl is the bots of an hour: a monitor on the hour, crawlers now and then.
func (g *pastOf) crawl(hour time.Time) {
	for _, c := range crawlers {
		ua := c.agent.parsed()
		b := blockNamed(c.network)
		for range poisson(g.r, c.rate) {
			p := g.site.pages[0]
			if c.rate < 1 {
				p = g.site.pages[g.r.IntN(len(g.site.pages))]
			}
			g.out = append(g.out, store.NewEvent{
				Type:      store.EventType{Slug: "pageview"},
				Name:      p.path,
				Link:      g.origin + p.path,
				Tag:       p.tag,
				Visitor:   ingest.BotVisitor(ua.Value),
				Bot:       true,
				IP:        b.host(g.r).String(),
				Country:   b.country,
				UserAgent: ua,
				At:        g.within(hour),
			})
		}
	}
}

// referrer is a referrer as statio keeps it: its address without a query, and its host.
func referrer(raw string) (string, string) {
	if raw == "" {
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return u.Scheme + "://" + u.Host + path, u.Hostname()
}

// poisson is how many of something that happens rate times on average happen this once.
func poisson(r *rand.Rand, rate float64) int {
	if rate <= 0 {
		return 0
	}
	if rate > 30 {
		return max(0, int(math.Round(rate+math.Sqrt(rate)*r.NormFloat64())))
	}
	limit, k, p := math.Exp(-rate), 0, 1.0
	for {
		p *= r.Float64()
		if p <= limit {
			return k
		}
		k++
	}
}

// uuidV7 is a visitor's id as a site's cookie would hold it, made from r so the past is the same
// each time it is made.
func uuidV7(r *rand.Rand, at time.Time) string {
	var b [16]byte
	binary.BigEndian.PutUint64(b[0:8], r.Uint64())
	binary.BigEndian.PutUint64(b[8:16], r.Uint64())
	ms := uint64(at.UnixMilli())
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = 0x70 | b[6]&0x0f
	b[8] = 0x80 | b[8]&0x3f
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
