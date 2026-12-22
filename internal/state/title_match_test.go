package state

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestRekeyTitleMovesHistoryProjectionsAndPlaybackDetails(t *testing.T) {
	s, _ := newTestState(t)
	from, to := core.ShowKey(81), core.ShowKey(82)
	oldEpisode, newEpisode := core.EpisodeKey(81, 1, 2), core.EpisodeKey(82, 2, 3)
	oldSeason, newSeason := core.SeasonKey(81, 1), core.SeasonKey(82, 2)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO state_history (id,user_id,rating_key,viewed_at,imported) VALUES
		(1,1,?,100,1),(2,1,?,100,1),(3,1,?,200,0),(4,1,?,300,0)`, oldEpisode, newEpisode, oldEpisode, oldEpisode)
	exec(`DELETE FROM state_history WHERE id=4`)
	exec(`INSERT INTO state_continue_hidden(user_id,item_key,hidden_at) VALUES(1,?,200),(1,?,100)`, from, to)
	if err := s.RecordLastSource(ctx, 1, oldEpisode, 1, 1, core.PlaybackSourceObservation{Revision: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLastSource(ctx, 1, newEpisode, 2, 1, core.PlaybackSourceObservation{Revision: "newest"}); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := RekeyTitle(ctx, tx, []core.TitleKeyRange{
		{First: int64(from), Last: int64(from), Delta: int64(to - from)},
		{First: int64(oldEpisode), Last: int64(oldEpisode), Delta: int64(newEpisode - oldEpisode)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM state_history_rank WHERE rating_key IN (?,?,?)`, from, oldSeason, oldEpisode).Scan(&count); err != nil || count != 0 {
		t.Fatalf("old projections: %d, %v", count, err)
	}
	for _, key := range []core.RatingKey{to, newSeason, newEpisode} {
		for _, viewer := range []int64{0, 1} {
			var current, lifetime, latest int
			err := s.db.QueryRowContext(ctx, `SELECT history_views,lifetime_views,last_lifetime FROM state_history_rank WHERE rating_key=? AND user_id=?`, key, viewer).Scan(&current, &lifetime, &latest)
			if err != nil || current != 2 || lifetime != 3 || latest != 300 {
				t.Fatalf("%v viewer %d: %d/%d latest %d, %v", key, viewer, current, lifetime, latest, err)
			}
		}
	}
	if err := s.db.QueryRowContext(ctx, `SELECT hidden_at FROM state_continue_hidden WHERE item_key=?`, to).Scan(&count); err != nil || count != 200 {
		t.Fatalf("destination dismissal: %d, %v", count, err)
	}
	if old, err := s.LastSource(ctx, 1, oldEpisode); err != nil || old != nil {
		t.Fatalf("old source: %+v, %v", old, err)
	}
	if newest, err := s.LastSource(ctx, 1, newEpisode); err != nil || newest == nil || newest.Revision != "newest" {
		t.Fatalf("destination source: %+v, %v", newest, err)
	}
}
