package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The dashboard: a project's events over a period, narrowed by filters. See docs/dashboard.md.

// Periods the dashboard shows.
var Periods = []string{"24h", "7d", "30d", "90d", "12mo", "all"}

// Steps a chart is drawn by.
const (
	StepHour  = "hour"
	StepDay   = "day"
	StepMonth = "month"
)

// Range is a period made into moments: From inclusive, To exclusive, and the step of its chart.
// Hours, days and months are UTC.
type Range struct {
	Period string
	From   time.Time
	To     time.Time
	Step   string
}

// Period is the range a period names now. All time starts with the month of the project's first
// event, or the project's own when it has none.
func (s *Store) Period(ctx context.Context, p Project, period string) (Range, error) {
	now := s.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	r := Range{Period: period, To: now.Add(time.Second)}
	switch period {
	case "24h":
		r.From, r.Step = now.Truncate(time.Hour).Add(-23*time.Hour), StepHour
	case "7d":
		r.From, r.Step = day.AddDate(0, 0, -6), StepDay
	case "", "30d":
		r.Period, r.From, r.Step = "30d", day.AddDate(0, 0, -29), StepDay
	case "90d":
		r.From, r.Step = day.AddDate(0, 0, -89), StepDay
	case "12mo":
		r.From, r.Step = month.AddDate(0, -11, 0), StepMonth
	case "all":
		first := p.Created
		var min sql.NullInt64
		err := s.reader.QueryRowContext(ctx, `SELECT at FROM events WHERE project_seq = ? ORDER BY id LIMIT 1`, p.Seq).Scan(&min)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Range{}, err
		}
		if min.Valid && min.Int64 < first {
			first = min.Int64
		}
		f := time.Unix(first, 0).UTC()
		r.From, r.Step = time.Date(f.Year(), f.Month(), 1, 0, 0, 0, 0, time.UTC), StepMonth
	default:
		return Range{}, Invalid("A period is one of %s.", strings.Join(Periods, ", "))
	}
	return r, nil
}

// Buckets is every bucket's start in the range, oldest first.
func (r Range) Buckets() []int64 {
	var out []int64
	for t := r.From; t.Before(r.To); {
		out = append(out, t.Unix())
		switch r.Step {
		case StepHour:
			t = t.Add(time.Hour)
		case StepDay:
			t = t.AddDate(0, 0, 1)
		default:
			t = t.AddDate(0, 1, 0)
		}
	}
	return out
}

// end is when the range's last bucket ends: tomorrow's midnight for a range by day, though
// nothing has happened past now.
func (r Range) end() time.Time {
	b := r.Buckets()
	if len(b) == 0 {
		return r.From
	}
	last := time.Unix(b[len(b)-1], 0).UTC()
	switch r.Step {
	case StepHour:
		return last.Add(time.Hour)
	case StepDay:
		return last.AddDate(0, 0, 1)
	}
	return last.AddDate(0, 1, 0)
}

func (r Range) bucket() string {
	switch r.Step {
	case StepHour:
		return `(at - at % 3600)`
	case StepDay:
		return `(at - at % 86400)`
	}
	return `CAST(strftime('%s', at, 'unixepoch', 'start of month') AS INTEGER)`
}

// Who the dashboard counts.
const (
	WhoPeople = "people"
	WhoBots   = "bots"
	WhoAll    = "all"
)

// Unknown is what a filter or a list names a country, a browser, a system or a device nobody
// knows.
const Unknown = "unknown"

// Direct is what the referrers name events that came with none.
const Direct = "direct"

// Values are the filters' values, by filter: a filter of several values holds for any of them,
// plays or likes.
type Values struct {
	Type     []string
	Name     []string
	Tag      []string
	Referrer []string
	Source   []string
	Campaign []string
	Country  []string
	Browser  []string
	OS       []string
	Device   []string
	Visitor  []string
	IP       []string
	// Data is the values of what sites say of visitors, by key: type, admin.
	Data map[string][]string
}

// Filter narrows the dashboard: every filter given has to hold. Empty is everything.
type Filter struct {
	Who string
	Values
	// Not leaves out the events any of its values would keep: not from Germany, not this visitor.
	Not Values
	// Types keeps to these types' events, by slug: the log under the chart's lines left on.
	Types []string
	// Match keeps a list to the rows whose value holds it; the other routes read it not.
	Match string
}

// marks is n placeholders for an IN list: "?, ?, ?".
func marks(n int) string { return "?" + strings.Repeat(", ?", n-1) }

// split is a filter's values apart from the one that stands for none: direct, unknown.
func split(values []string, none string) (bool, []any) {
	has := false
	var rest []any
	for _, v := range values {
		if v == none {
			has = true
		} else {
			rest = append(rest, v)
		}
	}
	return has, rest
}

