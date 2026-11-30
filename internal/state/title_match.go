package state

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.RegisterAfter("state_title_match", "state")
	store.Register("state_title_match", 1, `
CREATE INDEX IF NOT EXISTS state_history_title_match ON state_history(rating_key);
CREATE INDEX IF NOT EXISTS state_playlist_items_title_match ON state_playlist_items(rating_key);
`)
}

// RekeyTitle moves title-bound state in the caller's transaction.
func RekeyTitle(ctx context.Context, tx *sql.Tx, ranges []core.TitleKeyRange) error {
	historyKeys := make(map[[2]int64]bool)
	for _, r := range ranges {
		if r.Delta == 0 {
			continue
		}
		if err := rekeyWatch(ctx, tx, r); err != nil {
			return err
		}
		if err := rekeyHistory(ctx, tx, r, historyKeys); err != nil {
			return fmt.Errorf("title match: history: %w", err)
		}
		if err := rekeyPlaybackDetails(ctx, tx, r); err != nil {
			return fmt.Errorf("title match: playback details: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE state_playlist_items SET rating_key=rating_key+? WHERE rating_key BETWEEN ? AND ?`, r.Delta, r.First, r.Last); err != nil {
			return fmt.Errorf("title match: state_playlist_items: %w", err)
		}
	}
	for keys := range historyKeys {
		if err := rebuildHistoryRanks(ctx, tx, keys); err != nil {
			return fmt.Errorf("title match: history ranks: %w", err)
		}
	}
	return nil
}

func rekeyHistory(ctx context.Context, tx *sql.Tx, r core.TitleKeyRange, affected map[[2]int64]bool) error {
	// An imported destination history row wins. Delete its duplicate's
	// lifetime projections too so it cannot count twice after the rematch.
	const duplicate = `SELECT old.id FROM state_history old WHERE old.rating_key BETWEEN ? AND ?
		AND old.imported=1 AND EXISTS (SELECT 1 FROM state_history dest
		WHERE dest.rating_key=old.rating_key+? AND dest.user_id=old.user_id AND dest.viewed_at=old.viewed_at AND dest.imported=1)`
	for _, query := range []string{
		`DELETE FROM state_lifetime_events WHERE history_id IN (` + duplicate + `)`,
		`DELETE FROM state_history WHERE id IN (` + duplicate + `)`,
	} {
		if _, err := tx.ExecContext(ctx, query, r.First, r.Last, r.Delta); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE state_history SET rating_key=rating_key+? WHERE rating_key BETWEEN ? AND ?`, r.Delta, r.First, r.Last); err != nil {
		return err
	}

	// Parent projections of episodes follow the episode's new coordinates.
	// Direct show and season plays follow their own ranges independently.
	const keyBase = 1_000_000_000_000_000
	sourceHasParents := r.First/keyBase == 4
	destinationHasParents := (r.First+r.Delta)/keyBase == 4
	const projectedShow = `2000000000000000+(moved.destination%1000000000000000)/10000000`
	const projectedSeason = `3000000000000000+((moved.destination%1000000000000000)/10000000)*10000+((moved.destination%1000000000000000)/10000)%1000`
	for _, table := range []string{"state_history_events", "state_lifetime_events"} {
		switch {
		case sourceHasParents && destinationHasParents:
			if _, err := tx.ExecContext(ctx, `WITH moved AS (
				SELECT history_id, rating_key+? AS destination FROM `+table+` WHERE rating_key BETWEEN ? AND ?
			) UPDATE `+table+` AS parent SET rating_key=CASE WHEN parent.rating_key/1000000000000000=2
				THEN `+projectedShow+` ELSE `+projectedSeason+` END
			FROM moved WHERE parent.history_id=moved.history_id AND parent.rating_key/1000000000000000 IN (2,3)`, r.Delta, r.First, r.Last); err != nil {
				return err
			}
		case sourceHasParents:
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE rating_key/1000000000000000 IN (2,3)
				AND history_id IN (SELECT history_id FROM `+table+` WHERE rating_key BETWEEN ? AND ?)`, r.First, r.Last); err != nil {
				return err
			}
		case destinationHasParents:
			for _, parentKey := range []string{projectedShow, projectedSeason} {
				if _, err := tx.ExecContext(ctx, `WITH moved AS (
					SELECT history_id, user_id, viewed_at, rating_key+? AS destination FROM `+table+` WHERE rating_key BETWEEN ? AND ?
				) INSERT INTO `+table+` (history_id,rating_key,user_id,viewed_at)
				SELECT moved.history_id,`+parentKey+`,moved.user_id,moved.viewed_at FROM moved WHERE true
				ON CONFLICT(history_id,rating_key) DO NOTHING`, r.Delta, r.First, r.Last); err != nil {
					return err
				}
			}
		}
		query := `UPDATE ` + table + ` AS leaf SET rating_key=leaf.rating_key+? WHERE leaf.rating_key BETWEEN ? AND ?`
		if kind := r.First / keyBase; kind == 2 || kind == 3 {
			query += ` AND NOT EXISTS (SELECT 1 FROM ` + table + ` ep WHERE ep.history_id=leaf.history_id AND ep.rating_key/1000000000000000=4)`
		}
		if _, err := tx.ExecContext(ctx, query, r.Delta, r.First, r.Last); err != nil {
			return err
		}
	}
	for _, delta := range []int64{0, r.Delta} {
		first, last := r.First+delta, r.Last+delta
		affected[[2]int64{first, last}] = true
		if first/keyBase == 4 {
			firstShow, lastShow := (first%keyBase)/10000000, (last%keyBase)/10000000
			firstSeason, lastSeason := int((first%keyBase)/10000%1000), int((last%keyBase)/10000%1000)
			affected[[2]int64{int64(core.ShowKey(firstShow)), int64(core.ShowKey(lastShow))}] = true
			affected[[2]int64{int64(core.SeasonKey(firstShow, firstSeason)), int64(core.SeasonKey(lastShow, lastSeason))}] = true
		}
	}
	return nil
}

