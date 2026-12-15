package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"statio/internal/rdap"
)

// sweepBatch is how many rows a sweep deletes in one transaction, so events go on arriving
// between them. See docs/storage.md.
const sweepBatch = 10000

// Swept is what one sweep deleted.
type Swept struct {
	Events   int64
	Visitors int64
	Projects int64
}

// Sweep deletes what retention, deleted projects and deleted types leave behind: events older
// than their project keeps, every event of a deleted project or type, then the visitors with no
// event left, with their addresses and user agents, and the strings no event names.
func (s *Store) Sweep(ctx context.Context) (Swept, error) {
	var out Swept
	rows, err := s.reader.QueryContext(ctx, `SELECT seq, retention, deleted_at FROM projects`)
	if err != nil {
		return out, err
	}
	type project struct {
		seq       int64
		retention string
		deleted   bool
	}
	var projects []project
	for rows.Next() {
		var (
			p       project
			deleted int64
		)
		if err := rows.Scan(&p.seq, &p.retention, &deleted); err != nil {
			rows.Close()
			return out, err
		}
		p.deleted = deleted != 0
		projects = append(projects, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	now := s.Now()
	for _, p := range projects {
		var (
			n   int64
			err error
		)
		switch cutoff := Cutoff(p.retention, now); {
		case p.deleted:
			n, err = s.deleteBatched(ctx, `DELETE FROM events WHERE project_seq = ? AND id IN (SELECT id FROM events WHERE project_seq = ? LIMIT ?)`, p.seq, p.seq)
		case !cutoff.IsZero():
			n, err = s.deleteBatched(ctx, `DELETE FROM events WHERE project_seq = ? AND id IN (SELECT id FROM events WHERE project_seq = ? AND id < ? LIMIT ?)`, p.seq, p.seq, idBound(cutoff))
		}
		if err != nil {
			return out, fmt.Errorf("sweep a project's events: %w", err)
		}
		gone := n
		var deletedTypes int
		if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM event_types WHERE project_seq = ? AND deleted_at != 0`, p.seq).Scan(&deletedTypes); err != nil {
			return out, err
		}
		if deletedTypes > 0 {
			n, err = s.deleteBatched(ctx, `DELETE FROM events WHERE project_seq = ? AND id IN (SELECT e.id FROM events e JOIN event_types t ON t.seq = e.type_seq
				WHERE e.project_seq = ? AND t.deleted_at != 0 LIMIT ?)`, p.seq, p.seq)
			if err != nil {
				return out, fmt.Errorf("sweep a deleted type's events: %w", err)
			}
			gone += n
			if _, err := s.writer.ExecContext(ctx, `DELETE FROM event_types WHERE project_seq = ? AND deleted_at != 0
				AND seq NOT IN (SELECT type_seq FROM events WHERE project_seq = ?)`, p.seq, p.seq); err != nil {
				return out, err
			}
		}
		out.Events += gone
		if gone > 0 {
			n, err = s.deleteBatched(ctx, `DELETE FROM visitors WHERE seq IN (SELECT v.seq FROM visitors v WHERE v.project_seq = ?
				AND NOT EXISTS (SELECT 1 FROM events WHERE visitor_seq = v.seq) LIMIT ?)`, p.seq)
			if err != nil {
				return out, fmt.Errorf("sweep visitors: %w", err)
			}
			out.Visitors += n
			// NOT IN reads the events once, where NOT EXISTS would read them for every string.
			for table, column := range map[string]string{"names": "name_seq", "tags": "tag_seq", "links": "link_seq"} {
				if _, err := s.writer.ExecContext(ctx, `DELETE FROM `+table+` WHERE project_seq = ? AND seq NOT IN
					(SELECT `+column+` FROM events WHERE project_seq = ? AND `+column+` IS NOT NULL)`, p.seq, p.seq); err != nil {
					return out, fmt.Errorf("sweep %s: %w", table, err)
				}
			}
		}
		if p.deleted {
			var left int
			if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE project_seq = ?`, p.seq).Scan(&left); err != nil {
				return out, err
			}
			if left == 0 {
				if _, err := s.writer.ExecContext(ctx, `DELETE FROM projects WHERE seq = ?`, p.seq); err != nil {
					return out, err
				}
				out.Projects++
			}
		}
	}
	if out.Events > 0 || out.Visitors > 0 {
		if err := s.sweepShared(ctx); err != nil {
			return out, err
		}
		s.changed()
	}
	return out, nil
}

