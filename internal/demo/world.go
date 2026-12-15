package demo

import (
	"math/rand/v2"
	"net/netip"

	"statio/internal/store"
	"statio/internal/useragent"
)

// block is a piece of the documentation ranges, given a country and an invented network that
// holds it. The demo's country file and its registry are both made from these.
type block struct {
	prefix  netip.Prefix
	country string
	owner   string // who holds it, as a registry would name them
	name    string // the network's name
	weight  float64
	// cloud is where bots come from, and nobody else.
	cloud bool
}

var blocks = []block{
	{netip.MustParsePrefix("192.0.2.0/27"), "US", "Lakeshore Broadband", "LAKESHORE-RES-1", 8, false},
	{netip.MustParsePrefix("192.0.2.32/27"), "US", "Prairie Mobile", "PRAIRIE-MOBILE", 9, false},
	{netip.MustParsePrefix("192.0.2.64/27"), "DE", "Rheinland Netz GmbH", "RHEINLAND-DSL", 7, false},
	{netip.MustParsePrefix("192.0.2.96/27"), "DE", "Elbe Mobilfunk", "ELBE-MOBIL", 6, false},
	{netip.MustParsePrefix("192.0.2.128/27"), "GB", "Kestrel Fibre Ltd", "KESTREL-FTTP", 6, false},
	{netip.MustParsePrefix("192.0.2.160/27"), "GB", "Tamar Mobile", "TAMAR-4G", 4, false},
	{netip.MustParsePrefix("192.0.2.192/27"), "FR", "Réseau Côtier SAS", "RESEAU-COTIER", 5, false},
	{netip.MustParsePrefix("192.0.2.224/27"), "NL", "Polder Net B.V.", "POLDERNET", 4, false},
	{netip.MustParsePrefix("198.51.100.0/27"), "SE", "Fjällnät AB", "FJALLNAT", 3, false},
	{netip.MustParsePrefix("198.51.100.32/27"), "JP", "Sakura Hikari K.K.", "SAKURA-HIKARI", 5, false},
	{netip.MustParsePrefix("198.51.100.64/27"), "BR", "Ipê Telecom Ltda", "IPE-TELECOM", 4, false},
	{netip.MustParsePrefix("198.51.100.96/27"), "CA", "Maple Line Communications", "MAPLELINE", 4, false},
	{netip.MustParsePrefix("198.51.100.128/27"), "IN", "Ganga Digital Pvt Ltd", "GANGA-DIGITAL", 4, false},
	{netip.MustParsePrefix("198.51.100.160/27"), "AU", "Wattle Wireless Pty Ltd", "WATTLE-WIRELESS", 3, false},
	{netip.MustParsePrefix("198.51.100.192/27"), "PL", "Wisła Net Sp. z o.o.", "WISLA-NET", 3, false},
	{netip.MustParsePrefix("198.51.100.224/27"), "ES", "Meseta Telecom S.L.", "MESETA-TEL", 3, false},
	{netip.MustParsePrefix("203.0.113.0/27"), "IT", "Laguna Rete S.r.l.", "LAGUNA-RETE", 3, false},
	{netip.MustParsePrefix("203.0.113.32/27"), "KR", "Hanbit Telecom", "HANBIT-NET", 2, false},
	{netip.MustParsePrefix("203.0.113.64/27"), "AT", "Alpenfunk GmbH", "ALPENFUNK", 2, false},
	{netip.MustParsePrefix("203.0.113.96/27"), "CH", "Juralink AG", "JURALINK", 2, false},
	{netip.MustParsePrefix("203.0.113.128/27"), "US", "Cumulus Cloud Inc.", "CUMULUS-CLOUD-US", 0, true},
	{netip.MustParsePrefix("203.0.113.160/27"), "DE", "Stratus Hosting GmbH", "STRATUS-FRA", 0, true},
	{netip.MustParsePrefix("203.0.113.192/27"), "NL", "Nimbus Compute B.V.", "NIMBUS-AMS", 0, true},
	{netip.MustParsePrefix("203.0.113.224/27"), "IE", "Cirrus Edge Ltd", "CIRRUS-EDGE", 0, true},
	{netip.MustParsePrefix("2001:db8::/35"), "US", "Lakeshore Broadband", "LAKESHORE-V6", 12, false},
	{netip.MustParsePrefix("2001:db8:2000::/35"), "DE", "Rheinland Netz GmbH", "RHEINLAND-V6", 9, false},
	{netip.MustParsePrefix("2001:db8:4000::/35"), "GB", "Kestrel Fibre Ltd", "KESTREL-V6", 6, false},
	{netip.MustParsePrefix("2001:db8:6000::/35"), "FR", "Réseau Côtier SAS", "RESEAU-COTIER-V6", 6, false},
	{netip.MustParsePrefix("2001:db8:8000::/35"), "JP", "Sakura Hikari K.K.", "SAKURA-V6", 6, false},
	{netip.MustParsePrefix("2001:db8:a000::/35"), "IN", "Ganga Digital Pvt Ltd", "GANGA-V6", 7, false},
	{netip.MustParsePrefix("2001:db8:c000::/35"), "BR", "Ipê Telecom Ltda", "IPE-V6", 4, false},
	{netip.MustParsePrefix("2001:db8:e000::/35"), "US", "Cumulus Cloud Inc.", "CUMULUS-CLOUD-V6", 0, true},
}

