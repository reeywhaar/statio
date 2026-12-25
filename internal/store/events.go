package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// addressesKept is how many addresses a visitor keeps, the latest: a bot is one visitor from
// whatever address, and would otherwise keep every one it ever came from.
const addressesKept = 20

// TypeBySlug is a project's event type of this slug, and whether there is one.
func (s *Store) TypeBySlug(ctx context.Context, p Project, slug string) (EventType, bool, error) {
	var t EventType
	err := s.reader.QueryRowContext(ctx, `SELECT seq, id, slug, label, color, created_at FROM event_types WHERE project_seq = ? AND slug = ? AND deleted_at = 0`, p.Seq, slug).
		Scan(&t.Seq, &t.ID, &t.Slug, &t.Label, &t.Color, &t.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return EventType{}, false, nil
	}
	return t, err == nil, err
}

// Campaign is the utm_* parameters of the address an event was for.
type Campaign struct {
	Source  string `json:"source"`
	Medium  string `json:"medium"`
	Name    string `json:"campaign"`
	Term    string `json:"term"`
	Content string `json:"content"`
}

// Empty is a campaign with nothing in it.
func (c Campaign) Empty() bool { return c == Campaign{} }

// UserAgent is a user agent as it came, and what it was taken for.
type UserAgent struct {
	Value   string
	Browser string
	OS      string
	Device  string
	Bot     bool
}

// NewEvent is an event as it arrived, read and checked: what Record writes. See docs/events.md.
type NewEvent struct {
	Type    EventType
	Name    string
	Link    string
	Tag     string
	Visitor string
	Bot     bool
	IP      string
	Country string
	// Referrer is "" for none; ReferrerHost is its host.
	Referrer     string
	ReferrerHost string
	Campaign     Campaign
	UserAgent    UserAgent
	Language     string
	// Data is what the site says of the visitor: a key's value, or nil to take the key away.
	Data map[string]*string
	// At is when it happened, for the demo's invented past; zero is now, as every site's is.
	At time.Time
}

// Record writes an event, and what it says of its visitor, in one transaction, and returns the
// event's id.
func (s *Store) Record(ctx context.Context, p Project, e NewEvent) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = s.record(ctx, tx, p, e)
		return err
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	s.changed()
	return id, nil
}

// RecordMany writes events in one transaction: the demo's invented past, which would take minutes
// an event a transaction.
func (s *Store) RecordMany(ctx context.Context, p Project, events []NewEvent) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for _, e := range events {
			if _, err := s.record(ctx, tx, p, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.changed()
	}
	return err
}

