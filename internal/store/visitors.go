package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// mergeMost is how many visitors one merge folds in at most.
const mergeMost = 100

// MergeVisitors makes others one visitor with into: the same person on another browser or
// device. Their events, addresses, user agents and data become into's, each key's newest value
// kept, and into is seen first and last when the earliest and the latest of them were, came from
// where the first seen came from, and is where and in what language the last seen was. Their ids
// become into's, so an event sent later with one is into's too. Each visitor is named by any of
// their ids; one already into's is left as it is. A bot is merged with nobody: every bot of a
// user agent is one visitor already.
func (s *Store) MergeVisitors(ctx context.Context, p Project, into string, others []string) error {
	if len(others) == 0 || len(others) > mergeMost {
		return Invalid("A merge folds in 1 to %d visitors.", mergeMost)
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		target, err := mergeable(ctx, tx, p, into)
		if err != nil {
			return err
		}
		for _, id := range others {
			from, err := mergeable(ctx, tx, p, id)
			if err != nil {
				return err
			}
			if from != target {
				if err := merge(ctx, tx, target, from); err != nil {
					return err
				}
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

// mergeable is the visitor id names in p, by any of their ids, unless a bot.
func mergeable(ctx context.Context, tx *sql.Tx, p Project, id string) (int64, error) {
	var seq int64
	var bot bool
	err := tx.QueryRowContext(ctx, `SELECT seq, bot FROM visitors WHERE project_seq = ?1
		AND (uuid = ?2 OR seq = (SELECT visitor_seq FROM visitor_ids WHERE project_seq = ?1 AND uuid = ?2))`, p.Seq, id).Scan(&seq, &bot)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, NotFound("This project has no visitor %s.", id)
	}
	if err != nil {
		return 0, err
	}
	if bot {
		return 0, Invalid("%s is a bot, and every bot of a user agent is one visitor already: it is merged with nobody.", id)
	}
	return seq, nil
}

// merge folds from into into, then deletes from.
func merge(ctx context.Context, tx *sql.Tx, into, from int64) error {
	for _, q := range []string{
		`UPDATE events SET visitor_seq = ?1 WHERE visitor_seq = ?2`,
		`INSERT INTO visitor_addresses (visitor_seq, ip, country, last_at) SELECT ?1, ip, country, last_at FROM visitor_addresses WHERE visitor_seq = ?2
			ON CONFLICT (visitor_seq, ip) DO UPDATE SET country = CASE WHEN excluded.last_at > last_at THEN excluded.country ELSE country END,
			last_at = max(last_at, excluded.last_at)`,
		`DELETE FROM visitor_addresses WHERE visitor_seq = ?1 AND ip NOT IN
			(SELECT ip FROM visitor_addresses WHERE visitor_seq = ?1 ORDER BY last_at DESC, ip LIMIT ?3)`,
		`INSERT INTO visitor_agents (visitor_seq, agent_seq, last_at) SELECT ?1, agent_seq, last_at FROM visitor_agents WHERE visitor_seq = ?2
			ON CONFLICT (visitor_seq, agent_seq) DO UPDATE SET last_at = max(last_at, excluded.last_at)`,
		`INSERT INTO visitor_data (visitor_seq, key, value, at) SELECT ?1, key, value, at FROM visitor_data WHERE visitor_seq = ?2
			ON CONFLICT (visitor_seq, key) DO UPDATE SET value = excluded.value, at = excluded.at WHERE excluded.at > visitor_data.at`,
		`UPDATE visitors SET
			referrer_seq = CASE WHEN o.first_at < visitors.first_at THEN coalesce(o.referrer_seq, visitors.referrer_seq)
				ELSE coalesce(visitors.referrer_seq, o.referrer_seq) END,
			campaign_seq = CASE WHEN o.first_at < visitors.first_at THEN coalesce(o.campaign_seq, visitors.campaign_seq)
				ELSE coalesce(visitors.campaign_seq, o.campaign_seq) END,
			language = CASE WHEN (o.last_at > visitors.last_at AND o.language != '') OR visitors.language = '' THEN o.language
				ELSE visitors.language END,
			country = CASE WHEN (o.last_at > visitors.last_at AND o.country != '') OR visitors.country = '' THEN o.country
				ELSE visitors.country END,
			first_at = min(visitors.first_at, o.first_at),
			last_at = max(visitors.last_at, o.last_at)
			FROM (SELECT * FROM visitors WHERE seq = ?2) o WHERE visitors.seq = ?1`,
		`UPDATE visitor_ids SET visitor_seq = ?1 WHERE visitor_seq = ?2`,
		`INSERT INTO visitor_ids (project_seq, uuid, visitor_seq) SELECT project_seq, uuid, ?1 FROM visitors WHERE seq = ?2`,
		`DELETE FROM visitors WHERE seq = ?2`,
	} {
		args := []any{into, from}
		if strings.Contains(q, "?3") {
			args = append(args, addressesKept)
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}