// blockOf is the block holding addr.
func blockOf(addr netip.Addr) (*block, bool) {
	addr = addr.Unmap()
	for i := range blocks {
		if blocks[i].prefix.Contains(addr) {
			return &blocks[i], true
		}
	}
	return nil, false
}

// pickBlock is a block where people are, as many as its weight says.
func pickBlock(r *rand.Rand) *block {
	total := 0.0
	for _, b := range blocks {
		total += b.weight
	}
	x := r.Float64() * total
	for i := range blocks {
		x -= blocks[i].weight
		if x < 0 {
			return &blocks[i]
		}
	}
	return &blocks[0]
}

// host is an address in the block other than the block's own. A block of IPv4 has a few dozen,
// so its visitors share them, as a carrier's do behind its NAT.
func (b *block) host(r *rand.Rand) netip.Addr {
	a := b.prefix.Addr().As16()
	bits := b.prefix.Bits()
	if b.prefix.Addr().Is4() {
		bits += 96
	}
	for i := bits; i < 128; i++ {
		if r.IntN(2) == 1 {
			a[i/8] |= 1 << (7 - i%8)
		}
	}
	addr := netip.AddrFrom16(a)
	if b.prefix.Addr().Is4() {
		addr = addr.Unmap()
	}
	if addr == b.prefix.Addr() {
		return addr.Next()
	}
	return addr
}

// last is the block's last address, for the range a registry gives.
func (b *block) last() netip.Addr {
	a := b.prefix.Addr().As16()
	bits := b.prefix.Bits()
	if b.prefix.Addr().Is4() {
		bits += 96
	}
	for i := bits; i < 128; i++ {
		a[i/8] |= 1 << (7 - i%8)
	}
	if b.prefix.Addr().Is4() {
		return netip.AddrFrom16(a).Unmap()
	}
	return netip.AddrFrom16(a)
}

// languages are what visitors of a country mostly ask for first.
var languages = map[string]string{
	"US": "en-US", "GB": "en-GB", "CA": "en-CA", "AU": "en-AU", "IN": "en-IN", "IE": "en-IE",
	"DE": "de-DE", "AT": "de-AT", "CH": "de-CH", "FR": "fr-FR", "NL": "nl-NL", "SE": "sv-SE",
	"JP": "ja", "BR": "pt-BR", "PL": "pl-PL", "ES": "es-ES", "IT": "it-IT", "KR": "ko-KR",
}

// agent is a user agent as it came, and as statio reads it.
type agent struct {
	value  string
	weight float64
}

func (a agent) parsed() store.UserAgent {
	p := useragent.Parse(a.value)
	return store.UserAgent{Value: a.value, Browser: p.Browser, OS: p.OS, Device: p.Device, Bot: p.Bot}
}