// eventID is a UUIDv7 of the moment at, or for zero of the store's clock: its first 48 bits the
// millisecond, which is what a period's events are found by, and what an event's at is read from.
//
// Ids made of the clock never go back: within one millisecond, or when the clock does, the next
// takes the last one's millisecond and the next count in the 12 bits after it, so events sort as
// they arrived. An invented past is given its own moments, and keeps them.
func (s *Store) eventID(at time.Time) uuid.UUID {
	var id uuid.UUID
	rand.Read(id[6:])
	var ms int64
	if at.IsZero() {
		s.idMu.Lock()
		ms = s.Now().UnixMilli()
		if ms <= s.lastMs {
			ms, s.seq = s.lastMs, s.seq+1
			if s.seq > 0xfff {
				ms, s.seq = ms+1, 0
			}
		} else {
			// Room left above it for the millisecond's later events.
			s.seq = uint16(id[6])<<4&0x7f0 | uint16(id[7])>>4
		}
		s.lastMs = ms
		id[6], id[7] = byte(s.seq>>8), byte(s.seq)
		s.idMu.Unlock()
	} else {
		ms = at.UnixMilli()
	}
	id[0], id[1], id[2], id[3], id[4], id[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	id[6] = id[6]&0x0f | 0x70
	id[8] = id[8]&0x3f | 0x80
	return id
}

// idBound is the lowest id of the second t: a period's events are those from its start's bound
// to its end's.
func idBound(t time.Time) []byte {
	ms := t.Unix() * 1000
	b := make([]byte, 16)
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	return b
}

func (s *Store) record(ctx context.Context, tx *sql.Tx, p Project, e NewEvent) (uuid.UUID, error) {
	id := s.eventID(e.At)
	at := int64(binary.BigEndian.Uint64(append([]byte{0, 0}, id[:6]...))) / 1000
	name, err := intern(ctx, tx, `INSERT INTO names (project_seq, value) VALUES (?, ?) ON CONFLICT (project_seq, value) DO UPDATE SET value = excluded.value RETURNING seq`, p.Seq, e.Name)
	if err != nil {
		return uuid.UUID{}, err
	}
	var tag, link, referrer, campaign, agent sql.NullInt64
	if e.Tag != "" {
		if tag, err = internNull(ctx, tx, `INSERT INTO tags (project_seq, value) VALUES (?, ?) ON CONFLICT (project_seq, value) DO UPDATE SET value = excluded.value RETURNING seq`, p.Seq, e.Tag); err != nil {
			return uuid.UUID{}, err
		}
	}
	if e.Link != "" {
		if link, err = internNull(ctx, tx, `INSERT INTO links (project_seq, value) VALUES (?, ?) ON CONFLICT (project_seq, value) DO UPDATE SET value = excluded.value RETURNING seq`, p.Seq, e.Link); err != nil {
			return uuid.UUID{}, err
		}
	}
	if e.Referrer != "" {
		if referrer, err = internNull(ctx, tx, `INSERT INTO referrers (url, host) VALUES (?, ?) ON CONFLICT (url) DO UPDATE SET host = excluded.host RETURNING seq`, e.Referrer, e.ReferrerHost); err != nil {
			return uuid.UUID{}, err
		}
	}
	if !e.Campaign.Empty() {
		c := e.Campaign
		if campaign, err = internNull(ctx, tx, `INSERT INTO campaigns (source, medium, name, term, content) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (source, medium, name, term, content) DO UPDATE SET source = excluded.source RETURNING seq`, c.Source, c.Medium, c.Name, c.Term, c.Content); err != nil {
			return uuid.UUID{}, err
		}
	}
	if e.UserAgent.Value != "" {
		// Parsed once, when first seen: a user agent already here keeps what it was taken for.
		u := e.UserAgent
		if agent, err = internNull(ctx, tx, `INSERT INTO user_agents (value, browser, os, device, bot) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (value) DO UPDATE SET value = excluded.value RETURNING seq`, u.Value, u.Browser, u.OS, u.Device, u.Bot); err != nil {
			return uuid.UUID{}, err
		}
	}

	// An id merged into another visitor's is theirs: the event goes to them.
	who := e.Visitor
	if err := tx.QueryRowContext(ctx, `SELECT v.uuid FROM visitor_ids i JOIN visitors v ON v.seq = i.visitor_seq
		WHERE i.project_seq = ? AND i.uuid = ?`, p.Seq, e.Visitor).Scan(&who); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return uuid.UUID{}, err
	}
	// Where they came from is where their first visit came from, nowhere for a direct one: a
	// later visit from somewhere changes nothing, and one from before, sent since, is the first.
	var visitor int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO visitors (project_seq, uuid, bot, first_at, last_at, referrer_seq, campaign_seq, language, country)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (project_seq, uuid) DO UPDATE SET
			first_at = min(visitors.first_at, excluded.first_at),
			last_at = max(visitors.last_at, excluded.last_at),
			referrer_seq = CASE WHEN excluded.first_at < visitors.first_at THEN excluded.referrer_seq ELSE visitors.referrer_seq END,
			campaign_seq = CASE WHEN excluded.first_at < visitors.first_at THEN excluded.campaign_seq ELSE visitors.campaign_seq END,
			language = CASE WHEN excluded.language != '' THEN excluded.language ELSE visitors.language END,
			country = CASE WHEN excluded.country != '' THEN excluded.country ELSE visitors.country END
		RETURNING seq`,
		p.Seq, who, e.Bot, at, at, referrer, campaign, e.Language, e.Country).Scan(&visitor); err != nil {
		return uuid.UUID{}, err
	}
	if e.IP != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO visitor_addresses (visitor_seq, ip, country, last_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (visitor_seq, ip) DO UPDATE SET country = excluded.country, last_at = max(last_at, excluded.last_at)`, visitor, e.IP, e.Country, at); err != nil {
			return uuid.UUID{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM visitor_addresses WHERE visitor_seq = ? AND ip NOT IN
			(SELECT ip FROM visitor_addresses WHERE visitor_seq = ? ORDER BY last_at DESC, ip LIMIT ?)`, visitor, visitor, addressesKept); err != nil {
			return uuid.UUID{}, err
		}
	}
	// A key's newest value is kept: an event older than the value it has, a history sent later,
	// changes nothing.
	for key, value := range e.Data {
		if value == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM visitor_data WHERE visitor_seq = ? AND key = ? AND at <= ?`, visitor, key, at); err != nil {
				return uuid.UUID{}, err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO visitor_data (visitor_seq, key, value, at) VALUES (?, ?, ?, ?)
			ON CONFLICT (visitor_seq, key) DO UPDATE SET value = excluded.value, at = excluded.at WHERE excluded.at >= visitor_data.at`,
			visitor, key, *value, at); err != nil {
			return uuid.UUID{}, err
		}
	}
	if agent.Valid {
		if _, err := tx.ExecContext(ctx, `INSERT INTO visitor_agents (visitor_seq, agent_seq, last_at) VALUES (?, ?, ?)
			ON CONFLICT (visitor_seq, agent_seq) DO UPDATE SET last_at = max(last_at, excluded.last_at)`, visitor, agent, at); err != nil {
			return uuid.UUID{}, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events (id, project_seq, at, type_seq, visitor_seq, bot, name_seq, tag_seq, link_seq, referrer_seq, campaign_seq, agent_seq, ip, country)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id[:], p.Seq, at, e.Type.Seq, visitor, e.Bot, name, tag, link, referrer, campaign, agent, e.IP, e.Country)
	return id, err
}

func intern(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	var seq int64
	err := tx.QueryRowContext(ctx, query, args...).Scan(&seq)
	return seq, err
}

func internNull(ctx context.Context, tx *sql.Tx, query string, args ...any) (sql.NullInt64, error) {
	seq, err := intern(ctx, tx, query, args...)
	return sql.NullInt64{Int64: seq, Valid: err == nil}, err
}

// DeleteEvent deletes one of p's events, one sent by mistake. Its visitor is seen first and last
// when their other events were, and came from where the first of them did; one with none left
// goes with it, their addresses, user agents and data too. The strings it alone named stay until a sweep that deletes the project's events.
func (s *Store) DeleteEvent(ctx context.Context, p Project, id []byte) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var visitor int64
		err := tx.QueryRowContext(ctx, `DELETE FROM events WHERE id = ? AND project_seq = ? RETURNING visitor_seq`, id, p.Seq).Scan(&visitor)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("This project has no such event.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM visitors WHERE seq = ?1 AND NOT EXISTS (SELECT 1 FROM events WHERE visitor_seq = ?1)`, visitor); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE visitors SET
			first_at = (SELECT min(at) FROM events WHERE visitor_seq = ?1),
			last_at = (SELECT max(at) FROM events WHERE visitor_seq = ?1),
			referrer_seq = (SELECT referrer_seq FROM events WHERE visitor_seq = ?1 ORDER BY at, id LIMIT 1),
			campaign_seq = (SELECT campaign_seq FROM events WHERE visitor_seq = ?1 ORDER BY at, id LIMIT 1)
			WHERE seq = ?1`, visitor)
		return err
	})
	if err != nil {
		return err
	}
	s.changed()
	return nil
}

// EventChange is what a change makes of the events it picks: a name, a link or a tag, each nil to
// keep, and a link or a tag "" to take away.
type EventChange struct {
	Name, Link, Tag *string
}

// ChangeEvents sets the name, link or tag of p's events in r under f, a site's mistake put right,
// and says how many there were; dry, it only counts them. The rest of each event stays as it was:
// its id, moment, type, visitor, address and user agent. A string no event names any more stays
// until a sweep that deletes the project's events.
func (s *Store) ChangeEvents(ctx context.Context, p Project, r Range, f Filter, c EventChange, dry bool) (int64, error) {
	cond, args := where(p, &r, f, true)
	var n int64
	if dry {
		err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM events e WHERE `+cond, args...).Scan(&n)
		return n, err
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var set []string
		var values []any
		for _, col := range []struct {
			column, table string
			value         *string
		}{{"name_seq", "names", c.Name}, {"link_seq", "links", c.Link}, {"tag_seq", "tags", c.Tag}} {
			switch {
			case col.value == nil:
			case *col.value == "":
				set = append(set, col.column+" = NULL")
			default:
				seq, err := intern(ctx, tx, `INSERT INTO `+col.table+` (project_seq, value) VALUES (?, ?)
					ON CONFLICT (project_seq, value) DO UPDATE SET value = excluded.value RETURNING seq`, p.Seq, *col.value)
				if err != nil {
					return err
				}
				set = append(set, col.column+" = ?")
				values = append(values, seq)
			}
		}
		if len(set) == 0 {
			return Invalid("A change sets name, link or tag.")
		}
		res, err := tx.ExecContext(ctx, `UPDATE events AS e SET `+strings.Join(set, ", ")+` WHERE `+cond, append(values, args...)...)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	if n > 0 {
		s.changed()
	}
	return n, nil
}
