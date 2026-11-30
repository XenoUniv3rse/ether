package watchlist

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.RegisterAfter("watchlist_title_match", "watchlist_episodes")
	store.Register("watchlist_title_match", 1, `
CREATE INDEX IF NOT EXISTS watchlist_episodes_title_match ON watchlist_episodes(item_key);
`)
}

// RekeyTitle moves watchlist entries and remembered episodes in the caller’s transaction.
func RekeyTitle(ctx context.Context, tx *sql.Tx, old, next *core.Title, ranges []core.TitleKeyRange) error {
	snapshot, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO watchlist_items(user_id,item_key,source,title,added,checked,available,notified,warmed)
		SELECT user_id,?,source,?,added,checked,available,notified,warmed FROM watchlist_items WHERE item_key=?
		ON CONFLICT(user_id,item_key,source) DO NOTHING`, int64(next.Key), string(snapshot), int64(old.Key)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM watchlist_items WHERE item_key=?`, int64(old.Key)); err != nil {
		return err
	}
	if old.Type == core.TypeShow {
		for _, r := range ranges {
			if core.RatingKey(r.First).Kind() != core.KindEpisode {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO watchlist_episodes(user_id,item_key,episode_key,at)
				SELECT user_id,?,episode_key+?,at FROM watchlist_episodes WHERE item_key=? AND episode_key BETWEEN ? AND ?
				ON CONFLICT(user_id,item_key,episode_key) DO NOTHING`, int64(next.Key), r.Delta, int64(old.Key), r.First, r.Last); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM watchlist_episodes WHERE item_key=? AND episode_key BETWEEN ? AND ?`,
				int64(old.Key), r.First, r.Last); err != nil {
				return err
			}
		}
	}
	return nil
}

// RepairTitleSnapshots restores snapshots written as plain display names by older rekeys.
func (s *Service) RepairTitleSnapshots(ctx context.Context, storedTitle func(context.Context, core.RatingKey) (*core.Title, error)) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT item_key,title FROM watchlist_items`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	damaged := make(map[core.RatingKey][]string)
	for rows.Next() {
		var key core.RatingKey
		var raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return false, err
		}
		var snapshot core.Title
		if json.Unmarshal([]byte(raw), &snapshot) != nil || snapshot.Key == 0 {
			damaged[key] = append(damaged[key], raw)
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	repaired := false
	for key, snapshots := range damaged {
		title, err := storedTitle(ctx, key)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			return repaired, err
		}
		if title == nil || title.Key != key {
			continue
		}
		raw, err := json.Marshal(title)
		if err != nil {
			return repaired, err
		}
		for _, previous := range snapshots {
			res, err := s.db.ExecContext(ctx, `UPDATE watchlist_items SET title=? WHERE item_key=? AND title=?`, string(raw), key, previous)
			if err != nil {
				return repaired, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return repaired, err
			}
			repaired = repaired || n > 0
		}
	}
	return repaired, nil
}