// people are the browsers visitors come in, phones the most.
var people = []agent{
	{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Mobile/15E148 Safari/604.1", 18},
	{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Mobile/15E148 Safari/604.1", 6},
	{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0.6778.73 Mobile/15E148 Safari/604.1", 3},
	{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36", 16},
	{"Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/27.0 Chrome/125.0.0.0 Mobile Safari/537.36", 6},
	{"Mozilla/5.0 (Android 14; Mobile; rv:133.0) Gecko/133.0 Firefox/133.0", 2},
	{"Mozilla/5.0 (Linux; Android 12; M2101K6G) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.6613.146 YaBrowser/24.10.3.105.00 SA/3 Mobile Safari/537.36", 1},
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", 12},
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", 5},
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0", 4},
	{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.2 Safari/605.1.15", 7},
	{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", 5},
	{"Mozilla/5.0 (Macintosh; Intel Mac OS X 14.7; rv:133.0) Gecko/20100101 Firefox/133.0", 2},
	{"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", 2},
	{"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", 1},
	{"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", 1},
	{"Mozilla/5.0 (iPad; CPU OS 17_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.7 Mobile/15E148 Safari/604.1", 4},
	{"Mozilla/5.0 (Linux; Android 13; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", 2},
}

func pickAgent(r *rand.Rand, from []agent) agent {
	total := 0.0
	for _, a := range from {
		total += a.weight
	}
	x := r.Float64() * total
	for _, a := range from {
		x -= a.weight
		if x < 0 {
			return a
		}
	}
	return from[0]
}

// crawler is a bot: its user agent, how often it comes in an hour, and the network it comes from.
type crawler struct {
	agent   agent
	rate    float64
	network string // a block's name
}

var crawlers = []crawler{
	// A monitor, every hour on the hour or so.
	{agent{"Mozilla/5.0+(compatible; UptimeRobot/2.0; http://www.uptimerobot.com/)", 0}, 1, "NIMBUS-AMS"},
	{agent{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", 0}, 0.45, "CUMULUS-CLOUD-US"},
	{agent{"Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.6778.69 Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", 0}, 0.25, "CUMULUS-CLOUD-US"},
	{agent{"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)", 0}, 0.25, "CUMULUS-CLOUD-V6"},
	{agent{"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; GPTBot/1.2; +https://openai.com/gptbot)", 0}, 0.15, "STRATUS-FRA"},
	{agent{"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)", 0}, 0.05, "CIRRUS-EDGE"},
	{agent{"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)", 0}, 0.05, "CUMULUS-CLOUD-US"},
	{agent{"curl/8.7.1", 0}, 0.02, "STRATUS-FRA"},
}

// blockNamed is the block of the network of this name.
func blockNamed(name string) *block {
	for i := range blocks {
		if blocks[i].name == name {
			return &blocks[i]
		}
	}
	panic("demo: no network " + name)
}

// page is a page of an invented site: its path, which is the pageview's name, and its tag.
type page struct {
	path string
	tag  string
}

func (p page) post() bool  { return p.tag == "post" }
func (p page) music() bool { return p.tag == "music" }

// track is a track a site plays: its slug in the site's addresses, its title, which is the play's
// name, and its album, which is its tag.
type track struct{ slug, title, album string }

// site is one of the demo's projects, and the invented site it counts.
type site struct {
	project   string
	retention string
	types     [][2]string // slug and label, in the dashboard's order
	pages     []page
	tracks    []track
	// rate is the visits in the busiest hour of an ordinary weekday.
	rate float64
	// letter is the visits a newsletter brings in its first hour.
	letter float64
}

// harborTapes is the sample site, demo/site, whose pages and tracks these are.
var harborTapes = site{
	project:   "Harbor Tapes",
	retention: store.RetentionForever,
	types:     [][2]string{{"pageview", "Views"}, {"play", "Plays"}, {"like", "Likes"}},
	pages: []page{
		{"/", "home"},
		{"/posts/hello-harbor", "post"},
		{"/posts/recording-in-a-boathouse", "post"},
		{"/posts/tape-loops", "post"},
		{"/posts/winter-shows", "post"},
		{"/tags/news", "tag"},
		{"/tags/studio", "tag"},
		{"/tags/notes", "tag"},
		{"/tags/gear", "tag"},
		{"/tags/live", "tag"},
		{"/music", "music"},
	},
	tracks: []track{
		{"low-tide", "Low Tide", "low-water"},
		{"lantern", "Lantern", "low-water"},
		{"fog-signal", "Fog Signal", "fog-signal"},
	},
	rate:   3.8,
	letter: 14,
}

// slowKitchen is a blog that sends from a server of its own, invented.
var slowKitchen = site{
	project:   "Slow Kitchen",
	retention: store.Retention1Year,
	types:     [][2]string{{"pageview", "Views"}, {"like", "Likes"}},
	pages: []page{
		{"/", "home"},
		{"/posts/sourdough-starter", "post"},
		{"/posts/miso-soup-on-a-tuesday", "post"},
		{"/posts/plum-cake", "post"},
		{"/posts/pickled-onions", "post"},
		{"/posts/a-cast-iron-pan", "post"},
		{"/posts/the-kitchen-scale", "post"},
		{"/tags/baking", "tag"},
		{"/tags/winter", "tag"},
		{"/tags/tools", "tag"},
	},
	rate:   2,
	letter: 8,
}

// search, social and elsewhere are where ordinary visits come from.
var (
	search    = []string{"https://www.google.com/", "https://www.google.com/", "https://www.google.com/", "https://duckduckgo.com/", "https://www.bing.com/", "https://www.ecosia.org/"}
	social    = []string{"https://mastodon.social/", "https://mastodon.social/", "https://bsky.app/", "https://www.reddit.com/", "https://www.instagram.com/"}
	elsewhere = []string{"https://quietrecords.example/links", "https://tapeheads.example/forum/thread", "https://www.inkwell-zine.example/issue-12"}
	// aggregator is where a post goes round now and then.
	aggregator = "https://news.ycombinator.com/item"
)
