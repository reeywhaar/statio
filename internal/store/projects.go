package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Projects, their event types and their keys. A project is one user's, and every query here is
// asked with the user, so somebody else's project is not found, as one that never was.

// Retentions are how long a project keeps its events.
const (
	Retention3Months = "3mo"
	Retention1Year   = "1y"
	RetentionForever = "forever"
)

// Palette is how many colors an event type is given from, numbered from 1. The interface has a
// token for each.
const Palette = 12

const (
	projectNameMax = 100
	keyNameMax     = 100
	typeLabelMax   = 50
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)

// Project is a site or an app whose events are counted.
type Project struct {
	Seq       int64  `json:"-"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Retention string `json:"retention"`
	Created   int64  `json:"created"`
	// Badges is the keys of visitor data whose values the pages show as badges under a visitor's
	// id: name, or name and type.
	Badges Keys `json:"visitorBadges"`
}

// Keys is keys of visitor data, kept in one column, separated by commas.
type Keys []string

// Scan reads the column.
func (k *Keys) Scan(v any) error {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case []byte:
		s = string(t)
	}
	*k = Keys{}
	for _, key := range strings.Split(s, ",") {
		if key != "" {
			*k = append(*k, key)
		}
	}
	return nil
}

// DataKey is whether k can name a value of visitor data: 1 to 64 letters, digits, underscores
// and dashes, which a filter can write after visitor.data. with nothing to quote.
func DataKey(k string) bool {
	if k == "" || len(k) > 64 {
		return false
	}
	for _, c := range k {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// badgesMax is how many badges a visitor is shown with at most.
const badgesMax = 5

// Cutoff is the moment before which the project keeps nothing, zero for forever.
func Cutoff(retention string, now time.Time) time.Time {
	switch retention {
	case Retention3Months:
		return now.AddDate(0, -3, 0)
	case Retention1Year:
		return now.AddDate(-1, 0, 0)
	}
	return time.Time{}
}

func checkRetention(r string) error {
	switch r {
	case Retention3Months, Retention1Year, RetentionForever:
		return nil
	}
	return Invalid("A project keeps its events for 3mo, 1y or forever.")
}

func checkName(raw string, max int, what string) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "" || len([]rune(name)) > max:
		return "", Invalid("%s is 1 to %d characters.", what, max)
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", Invalid("%s is one line.", what)
	}
	return name, nil
}

// ProjectSummary is a project as the list of them shows it: with its last 30 days, people's.
type ProjectSummary struct {
	Project
	Visitors int64 `json:"visitors"`
	Events   int64 `json:"events"`
	// Daily is the visitors of each of the 30 UTC days to today's, the oldest first: the list's
	// small chart. Only the list carries it.
	Daily []int64 `json:"daily,omitempty"`
}

// dailyDays is how many days a project's small chart covers, today's included.
const dailyDays = 30

// liveTypes keeps a project's counts to its types that are not deleted.
const liveTypes = ` AND type_seq IN (SELECT seq FROM event_types WHERE project_seq = p.seq AND deleted_at = 0)`

const summaryQuery = `
	SELECT p.seq, p.id, p.name, p.retention, p.created_at, p.visitor_badges,
		(SELECT count(DISTINCT visitor_seq) FROM events WHERE project_seq = p.seq AND id >= ? AND bot = 0` + liveTypes + `),
		(SELECT count(*) FROM events WHERE project_seq = p.seq AND id >= ? AND bot = 0` + liveTypes + `)
	FROM projects p WHERE p.user_id = ? AND p.deleted_at = 0`

// Projects is a user's projects, by name.
func (s *Store) Projects(ctx context.Context, userID string) ([]ProjectSummary, error) {
	since := idBound(s.Now().AddDate(0, 0, -30))
	rows, err := s.reader.QueryContext(ctx, summaryQuery+` ORDER BY p.name COLLATE NOCASE`, since, since, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectSummary{}
	for rows.Next() {
		var p ProjectSummary
		if err := rows.Scan(&p.Seq, &p.ID, &p.Name, &p.Retention, &p.Created, &p.Badges, &p.Visitors, &p.Events); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range out {
		if out[i].Daily, err = s.daily(ctx, out[i].Project); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// daily is p's people of each of the last dailyDays UTC days, today's last.
func (s *Store) daily(ctx context.Context, p Project) ([]int64, error) {
	now := s.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -(dailyDays - 1))
	rows, err := s.reader.QueryContext(ctx, `SELECT (at - ?) / 86400, count(DISTINCT visitor_seq) FROM events
		WHERE project_seq = ? AND id >= ? AND bot = 0
		AND type_seq IN (SELECT seq FROM event_types WHERE project_seq = ? AND deleted_at = 0)
		GROUP BY 1`, start.Unix(), p.Seq, idBound(start), p.Seq)
	if err != nil {
		return nil, fmt.Errorf("daily: %w", err)
	}
	defer rows.Close()
	out := make([]int64, dailyDays)
	for rows.Next() {
		var day, n int64
		if err := rows.Scan(&day, &n); err != nil {
			return nil, err
		}
		if day >= 0 && day < dailyDays {
			out[day] = n
		}
	}
	return out, rows.Err()
}

// Summary is one of a user's projects, as the list of them shows it.
func (s *Store) Summary(ctx context.Context, userID, id string) (ProjectSummary, error) {
	since := idBound(s.Now().AddDate(0, 0, -30))
	var p ProjectSummary
	err := s.reader.QueryRowContext(ctx, summaryQuery+` AND p.id = ?`, since, since, userID, id).
		Scan(&p.Seq, &p.ID, &p.Name, &p.Retention, &p.Created, &p.Badges, &p.Visitors, &p.Events)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectSummary{}, NotFound("There is no such project.")
	}
	return p, err
}

// Project is one of a user's projects.
func (s *Store) Project(ctx context.Context, userID, id string) (Project, error) {
	var p Project
	err := s.reader.QueryRowContext(ctx, `SELECT seq, id, name, retention, created_at, visitor_badges FROM projects WHERE id = ? AND user_id = ? AND deleted_at = 0`, id, userID).
		Scan(&p.Seq, &p.ID, &p.Name, &p.Retention, &p.Created, &p.Badges)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, NotFound("There is no such project.")
	}
	return p, err
}

func projectNameTaken(ctx context.Context, q queryer, userID, name, except string) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM projects WHERE user_id = ? AND deleted_at = 0 AND name = ? COLLATE NOCASE AND id != ?`, userID, name, except).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return Conflict("You have a project called %s already.", name)
	}
	return nil
}

