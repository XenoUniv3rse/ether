package catalog

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// A restart between batches retains the committed cursor. A touch made
// after the keep set was loaded must also survive the batch's recheck.
func TestBrowseRetierCheckpointAndKeeps(t *testing.T) {
	ctx := context.Background()
	c := newChunkTestCatalog(t)
	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	c.SetNow(func() time.Time { return now })
	cfg := config.Catalog{MinPopularity: 15, MinVotes: 500}
	c.UpdateConfig(cfg)

	titles := make([]core.Title, 252)
	for i := range titles {
		titles[i] = core.Title{
			Key: core.MovieKey(int64(i + 1)), Type: core.TypeMovie, Title: "Fixture",
			Released: now.AddDate(-1, 0, 0), Popularity: 6,
		}
	}
	titles[2].Released, titles[2].Popularity, titles[2].VoteCount = now.AddDate(0, 0, -2), 9, 100
	titles[3].VoteCount = 500
	titles[250].CollectionID = 7
	if err := c.upsertMany(ctx, titles, upsertOpts{browsable: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.ExecContext(ctx, `UPDATE catalog_titles SET detail=1 WHERE key=?`, int64(titles[1].Key)); err != nil {
		t.Fatal(err)
	}

	tables, err := existingTables(ctx, c.db, store.DialectOf(c.db))
	if err != nil {
		t.Fatal(err)
	}
	touched, _, err := c.collectTouched(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.ExecContext(ctx, `INSERT INTO catalog_owner_includes(key) VALUES(?)`, int64(titles[4].Key)); err != nil {
		t.Fatal(err)
	}
	checkpoint := retierCheckpoint{Bars: currentBrowseBars(cfg), Total: len(titles), LastKey: int64(titles[len(titles)-1].Key), Planned: true}
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.setMeta(ctx, retierMeta, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := c.retierBatch(ctx, string(raw), checkpoint, tables, touched); err != nil {
		t.Fatal(err)
	}
	resumed, err := New(c.db, nil, cfg, nil, WithNow(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	progress := resumed.retierProgress(ctx)
	if !progress.Pending || progress.Running || progress.Scanned == 0 || progress.Scanned >= progress.Total {
		t.Fatalf("expected a saved partial checkpoint before resuming, got %+v", progress)
	}
	if err := resumed.runRetier(ctx); err != nil {
		t.Fatal(err)
	}
	if resumed.retierProgress(ctx).Pending {
		t.Fatal("completed checkpoint remains pending")
	}
	for _, tc := range []struct{ index, browsable int }{
		{0, 0}, {1, 1}, {2, 1}, {3, 1}, {4, 1}, {250, 1}, {251, 0},
	} {
		var browsable int
		key := titles[tc.index].Key
		if err := c.db.QueryRowContext(ctx, `SELECT browsable FROM catalog_titles WHERE key=?`, int64(key)).Scan(&browsable); err != nil {
			t.Fatal(err)
		}
		if browsable != tc.browsable {
			t.Errorf("title %d: browsable=%d, want %d", key, browsable, tc.browsable)
		}
	}

	// Lowering the bar makes a normal sync reconsider past releases even
	// though the old release cursor already advanced past their dates.
	if err := resumed.setMeta(ctx, "promote_released_ts", strconv.FormatInt(now.Unix(), 10)); err != nil {
		t.Fatal(err)
	}
	lower := config.Catalog{MinPopularity: 5, MinVotes: 100}
	resumed.UpdateConfig(lower)
	if err := resumed.BrowseBarsChanged(ctx, ctx, cfg, lower); err != nil {
		t.Fatal(err)
	}
	if n, err := resumed.promoteReleased(ctx); err != nil || n == 0 {
		t.Fatalf("normal sync after lowering promoted %d, err=%v", n, err)
	}
	var browsable int
	if err := c.db.QueryRowContext(ctx, `SELECT browsable FROM catalog_titles WHERE key=?`, int64(titles[0].Key)).Scan(&browsable); err != nil || browsable != 1 {
		t.Fatalf("eligible title after lowering: browsable=%d, err=%v", browsable, err)
	}
}