// likeEscaper makes text match itself in a LIKE: % and _ as they are.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// where is the clause for p's events under f, within r when it is given, with bots or not as
// f.Who says when who is true.
func where(p Project, r *Range, f Filter, who bool) (string, []any) {
	// A deleted type's events wait for the sweep, and count for nothing meanwhile.
	c := []string{"e.project_seq = ?", "e.type_seq IN (SELECT seq FROM event_types WHERE project_seq = ? AND deleted_at = 0)"}
	args := []any{p.Seq, p.Seq}
	add := func(clause string, a ...any) {
		c = append(c, clause)
		args = append(args, a...)
	}
	if r != nil {
		add("e.id >= ? AND e.id < ?", idBound(r.From), idBound(r.To))
	}
	if who {
		switch f.Who {
		case WhoBots:
			add("e.bot = 1")
		case WhoAll:
		default:
			add("e.bot = 0")
		}
	}
	for _, k := range kept(p, f.Values) {
		add(k.clause, k.args...)
	}
	// An event the clause cannot say of, as a tag where it has none, is not one it keeps, so is
	// not left out: IFNULL.
	for _, k := range kept(p, f.Not) {
		add("NOT IFNULL(("+k.clause+"), 0)", k.args...)
	}
	if len(f.Types) > 0 {
		a := []any{p.Seq}
		for _, t := range f.Types {
			a = append(a, t)
		}
		add("e.type_seq IN (SELECT seq FROM event_types WHERE project_seq = ? AND deleted_at = 0 AND slug IN ("+marks(len(f.Types))+"))", a...)
	}
	return strings.Join(c, " AND "), args
}

// clause is a condition on events, with its arguments.
type clause struct {
	clause string
	args   []any
}

// kept is a clause for each filter given in v: the events any of its values holds for.
func kept(p Project, v Values) []clause {
	var out []clause
	add := func(c string, a ...any) { out = append(out, clause{c, a}) }
	// One filter's values, any of which holds: column IN (SELECT seq … value IN (…)).
	within := func(column, sub string, values []string, pre ...any) {
		if len(values) == 0 {
			return
		}
		a := append([]any{}, pre...)
		for _, v := range values {
			a = append(a, v)
		}
		add(column+" IN ("+sub+" IN ("+marks(len(values))+"))", a...)
	}
	within("e.type_seq", "SELECT seq FROM event_types WHERE project_seq = ? AND deleted_at = 0 AND slug", v.Type, p.Seq)
	within("e.name_seq", "SELECT seq FROM names WHERE project_seq = ? AND value", v.Name, p.Seq)
	within("e.tag_seq", "SELECT seq FROM tags WHERE project_seq = ? AND value", v.Tag, p.Seq)
	within("e.campaign_seq", "SELECT seq FROM campaigns WHERE source", v.Source)
	within("e.campaign_seq", "SELECT seq FROM campaigns WHERE name", v.Campaign)
	// A visitor is their UUID, one of their others, or a part of one: the end a badge shows.
	// LIKE's own characters are themselves.
	if len(v.Visitor) > 0 {
		var whole, or []string
		a := []any{p.Seq}
		var parts []any
		for _, id := range v.Visitor {
			if len(id) == 36 {
				whole = append(whole, id)
			} else {
				or = append(or, `uuid LIKE ? ESCAPE '\'`)
				parts = append(parts, "%"+likeEscaper.Replace(id)+"%")
			}
		}
		if len(whole) > 0 {
			or = append([]string{"uuid IN (" + marks(len(whole)) + ")"}, or...)
			for _, id := range whole {
				a = append(a, id)
			}
		}
		// Or one of their other ids, merged into them.
		match := strings.Join(or, " OR ")
		args := append(a, parts...)
		add("(e.visitor_seq IN (SELECT seq FROM visitors WHERE project_seq = ? AND ("+match+")) OR e.visitor_seq IN (SELECT visitor_seq FROM visitor_ids WHERE project_seq = ? AND ("+match+")))",
			append(append([]any{}, args...), args...)...)
	}
	// Whatever a visitor's data says now holds for all of their events, those before it was said.
	keys := make([]string, 0, len(v.Data))
	for k := range v.Data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(v.Data[k]) > 0 {
			within("e.visitor_seq", "SELECT visitor_seq FROM visitor_data WHERE key = ? AND value", v.Data[k], k)
		}
	}
	if len(v.IP) > 0 {
		a := make([]any, len(v.IP))
		for i, ip := range v.IP {
			a[i] = ip
		}
		add("e.ip IN ("+marks(len(v.IP))+")", a...)
	}
	// A filter whose values may name none as well: either side holds.
	either := func(none string, values []any, some string) {
		var or []string
		var a []any
		if none != "" {
			or = append(or, none)
		}
		if len(values) > 0 {
			or = append(or, some+" IN ("+marks(len(values))+"))")
			a = values
		}
		if len(or) > 0 {
			add("("+strings.Join(or, " OR ")+")", a...)
		}
	}
	if direct, hosts := split(v.Referrer, Direct); direct || len(hosts) > 0 {
		either(map[bool]string{true: "e.referrer_seq IS NULL"}[direct], hosts, "e.referrer_seq IN (SELECT seq FROM referrers WHERE host")
	}
	if unknown, codes := split(v.Country, Unknown); unknown || len(codes) > 0 {
		var or []string
		if unknown {
			or = append(or, "e.country = ''")
		}
		if len(codes) > 0 {
			or = append(or, "e.country IN ("+marks(len(codes))+")")
		}
		add("("+strings.Join(or, " OR ")+")", codes...)
	}
	agent := func(column string, values []string) {
		unknown, rest := split(values, Unknown)
		if !unknown && len(rest) == 0 {
			return
		}
		none := ""
		if unknown {
			none = "e.agent_seq IS NULL OR e.agent_seq IN (SELECT seq FROM user_agents WHERE " + column + " IN ('', 'unknown'))"
		}
		either(none, rest, "e.agent_seq IN (SELECT seq FROM user_agents WHERE "+column)
	}
	agent("browser", v.Browser)
	agent("os", v.OS)
	agent("device", v.Device)
	return out
}