// CreateProject makes a project of a user's.
func (s *Store) CreateProject(ctx context.Context, userID, name, retention string) (Project, error) {
	name, err := checkName(name, projectNameMax, "A project's name")
	if err != nil {
		return Project{}, err
	}
	if retention == "" {
		retention = RetentionForever
	}
	if err := checkRetention(retention); err != nil {
		return Project{}, err
	}
	p := Project{ID: NewID("p_"), Name: name, Retention: retention, Created: unix(s.Now()), Badges: Keys{}}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := projectNameTaken(ctx, tx, userID, name, ""); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO projects (id, user_id, name, retention, created_at) VALUES (?, ?, ?, ?, ?)`,
			p.ID, userID, p.Name, p.Retention, p.Created)
		if err != nil {
			return err
		}
		p.Seq, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return Project{}, err
	}
	s.changed()
	return p, nil
}

// UpdateProject renames a project, changes its retention or the badges a visitor is shown with;
// nil leaves each as it is.
func (s *Store) UpdateProject(ctx context.Context, userID, id string, name, retention *string, badges *[]string) (Project, error) {
	var p Project
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT seq, id, name, retention, created_at, visitor_badges FROM projects WHERE id = ? AND user_id = ? AND deleted_at = 0`, id, userID).
			Scan(&p.Seq, &p.ID, &p.Name, &p.Retention, &p.Created, &p.Badges)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("There is no such project.")
		}
		if err != nil {
			return err
		}
		if name != nil {
			if p.Name, err = checkName(*name, projectNameMax, "A project's name"); err != nil {
				return err
			}
			if err := projectNameTaken(ctx, tx, userID, p.Name, p.ID); err != nil {
				return err
			}
		}
		if retention != nil {
			if err := checkRetention(*retention); err != nil {
				return err
			}
			p.Retention = *retention
		}
		if badges != nil {
			keys := Keys{}
			for _, k := range *badges {
				k = strings.TrimSpace(k)
				if !DataKey(k) {
					return Invalid("A key of visitor data is 1 to 64 letters, digits, underscores and dashes, which %q is not.", k)
				}
				if !slices.Contains(keys, k) {
					keys = append(keys, k)
				}
			}
			if len(keys) > badgesMax {
				return Invalid("A visitor shows %d badges at most.", badgesMax)
			}
			p.Badges = keys
		}
		_, err = tx.ExecContext(ctx, `UPDATE projects SET name = ?, retention = ?, visitor_badges = ? WHERE seq = ?`,
			p.Name, p.Retention, strings.Join(p.Badges, ","), p.Seq)
		return err
	})
	if err != nil {
		return Project{}, err
	}
	s.changed()
	if retention != nil {
		s.wakeSweep()
	}
	return p, nil
}