func rebuildHistoryRanks(ctx context.Context, tx *sql.Tx, keys [2]int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM state_history_rank WHERE rating_key BETWEEN ? AND ?`, keys[0], keys[1]); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `WITH counts AS (
		SELECT rating_key,user_id,count(*) AS history_views,0 AS lifetime_views,max(viewed_at) AS last_history,0 AS last_lifetime
		FROM state_history_events WHERE rating_key BETWEEN ? AND ? GROUP BY rating_key,user_id
		UNION ALL
		SELECT rating_key,user_id,0,count(*),0,max(viewed_at)
		FROM state_lifetime_events WHERE rating_key BETWEEN ? AND ? GROUP BY rating_key,user_id
	)
	INSERT INTO state_history_rank
	SELECT rating_key,user_id,rating_key/1000000000000000,sum(history_views),sum(lifetime_views),max(last_history),max(last_lifetime)
	FROM counts GROUP BY rating_key,user_id
	UNION ALL
	SELECT rating_key,0,rating_key/1000000000000000,sum(history_views),sum(lifetime_views),max(last_history),max(last_lifetime)
	FROM counts GROUP BY rating_key`, keys[0], keys[1], keys[0], keys[1])
	return err
}

func rekeyPlaybackDetails(ctx context.Context, tx *sql.Tx, r core.TitleKeyRange) error {
	// Keep the latest dismissal and the newest accepted playback sample.
	if _, err := tx.ExecContext(ctx, `INSERT INTO state_continue_hidden(user_id,item_key,hidden_at)
		SELECT user_id,item_key+?,hidden_at FROM state_continue_hidden WHERE item_key BETWEEN ? AND ?
		ON CONFLICT(user_id,item_key) DO UPDATE SET hidden_at=excluded.hidden_at
		WHERE excluded.hidden_at>state_continue_hidden.hidden_at`, r.Delta, r.First, r.Last); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM state_continue_hidden WHERE item_key BETWEEN ? AND ?`, r.First, r.Last); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO state_last_source(user_id,rating_key,session_order,sequence,revision,release_digest,video_codec,height,hdr)
		SELECT user_id,rating_key+?,session_order,sequence,revision,release_digest,video_codec,height,hdr
		FROM state_last_source WHERE rating_key BETWEEN ? AND ?
		ON CONFLICT(user_id,rating_key) DO UPDATE SET session_order=excluded.session_order,sequence=excluded.sequence,revision=excluded.revision,
		release_digest=excluded.release_digest,video_codec=excluded.video_codec,height=excluded.height,hdr=excluded.hdr
		WHERE state_last_source.session_order<excluded.session_order OR
			(state_last_source.session_order=excluded.session_order AND state_last_source.sequence<excluded.sequence)`, r.Delta, r.First, r.Last); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM state_last_source WHERE rating_key BETWEEN ? AND ?`, r.First, r.Last)
	return err
}

func rekeyWatch(ctx context.Context, tx *sql.Tx, r core.TitleKeyRange) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO state_watch(user_id,rating_key,view_offset_ns,duration_ns,view_count,counted,last_viewed_at,user_rating,updated_at,version,watch_at,rating_at)
		SELECT user_id,rating_key+?,view_offset_ns,duration_ns,view_count,counted,last_viewed_at,user_rating,?,version+1,watch_at,rating_at
		FROM state_watch WHERE rating_key BETWEEN ? AND ?
		ON CONFLICT(user_id,rating_key) DO UPDATE SET
		view_offset_ns=CASE WHEN excluded.watch_at>state_watch.watch_at OR excluded.last_viewed_at>state_watch.last_viewed_at THEN excluded.view_offset_ns ELSE state_watch.view_offset_ns END,
		duration_ns=CASE WHEN excluded.watch_at>state_watch.watch_at OR excluded.last_viewed_at>state_watch.last_viewed_at THEN excluded.duration_ns ELSE state_watch.duration_ns END,
		counted=CASE WHEN excluded.watch_at>state_watch.watch_at OR excluded.last_viewed_at>state_watch.last_viewed_at THEN excluded.counted ELSE state_watch.counted END,
		view_count=CASE WHEN excluded.view_count>state_watch.view_count THEN excluded.view_count ELSE state_watch.view_count END,
		last_viewed_at=CASE WHEN excluded.last_viewed_at>state_watch.last_viewed_at THEN excluded.last_viewed_at ELSE state_watch.last_viewed_at END,
		user_rating=CASE WHEN excluded.rating_at>state_watch.rating_at OR state_watch.rating_at=0 AND state_watch.user_rating=0 THEN excluded.user_rating ELSE state_watch.user_rating END,
		rating_at=CASE WHEN excluded.rating_at>state_watch.rating_at THEN excluded.rating_at ELSE state_watch.rating_at END,
		watch_at=CASE WHEN excluded.watch_at>state_watch.watch_at THEN excluded.watch_at ELSE state_watch.watch_at END,
		updated_at=excluded.updated_at,version=state_watch.version+1`, r.Delta, time.Now().UnixNano(), r.First, r.Last)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM state_watch WHERE rating_key BETWEEN ? AND ?`, r.First, r.Last)
	return err
}