// sweepShared deletes the referrers, campaigns and user agents no event and no visitor names:
// what every project shares, read through once rather than asked of each row.
func (s *Store) sweepShared(ctx context.Context) error {
	for _, q := range []string{
		`DELETE FROM referrers WHERE seq NOT IN (SELECT referrer_seq FROM events WHERE referrer_seq IS NOT NULL)
			AND seq NOT IN (SELECT referrer_seq FROM visitors WHERE referrer_seq IS NOT NULL)`,
		`DELETE FROM campaigns WHERE seq NOT IN (SELECT campaign_seq FROM events WHERE campaign_seq IS NOT NULL)
			AND seq NOT IN (SELECT campaign_seq FROM visitors WHERE campaign_seq IS NOT NULL)`,
		`DELETE FROM user_agents WHERE seq NOT IN (SELECT agent_seq FROM events WHERE agent_seq IS NOT NULL)
			AND seq NOT IN (SELECT agent_seq FROM visitor_agents)`,
	} {
		if _, err := s.writer.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("sweep what projects share: %w", err)
		}
	}
	return nil
}

// deleteBatched runs a delete whose last parameter is its batch's size until a batch deletes
// fewer, each its own transaction, and says how many went.
func (s *Store) deleteBatched(ctx context.Context, query string, args ...any) (int64, error) {
	var total int64
	for {
		res, err := s.writer.ExecContext(ctx, query, append(append([]any{}, args...), sweepBatch)...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n < sweepBatch || ctx.Err() != nil {
			return total, ctx.Err()
		}
	}
}

// Networks is what registries said of these addresses, as far as anybody asked. See
// internal/rdap, whose cache this is.
func (s *Store) Networks(ctx context.Context, ips []string) (map[string]rdap.Network, error) {
	out := map[string]rdap.Network{}
	if len(ips) == 0 {
		return out, nil
	}
	args := make([]any, len(ips))
	for i, ip := range ips {
		args[i] = ip
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT ip, owner, name, ip_range, country, failed, fetched_at FROM networks
		WHERE ip IN (?`+strings.Repeat(", ?", len(ips)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			n  rdap.Network
			at int64
		)
		if err := rows.Scan(&n.IP, &n.Owner, &n.Name, &n.Range, &n.Country, &n.Failed, &at); err != nil {
			return nil, err
		}
		n.FetchedAt = time.Unix(at, 0).UTC()
		out[n.IP] = n
	}
	return out, rows.Err()
}

// SaveNetwork keeps what a registry said of an address, or that it could not be asked.
func (s *Store) SaveNetwork(ctx context.Context, n rdap.Network) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO networks (ip, owner, name, ip_range, country, failed, fetched_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (ip) DO UPDATE SET owner = excluded.owner, name = excluded.name, ip_range = excluded.ip_range,
			country = excluded.country, failed = excluded.failed, fetched_at = excluded.fetched_at`,
		n.IP, n.Owner, n.Name, n.Range, n.Country, n.Failed, unix(n.FetchedAt))
	return err
}

// SweepNetworks deletes what registries said longer ago than a week: it is asked again when an
// address is shown again, and an address nobody shows is nothing to keep.
func (s *Store) SweepNetworks(ctx context.Context) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM networks WHERE fetched_at < ?`, unix(s.Now().Add(-7*24*time.Hour)))
	return err
}

const lastBackupKey = "last_backup"

// LastBackup is when the backio agent last accepted an archive, zero when never.
func (s *Store) LastBackup(ctx context.Context) (time.Time, error) {
	var v string
	err := s.reader.QueryRowContext(ctx, `SELECT value FROM state WHERE key = ?`, lastBackupKey).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, nil
	}
	return t, nil
}

// SetLastBackup notes when the agent accepted an archive.
func (s *Store) SetLastBackup(ctx context.Context, at time.Time) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO state (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		lastBackupKey, at.UTC().Format(time.RFC3339))
	return err
}