// DeleteProject takes a project away at once, and its keys with it, so nothing more arrives; its
// events and visitors go in batches after, by the sweep.
func (s *Store) DeleteProject(ctx context.Context, userID, id string) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var seq int64
		err := tx.QueryRowContext(ctx, `SELECT seq FROM projects WHERE id = ? AND user_id = ? AND deleted_at = 0`, id, userID).Scan(&seq)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("There is no such project.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET deleted_at = ? WHERE seq = ?`, unix(s.Now()), seq); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM keys WHERE project_seq = ?`, seq)
		return err
	})
	if err == nil {
		s.changed()
		s.wakeSweep()
	}
	return err
}

// Older is how many of a project's events a retention would delete now: what a dialog says before
// a shorter one is saved.
func (s *Store) Older(ctx context.Context, p Project, retention string) (int64, error) {
	if err := checkRetention(retention); err != nil {
		return 0, err
	}
	cutoff := Cutoff(retention, s.Now())
	if cutoff.IsZero() {
		return 0, nil
	}
	var n int64
	err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE project_seq = ? AND id < ?`, p.Seq, idBound(cutoff)).Scan(&n)
	return n, err
}

// EventType is a kind of event a project counts.
type EventType struct {
	Seq       int64  `json:"-"`
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Label     string `json:"label"`
	Color     int    `json:"color"`
	Created   int64  `json:"created"`
	Events    int64  `json:"events"`
	LastEvent int64  `json:"lastEvent"`
}

// Types is a project's event types, in the order its owner put them, which is the dashboard's,
// those never arranged after in the order they were made. With counts, each type's events and
// when the last arrived.
func (s *Store) Types(ctx context.Context, p Project, counts bool) ([]EventType, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT seq, id, slug, label, color, created_at FROM event_types WHERE project_seq = ? AND deleted_at = 0
		ORDER BY position IS NULL, position, seq`, p.Seq)
	if err != nil {
		return nil, err
	}
	out := []EventType{}
	for rows.Next() {
		var t EventType
		if err := rows.Scan(&t.Seq, &t.ID, &t.Slug, &t.Label, &t.Color, &t.Created); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil || !counts {
		return out, err
	}
	// One read through the project's events for every type, rather than one a type.
	rows, err = s.reader.QueryContext(ctx, `SELECT type_seq, count(*), max(at) FROM events WHERE project_seq = ? GROUP BY type_seq`, p.Seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bySeq := map[int64]*EventType{}
	for i := range out {
		bySeq[out[i].Seq] = &out[i]
	}
	for rows.Next() {
		var seq, n, last int64
		if err := rows.Scan(&seq, &n, &last); err != nil {
			return nil, err
		}
		if t := bySeq[seq]; t != nil {
			t.Events, t.LastEvent = n, last
		}
	}
	return out, rows.Err()
}

func (s *Store) eventType(ctx context.Context, q queryer, p Project, id string) (EventType, error) {
	var t EventType
	err := q.QueryRowContext(ctx, `SELECT seq, id, slug, label, color, created_at FROM event_types WHERE id = ? AND project_seq = ? AND deleted_at = 0`, id, p.Seq).
		Scan(&t.Seq, &t.ID, &t.Slug, &t.Label, &t.Color, &t.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return EventType{}, NotFound("There is no such event type.")
	}
	return t, err
}

func checkSlug(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	if !slugPattern.MatchString(slug) {
		return "", Invalid("A slug is 1 to 64 of a-z, 0-9, _, - and ., starting with a letter or a digit: as pageview, play or like.")
	}
	return slug, nil
}

func checkColor(c int) error {
	if c < 1 || c > Palette {
		return Invalid("A color is a number from 1 to %d.", Palette)
	}
	return nil
}

func slugTaken(ctx context.Context, q queryer, p Project, slug, except string) error {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM event_types WHERE project_seq = ? AND deleted_at = 0 AND slug = ? AND id != ?`, p.Seq, slug, except).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return Conflict("This project has an event type %s already.", slug)
	}
	return nil
}

// CreateType adds an event type to a project. A color of 0 is the first no other type of the
// project has.
func (s *Store) CreateType(ctx context.Context, p Project, slug, label string, color int) (EventType, error) {
	slug, err := checkSlug(slug)
	if err != nil {
		return EventType{}, err
	}
	if label, err = checkName(label, typeLabelMax, "A label"); err != nil {
		return EventType{}, err
	}
	if color != 0 {
		if err := checkColor(color); err != nil {
			return EventType{}, err
		}
	}
	t := EventType{ID: NewID("ty_"), Slug: slug, Label: label, Color: color, Created: unix(s.Now())}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := slugTaken(ctx, tx, p, slug, ""); err != nil {
			return err
		}
		if t.Color == 0 {
			used := map[int]bool{}
			rows, err := tx.QueryContext(ctx, `SELECT color FROM event_types WHERE project_seq = ? AND deleted_at = 0`, p.Seq)
			if err != nil {
				return err
			}
			for rows.Next() {
				var c int
				if err := rows.Scan(&c); err != nil {
					rows.Close()
					return err
				}
				used[c] = true
			}
			rows.Close()
			t.Color = 1
			for c := Palette; c >= 1; c-- {
				if !used[c] {
					t.Color = c
				}
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO event_types (id, project_seq, slug, label, color, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			t.ID, p.Seq, t.Slug, t.Label, t.Color, t.Created)
		if err != nil {
			return err
		}
		t.Seq, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return EventType{}, err
	}
	s.changed()
	return t, nil
}

// UpdateType changes an event type's slug, label or color; nil leaves one as it is. Its events
// stay its own under a new slug.
func (s *Store) UpdateType(ctx context.Context, p Project, id string, slug, label *string, color *int) (EventType, error) {
	var t EventType
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		if t, err = s.eventType(ctx, tx, p, id); err != nil {
			return err
		}
		if slug != nil {
			if t.Slug, err = checkSlug(*slug); err != nil {
				return err
			}
			if err := slugTaken(ctx, tx, p, t.Slug, t.ID); err != nil {
				return err
			}
		}
		if label != nil {
			if t.Label, err = checkName(*label, typeLabelMax, "A label"); err != nil {
				return err
			}
		}
		if color != nil {
			if err := checkColor(*color); err != nil {
				return err
			}
			t.Color = *color
		}
		_, err = tx.ExecContext(ctx, `UPDATE event_types SET slug = ?, label = ?, color = ? WHERE seq = ?`, t.Slug, t.Label, t.Color, t.Seq)
		return err
	})
	if err != nil {
		return EventType{}, err
	}
	s.changed()
	return t, nil
}

// DeleteType takes an event type away at once, freeing its slug; its events go in batches after,
// by the sweep.
func (s *Store) DeleteType(ctx context.Context, p Project, id string) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE event_types SET deleted_at = ? WHERE id = ? AND project_seq = ? AND deleted_at = 0`, unix(s.Now()), id, p.Seq)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such event type.")
	}
	s.changed()
	s.wakeSweep()
	return nil
}