// TypeCount is one type's events in a period.
type TypeCount struct {
	Events int64 `json:"events"`
	Bots   int64 `json:"bots"`
}

// Totals are a period's numbers: visitors, and each type's events, with how many were bots
// whatever Who says.
type Totals struct {
	Visitors int64                `json:"visitors"`
	Bots     int64                `json:"bots"`
	Types    map[string]TypeCount `json:"types"`
}

// Bucket is one hour's, day's or month's numbers.
type Bucket struct {
	At       int64            `json:"at"`
	Visitors int64            `json:"visitors"`
	Types    map[string]int64 `json:"types"`
}

// Stats are the tiles and the chart.
type Stats struct {
	Period  string   `json:"period"`
	From    int64    `json:"from"`
	To      int64    `json:"to"`
	Step    string   `json:"step"`
	Totals  Totals   `json:"totals"`
	Buckets []Bucket `json:"buckets"`
}

// Stats counts p's events in r under f, for the tiles and the chart.
func (s *Store) Stats(ctx context.Context, p Project, types []EventType, r Range, f Filter) (Stats, error) {
	slugs := map[int64]string{}
	out := Stats{Period: r.Period, From: r.From.Unix(), To: r.end().Unix(), Step: r.Step, Totals: Totals{Types: map[string]TypeCount{}}}
	for _, t := range types {
		slugs[t.Seq] = t.Slug
		out.Totals.Types[t.Slug] = TypeCount{}
	}
	people := f.Who != WhoBots
	countsBots := f.Who != WhoPeople && f.Who != ""

	// Without who: the bots beside the totals are counted whatever who says.
	cond, args := where(p, &r, f, false)
	rows, err := s.reader.QueryContext(ctx, `SELECT e.type_seq, e.bot, count(*) FROM events e WHERE `+cond+` GROUP BY e.type_seq, e.bot`, args...)
	if err != nil {
		return Stats{}, fmt.Errorf("stats: %w", err)
	}
	for rows.Next() {
		var (
			seq, n int64
			bot    bool
		)
		if err := rows.Scan(&seq, &bot, &n); err != nil {
			rows.Close()
			return Stats{}, err
		}
		slug, ok := slugs[seq]
		if !ok {
			continue
		}
		tc := out.Totals.Types[slug]
		if bot {
			tc.Bots += n
			if countsBots {
				tc.Events += n
			}
		} else if people {
			tc.Events += n
		}
		out.Totals.Types[slug] = tc
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Stats{}, err
	}
	rows, err = s.reader.QueryContext(ctx, `SELECT e.bot, count(DISTINCT e.visitor_seq) FROM events e WHERE `+cond+` GROUP BY e.bot`, args...)
	if err != nil {
		return Stats{}, fmt.Errorf("stats: %w", err)
	}
	for rows.Next() {
		var (
			bot bool
			n   int64
		)
		if err := rows.Scan(&bot, &n); err != nil {
			rows.Close()
			return Stats{}, err
		}
		if bot {
			out.Totals.Bots = n
			if countsBots {
				out.Totals.Visitors += n
			}
		} else if people {
			out.Totals.Visitors += n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Stats{}, err
	}

	buckets := map[int64]*Bucket{}
	for _, at := range r.Buckets() {
		b := &Bucket{At: at, Types: map[string]int64{}}
		for _, t := range types {
			b.Types[t.Slug] = 0
		}
		buckets[at] = b
		out.Buckets = append(out.Buckets, Bucket{})
	}
	cond, args = where(p, &r, f, true)
	bucket := r.bucket()
	rows, err = s.reader.QueryContext(ctx, `SELECT `+bucket+` b, e.type_seq, count(*) FROM events e WHERE `+cond+` GROUP BY b, e.type_seq`, args...)
	if err != nil {
		return Stats{}, fmt.Errorf("stats: %w", err)
	}
	for rows.Next() {
		var at, seq, n int64
		if err := rows.Scan(&at, &seq, &n); err != nil {
			rows.Close()
			return Stats{}, err
		}
		if b, ok := buckets[at]; ok {
			if slug, ok := slugs[seq]; ok {
				b.Types[slug] = n
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Stats{}, err
	}
	rows, err = s.reader.QueryContext(ctx, `SELECT `+bucket+` b, count(DISTINCT e.visitor_seq) FROM events e WHERE `+cond+` GROUP BY b`, args...)
	if err != nil {
		return Stats{}, fmt.Errorf("stats: %w", err)
	}
	for rows.Next() {
		var at, n int64
		if err := rows.Scan(&at, &n); err != nil {
			rows.Close()
			return Stats{}, err
		}
		if b, ok := buckets[at]; ok {
			b.Visitors = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Stats{}, err
	}
	for i, at := range r.Buckets() {
		out.Buckets[i] = *buckets[at]
	}
	return out, nil
}

// Lists the dashboard counts by.
var Lists = []string{"names", "tags", "referrers", "campaigns", "countries", "browsers", "os", "devices", "visitors", "data"}

// Row is one row of a list: what it counts, its events and its visitors, and what the list
// says besides.
type Row struct {
	Key      string `json:"key"`
	Events   int64  `json:"events"`
	Visitors int64  `json:"visitors"`
	// Link is a name's latest.
	Link string `json:"link,omitempty"`
	// Tags are a name's, as the filters leave them, in order: what tells one kind of name from
	// another, an author from a page.
	Tags []string `json:"tags,omitempty"`
	// Medium and Campaign are a campaign's, beside its source.
	Medium   *string `json:"medium,omitempty"`
	Campaign *string `json:"campaign,omitempty"`
	// Bot, LastSeen, Country and Browser are a visitor's, and Badges the values of their data the
	// project shows under their id.
	Bot      *bool   `json:"bot,omitempty"`
	LastSeen int64   `json:"lastSeen,omitempty"`
	Country  string  `json:"country,omitempty"`
	Browser  string  `json:"browser,omitempty"`
	Badges   []Badge `json:"badges,omitempty"`
	// DataKey is the key of a value of visitor data: type, beside admin.
	DataKey string `json:"dataKey,omitempty"`
}

// List counts p's events in r under f by one thing, the most events first, and says how many
// rows there are past limit too.
func (s *Store) List(ctx context.Context, p Project, r Range, f Filter, list string, limit int) ([]Row, int64, error) {
	cond, args := where(p, &r, f, true)
	var key, join, group, extra string
	switch list {
	case "names":
		// A type's names with type, and every type's together without: what a search looks
		// through, one question rather than one a type.
		key, join, group = "n.value", "JOIN names n ON n.seq = e.name_seq", "e.name_seq"
		extra = ", max(e.link_seq), group_concat(DISTINCT e.tag_seq)"
	case "tags":
		key, join, group = "t.value", "JOIN tags t ON t.seq = e.tag_seq", "e.tag_seq"
	case "referrers":
		if len(f.Referrer) == 1 && f.Referrer[0] != Direct {
			key, join, group = "r.url", "JOIN referrers r ON r.seq = e.referrer_seq", "r.url"
		} else {
			key, join, group = "coalesce(r.host, '"+Direct+"')", "LEFT JOIN referrers r ON r.seq = e.referrer_seq", "coalesce(r.host, '"+Direct+"')"
		}
	case "campaigns":
		key, join, group = "c.source", "JOIN campaigns c ON c.seq = e.campaign_seq", "c.source, c.medium, c.name"
		extra = ", c.medium, c.name"
	case "countries":
		key, group = "coalesce(nullif(e.country, ''), '"+Unknown+"')", "coalesce(nullif(e.country, ''), '"+Unknown+"')"
	case "browsers", "os", "devices":
		column := map[string]string{"browsers": "browser", "os": "os", "devices": "device"}[list]
		key = "coalesce(nullif(nullif(u." + column + ", ''), 'unknown'), '" + Unknown + "')"
		join, group = "LEFT JOIN user_agents u ON u.seq = e.agent_seq", key
	case "visitors":
		key, join, group = "v.uuid", "JOIN visitors v ON v.seq = e.visitor_seq", "e.visitor_seq"
		extra = `, v.bot, max(e.at), v.country, coalesce((SELECT u.browser FROM visitor_agents va JOIN user_agents u ON u.seq = va.agent_seq
			WHERE va.visitor_seq = e.visitor_seq ORDER BY va.last_at DESC LIMIT 1), '')`
	case "data":
		// Each value of each key of visitor data, its visitors' events and the visitors.
		key, join, group = "d.value", "JOIN visitor_data d ON d.visitor_seq = e.visitor_seq", "d.key, d.value"
		extra = ", d.key"
	default:
		return nil, 0, Invalid("A list is one of %s.", strings.Join(Lists, ", "))
	}
	if limit < 1 {
		limit = 10
	}
	// A match keeps the rows whose key holds it, case aside: what a filter typed in suggests.
	having := ""
	if f.Match != "" {
		having = ` HAVING ` + key + ` LIKE ? ESCAPE '\'`
		args = append(args, "%"+likeEscaper.Replace(f.Match)+"%")
	}
	query := `SELECT ` + key + `, count(*) c, count(DISTINCT e.visitor_seq)` + extra + ` FROM events e ` + join + ` WHERE ` + cond +
		` GROUP BY ` + group + having + ` ORDER BY c DESC, 1 LIMIT ?`
	rows, err := s.reader.QueryContext(ctx, query, append(append([]any{}, args...), limit)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list %s: %w", list, err)
	}
	out := []Row{}
	var links []sql.NullInt64
	var tags []sql.NullString
	for rows.Next() {
		var row Row
		dest := []any{&row.Key, &row.Events, &row.Visitors}
		var medium, name string
		var bot bool
		var link sql.NullInt64
		var tagSeqs sql.NullString
		switch list {
		case "names":
			dest = append(dest, &link, &tagSeqs)
		case "campaigns":
			dest = append(dest, &medium, &name)
		case "visitors":
			dest = append(dest, &bot, &row.LastSeen, &row.Country, &row.Browser)
		case "data":
			dest = append(dest, &row.DataKey)
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			return nil, 0, err
		}
		switch list {
		case "names":
			links = append(links, link)
			tags = append(tags, tagSeqs)
		case "campaigns":
			row.Medium, row.Campaign = &medium, &name
		case "visitors":
			row.Bot = &bot
		}
		out = append(out, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// A name's link is its newest, the highest seq; looked up after, since an aggregate cannot
	// name a row of another table in the same select.
	for i, l := range links {
		if l.Valid {
			if err := s.reader.QueryRowContext(ctx, `SELECT value FROM links WHERE seq = ?`, l.Int64).Scan(&out[i].Link); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, 0, err
			}
		}
	}
	if list == "names" {
		if err := s.nameTags(ctx, out, tags); err != nil {
			return nil, 0, err
		}
	}
	if list == "visitors" {
		ids := make([]string, len(out))
		for i, row := range out {
			ids[i] = row.Key
		}
		badges, err := s.badges(ctx, p, ids)
		if err != nil {
			return nil, 0, err
		}
		for i := range out {
			out[i].Badges = badges[out[i].Key]
		}
	}
	var total int64
	if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM events e `+join+` WHERE `+cond+` GROUP BY `+group+having+`)`, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("list %s: %w", list, err)
	}
	return out, total, nil
}

// nameTags gives each row its tags' values, from the seqs the list query gathered, "4,9", in one
// question for all of them.
func (s *Store) nameTags(ctx context.Context, out []Row, seqs []sql.NullString) error {
	var all []any
	each := make([][]int64, len(out))
	for i, list := range seqs {
		if !list.Valid {
			continue
		}
		for _, part := range strings.Split(list.String, ",") {
			seq, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				return fmt.Errorf("list names: tag %q: %w", part, err)
			}
			each[i] = append(each[i], seq)
			all = append(all, seq)
		}
	}
	if len(all) == 0 {
		return nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT seq, value FROM tags WHERE seq IN (`+strings.Repeat("?, ", len(all)-1)+`?)`, all...)
	if err != nil {
		return fmt.Errorf("list names: tags: %w", err)
	}
	defer rows.Close()
	values := map[int64]string{}
	for rows.Next() {
		var seq int64
		var value string
		if err := rows.Scan(&seq, &value); err != nil {
			return err
		}
		values[seq] = value
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i, list := range each {
		for _, seq := range list {
			if v, ok := values[seq]; ok {
				out[i].Tags = append(out[i].Tags, v)
			}
		}
		slices.Sort(out[i].Tags)
	}
	return nil
}

// LogVisitor is an event's visitor as the log shows it.
type LogVisitor struct {
	ID  string `json:"id"`
	Bot bool   `json:"bot"`
	// Badges is the values of their data the project shows under their id.
	Badges []Badge `json:"badges,omitempty"`
}

// Badge is a value of a visitor's data shown under their id, with its key: name, Oscar.
type Badge struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// badges is the badges each of p's visitors is shown with under their id: the values of the
// keys p names, in its order, for those of the visitors that have any.
func (s *Store) badges(ctx context.Context, p Project, visitors []string) (map[string][]Badge, error) {
	out := map[string][]Badge{}
	if len(p.Badges) == 0 || len(visitors) == 0 {
		return out, nil
	}
	args := []any{p.Seq}
	for _, v := range visitors {
		args = append(args, v)
	}
	for _, k := range p.Badges {
		args = append(args, k)
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT v.uuid, d.key, d.value FROM visitor_data d JOIN visitors v ON v.seq = d.visitor_seq
		WHERE v.project_seq = ? AND v.uuid IN (`+marks(len(visitors))+`) AND d.key IN (`+marks(len(p.Badges))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("badges: %w", err)
	}
	defer rows.Close()
	values := map[string]map[string]string{}
	for rows.Next() {
		var id, key, value string
		if err := rows.Scan(&id, &key, &value); err != nil {
			return nil, err
		}
		if values[id] == nil {
			values[id] = map[string]string{}
		}
		values[id][key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id, said := range values {
		for _, k := range p.Badges {
			if v := said[k]; v != "" {
				out[id] = append(out[id], Badge{Key: k, Value: v})
			}
		}
	}
	return out, nil
}

// labelled puts each event's visitor's badges on it.
func (s *Store) labelled(ctx context.Context, p Project, events []LogEvent) error {
	ids := make([]string, len(events))
	for i, e := range events {
		ids[i] = e.Visitor.ID
	}
	badges, err := s.badges(ctx, p, slices.Compact(slices.Sorted(slices.Values(ids))))
	if err != nil {
		return err
	}
	for i := range events {
		events[i].Visitor.Badges = badges[events[i].Visitor.ID]
	}
	return nil
}

// LogEvent is one event as the log shows it. Network is filled by whoever shows it.
type LogEvent struct {
	ID        string     `json:"id"`
	At        int64      `json:"at"`
	Type      string     `json:"type"`
	Name      string     `json:"name"`
	Link      string     `json:"link"`
	Tag       string     `json:"tag"`
	Visitor   LogVisitor `json:"visitor"`
	IP        string     `json:"ip"`
	Country   string     `json:"country"`
	Network   any        `json:"network"`
	Browser   string     `json:"browser"`
	OS        string     `json:"os"`
	Device    string     `json:"device"`
	UserAgent string     `json:"userAgent"`
}

// LogPage is a page of the log: its events, newest first, and the ids to page by, nil at an end.
type LogPage struct {
	Events []LogEvent `json:"events"`
	Older  *string    `json:"older"`
	Newer  *string    `json:"newer"`
}

// LogPageSize is how many events a page of the log holds.
const LogPageSize = 100

const logColumns = `e.id, e.at, coalesce(t.slug, ''), n.value, coalesce(l.value, ''), coalesce(g.value, ''), v.uuid, e.bot, e.ip, e.country,
	coalesce(u.browser, ''), coalesce(u.os, ''), coalesce(u.device, ''), coalesce(u.value, '')
	FROM events e
	LEFT JOIN event_types t ON t.seq = e.type_seq
	JOIN names n ON n.seq = e.name_seq
	LEFT JOIN links l ON l.seq = e.link_seq
	LEFT JOIN tags g ON g.seq = e.tag_seq
	JOIN visitors v ON v.seq = e.visitor_seq
	LEFT JOIN user_agents u ON u.seq = e.agent_seq`

func scanLog(rows *sql.Rows) ([]LogEvent, error) {
	defer rows.Close()
	out := []LogEvent{}
	for rows.Next() {
		var (
			e  LogEvent
			id []byte
		)
		if err := rows.Scan(&id, &e.At, &e.Type, &e.Name, &e.Link, &e.Tag, &e.Visitor.ID, &e.Visitor.Bot, &e.IP, &e.Country,
			&e.Browser, &e.OS, &e.Device, &e.UserAgent); err != nil {
			return nil, err
		}
		u, err := uuid.FromBytes(id)
		if err != nil {
			return nil, err
		}
		e.ID = u.String()
		out = append(out, e)
	}
	return out, rows.Err()
}

// EventID reads an event's id as the log names it.
func EventID(s string) ([]byte, error) {
	u, err := uuid.Parse(s)
	if err != nil || len(s) != 36 {
		return nil, Invalid("An event's id is a UUID, as the log names it.")
	}
	return u[:], nil
}

// Log is a page of p's events in r under f, newest first: the newest, those before an event, or
// those after one.
func (s *Store) Log(ctx context.Context, p Project, r Range, f Filter, before, after []byte) (LogPage, error) {
	cond, args := where(p, &r, f, true)
	var (
		query string
		qargs = append([]any{}, args...)
	)
	switch {
	case after != nil:
		query = `SELECT ` + logColumns + ` WHERE ` + cond + ` AND e.id > ? ORDER BY e.id ASC LIMIT ?`
		qargs = append(qargs, after, LogPageSize+1)
	case before != nil:
		query = `SELECT ` + logColumns + ` WHERE ` + cond + ` AND e.id < ? ORDER BY e.id DESC LIMIT ?`
		qargs = append(qargs, before, LogPageSize+1)
	default:
		query = `SELECT ` + logColumns + ` WHERE ` + cond + ` ORDER BY e.id DESC LIMIT ?`
		qargs = append(qargs, LogPageSize+1)
	}
	rows, err := s.reader.QueryContext(ctx, query, qargs...)
	if err != nil {
		return LogPage{}, fmt.Errorf("log: %w", err)
	}
	events, err := scanLog(rows)
	if err != nil {
		return LogPage{}, err
	}
	if err := s.labelled(ctx, p, events); err != nil {
		return LogPage{}, err
	}
	more := len(events) > LogPageSize
	if more {
		events = events[:LogPageSize]
	}
	if after != nil {
		for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
			events[i], events[j] = events[j], events[i]
		}
	}
	page := LogPage{Events: events}
	if len(events) == 0 {
		return page, nil
	}
	newest, oldest := events[0].ID, events[len(events)-1].ID
	// Whether there is anything past either end, asked rather than guessed from the page's size.
	exists := func(op, id string) (bool, error) {
		b, _ := EventID(id)
		var one int
		err := s.reader.QueryRowContext(ctx, `SELECT 1 FROM events e WHERE `+cond+` AND e.id `+op+` ? LIMIT 1`, append(append([]any{}, args...), b)...).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	}
	older := more && after == nil
	if !older {
		if older, err = exists("<", oldest); err != nil {
			return LogPage{}, err
		}
	}
	newer := more && after != nil
	if !newer {
		if newer, err = exists(">", newest); err != nil {
			return LogPage{}, err
		}
	}
	if older {
		page.Older = &oldest
	}
	if newer {
		page.Newer = &newest
	}
	return page, nil
}

// VisitorAgent is a user agent a visitor was seen with.
type VisitorAgent struct {
	UserAgent string `json:"userAgent"`
	Browser   string `json:"browser"`
	OS        string `json:"os"`
	Device    string `json:"device"`
	LastSeen  int64  `json:"lastSeen"`
}

// VisitorAddress is an address a visitor was seen from. Network is filled by whoever shows it.
type VisitorAddress struct {
	IP       string `json:"ip"`
	Country  string `json:"country"`
	Network  any    `json:"network"`
	LastSeen int64  `json:"lastSeen"`
}

// VisitorCard is all a project knows of a visitor.
type VisitorCard struct {
	ID         string           `json:"id"`
	Bot        bool             `json:"bot"`
	FirstSeen  int64            `json:"firstSeen"`
	LastSeen   int64            `json:"lastSeen"`
	Referrer   string           `json:"referrer"`
	Campaign   *Campaign        `json:"campaign"`
	Language   string           `json:"language"`
	UserAgents []VisitorAgent   `json:"userAgents"`
	Addresses  []VisitorAddress `json:"addresses"`
	// Data is what the site has said of them, by key.
	Data map[string]string `json:"data"`
	// IDs is their other ids, those of the visitors merged into them.
	IDs []string `json:"ids"`
}

// Visitor is p's visitor of this UUID, or the one it was merged into.
func (s *Store) Visitor(ctx context.Context, p Project, id string) (VisitorCard, error) {
	var (
		v        VisitorCard
		seq      int64
		ref      sql.NullString
		campaign sql.NullInt64
	)
	err := s.reader.QueryRowContext(ctx, `SELECT v.seq, v.uuid, v.bot, v.first_at, v.last_at, r.url, v.campaign_seq, v.language
		FROM visitors v LEFT JOIN referrers r ON r.seq = v.referrer_seq WHERE v.project_seq = ?1
		AND (v.uuid = ?2 OR v.seq = (SELECT visitor_seq FROM visitor_ids WHERE project_seq = ?1 AND uuid = ?2))`, p.Seq, id).
		Scan(&seq, &v.ID, &v.Bot, &v.FirstSeen, &v.LastSeen, &ref, &campaign, &v.Language)
	if errors.Is(err, sql.ErrNoRows) {
		return VisitorCard{}, NotFound("This project has no such visitor; one with no events left is deleted with them.")
	}
	if err != nil {
		return VisitorCard{}, err
	}
	v.Referrer = ref.String
	v.IDs = []string{}
	irows, err := s.reader.QueryContext(ctx, `SELECT uuid FROM visitor_ids WHERE visitor_seq = ? ORDER BY uuid`, seq)
	if err != nil {
		return VisitorCard{}, err
	}
	for irows.Next() {
		var other string
		if err := irows.Scan(&other); err != nil {
			irows.Close()
			return VisitorCard{}, err
		}
		v.IDs = append(v.IDs, other)
	}
	irows.Close()
	if err := irows.Err(); err != nil {
		return VisitorCard{}, err
	}
	v.Data = map[string]string{}
	drows, err := s.reader.QueryContext(ctx, `SELECT key, value FROM visitor_data WHERE visitor_seq = ?`, seq)
	if err != nil {
		return VisitorCard{}, err
	}
	for drows.Next() {
		var k, val string
		if err := drows.Scan(&k, &val); err != nil {
			drows.Close()
			return VisitorCard{}, err
		}
		v.Data[k] = val
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return VisitorCard{}, err
	}
	if campaign.Valid {
		var c Campaign
		if err := s.reader.QueryRowContext(ctx, `SELECT source, medium, name, term, content FROM campaigns WHERE seq = ?`, campaign.Int64).
			Scan(&c.Source, &c.Medium, &c.Name, &c.Term, &c.Content); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return VisitorCard{}, err
		}
		v.Campaign = &c
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT u.value, u.browser, u.os, u.device, va.last_at FROM visitor_agents va
		JOIN user_agents u ON u.seq = va.agent_seq WHERE va.visitor_seq = ? ORDER BY va.last_at DESC`, seq)
	if err != nil {
		return VisitorCard{}, err
	}
	v.UserAgents = []VisitorAgent{}
	for rows.Next() {
		var a VisitorAgent
		if err := rows.Scan(&a.UserAgent, &a.Browser, &a.OS, &a.Device, &a.LastSeen); err != nil {
			rows.Close()
			return VisitorCard{}, err
		}
		v.UserAgents = append(v.UserAgents, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return VisitorCard{}, err
	}
	rows, err = s.reader.QueryContext(ctx, `SELECT ip, country, last_at FROM visitor_addresses WHERE visitor_seq = ? ORDER BY last_at DESC, ip`, seq)
	if err != nil {
		return VisitorCard{}, err
	}
	defer rows.Close()
	v.Addresses = []VisitorAddress{}
	for rows.Next() {
		var a VisitorAddress
		if err := rows.Scan(&a.IP, &a.Country, &a.LastSeen); err != nil {
			return VisitorCard{}, err
		}
		v.Addresses = append(v.Addresses, a)
	}
	return v, rows.Err()
}

// Minute is one minute's events, for Live.
type Minute struct {
	At     int64 `json:"at"`
	Events int64 `json:"events"`
}

// Live is the last 30 minutes, under the filters but not the period.
type Live struct {
	Now     int64      `json:"now"`
	Minutes []Minute   `json:"minutes"`
	Events  []LogEvent `json:"events"`
}

// LiveMinutes is how far back Live looks, and LiveNow how far back its visitors are there now.
const (
	LiveMinutes = 30
	LiveNow     = 5 * time.Minute
	liveEvents  = 50
)

// Live is p's last 30 minutes under f: the visitors of the last five, the events of each minute,
// and the newest events, or those after one.
func (s *Store) Live(ctx context.Context, p Project, f Filter, after []byte) (Live, error) {
	now := s.Now()
	start := now.Truncate(time.Minute).Add(-(LiveMinutes - 1) * time.Minute)
	r := Range{From: start, To: now.Add(time.Second)}
	cond, args := where(p, &r, f, true)
	out := Live{Minutes: make([]Minute, LiveMinutes)}
	for i := range out.Minutes {
		out.Minutes[i].At = start.Add(time.Duration(i) * time.Minute).Unix()
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT (e.at - e.at % 60) m, count(*) FROM events e WHERE `+cond+` GROUP BY m`, args...)
	if err != nil {
		return Live{}, fmt.Errorf("live: %w", err)
	}
	for rows.Next() {
		var at, n int64
		if err := rows.Scan(&at, &n); err != nil {
			rows.Close()
			return Live{}, err
		}
		if i := (at - start.Unix()) / 60; i >= 0 && i < LiveMinutes {
			out.Minutes[i].Events = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Live{}, err
	}
	nowRange := Range{From: now.Add(-LiveNow), To: now.Add(time.Second)}
	nc, nargs := where(p, &nowRange, f, true)
	if err := s.reader.QueryRowContext(ctx, `SELECT count(DISTINCT e.visitor_seq) FROM events e WHERE `+nc, nargs...).Scan(&out.Now); err != nil {
		return Live{}, fmt.Errorf("live: %w", err)
	}
	query := `SELECT ` + logColumns + ` WHERE ` + cond + ` ORDER BY e.id DESC LIMIT ?`
	qargs := append(append([]any{}, args...), liveEvents)
	if after != nil {
		query = `SELECT ` + logColumns + ` WHERE ` + cond + ` AND e.id > ? ORDER BY e.id DESC LIMIT ?`
		qargs = append(append([]any{}, args...), after, liveEvents)
	}
	rows, err = s.reader.QueryContext(ctx, query, qargs...)
	if err != nil {
		return Live{}, fmt.Errorf("live: %w", err)
	}
	if out.Events, err = scanLog(rows); err != nil {
		return Live{}, err
	}
	if err := s.labelled(ctx, p, out.Events); err != nil {
		return Live{}, err
	}
	return out, nil
}