// SetTypeOrder puts p's event types in the order given, by id: the listed ones first, then the
// others as they were.
func (s *Store) SetTypeOrder(ctx context.Context, p Project, order []string) error {
	types, err := s.Types(ctx, p, false)
	if err != nil {
		return err
	}
	if len(order) == 0 {
		return Invalid("List the event types in their new order.")
	}
	theirs := map[string]bool{}
	for _, t := range types {
		theirs[t.ID] = true
	}
	listed := map[string]bool{}
	for _, id := range order {
		switch {
		case !theirs[id]:
			return NotFound("This project has no event type %s.", id)
		case listed[id]:
			return Invalid("Each event type is listed once.")
		}
		listed[id] = true
	}
	next := append([]string{}, order...)
	for _, t := range types {
		if !listed[t.ID] {
			next = append(next, t.ID)
		}
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		for i, id := range next {
			if _, err := tx.ExecContext(ctx, `UPDATE event_types SET position = ? WHERE id = ? AND project_seq = ?`, i, id, p.Seq); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.changed()
	return nil
}

// A key is statio_key_, an id, _, and a secret, as a token is.
const keyPrefix = "statio_key_"

// Key is what a site's server sends events with.
type Key struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"lastUsed"`
}

// Keys is a project's keys, newest first.
func (s *Store) Keys(ctx context.Context, p Project) ([]Key, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT id, name, created_at, last_used_at FROM keys WHERE project_seq = ? ORDER BY created_at DESC, id`, p.Seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Key{}
	for rows.Next() {
		var k Key
		if err := rows.Scan(&k.ID, &k.Name, &k.Created, &k.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// CreateKey makes a key for a project, and returns it with its whole text, which is never
// available again.
func (s *Store) CreateKey(ctx context.Context, p Project, name string) (Key, string, error) {
	name, err := checkName(name, keyNameMax, "A key's name")
	if err != nil {
		return Key{}, "", err
	}
	k := Key{ID: NewID("k_"), Name: name, Created: unix(s.Now())}
	secret := Secret()
	_, err = s.writer.ExecContext(ctx, `INSERT INTO keys (id, project_seq, name, digest, created_at) VALUES (?, ?, ?, ?, ?)`,
		k.ID, p.Seq, k.Name, Digest(secret), k.Created)
	if isUnique(err) {
		return Key{}, "", Conflict("This project has a key named %s already.", name)
	}
	if err != nil {
		return Key{}, "", err
	}
	s.changed()
	return k, keyPrefix + strings.TrimPrefix(k.ID, "k_") + "_" + secret, nil
}

// AddKey keeps a key whose whole text is given, rather than one made here: the demo's, which its
// sample site is told in its environment.
func (s *Store) AddKey(ctx context.Context, p Project, name, text string) (Key, error) {
	hexID, secret, ok := splitSecret(text, keyPrefix)
	if !ok {
		return Key{}, Invalid("A key is statio_key_, 12 hex characters, _, and a secret.")
	}
	k := Key{ID: "k_" + hexID, Name: name, Created: unix(s.Now())}
	_, err := s.writer.ExecContext(ctx, `INSERT INTO keys (id, project_seq, name, digest, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`, k.ID, p.Seq, k.Name, Digest(secret), k.Created)
	if err != nil {
		return Key{}, err
	}
	s.changed()
	return k, nil
}

// DeleteKey ends a project's key at once.
func (s *Store) DeleteKey(ctx context.Context, p Project, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM keys WHERE id = ? AND project_seq = ?`, id, p.Seq)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NotFound("There is no such key; it may have been deleted already.")
	}
	s.changed()
	return nil
}

// IsKey reports whether text is shaped as a key, whether or not it is one that works.
func IsKey(text string) bool {
	_, _, ok := splitSecret(text, keyPrefix)
	return ok
}

// VerifyKey is the project a key's text sends events to, if it is a key that works, and notes
// its use, to the minute.
func (s *Store) VerifyKey(ctx context.Context, text string) (Project, bool, error) {
	hexID, secret, ok := splitSecret(text, keyPrefix)
	if !ok {
		return Project{}, false, nil
	}
	var (
		p        Project
		digest   string
		lastUsed int64
	)
	err := s.reader.QueryRowContext(ctx, `SELECT k.digest, k.last_used_at, p.seq, p.id, p.name, p.retention, p.created_at, p.visitor_badges
		FROM keys k JOIN projects p ON p.seq = k.project_seq WHERE k.id = ? AND p.deleted_at = 0`, "k_"+hexID).
		Scan(&digest, &lastUsed, &p.Seq, &p.ID, &p.Name, &p.Retention, &p.Created, &p.Badges)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, false, nil
	}
	if err != nil {
		return Project{}, false, err
	}
	if !sameDigest(digest, Digest(secret)) {
		return Project{}, false, nil
	}
	now := unix(s.Now())
	if now-lastUsed >= int64(usedEvery/time.Second) {
		s.writer.ExecContext(ctx, `UPDATE keys SET last_used_at = ? WHERE id = ?`, now, "k_"+hexID)
	}
	return p, true, nil
}
