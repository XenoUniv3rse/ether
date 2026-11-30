package plexwatch

import (
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

type heldIdentityCatalog struct{ fakeCatalog }

func (c *heldIdentityCatalog) StoredTitle(ctx context.Context, key core.RatingKey) (*core.Title, error) {
	return c.Get(ctx, key)
}

func TestHeldNamesakeYearIdentity(t *testing.T) {
	ctx := context.Background()
	modern, old := core.MovieKey(770), core.MovieKey(550)
	s := &Servers{catalog: &heldIdentityCatalog{fakeCatalog{titles: map[core.RatingKey]core.Title{
		modern: {Key: modern, Type: core.TypeMovie, Title: "Runner", Year: 2026},
		old:    {Key: old, Type: core.TypeMovie, Title: "Runner", Year: 1962},
	}}}}
	for _, tc := range []struct {
		year int
		key  core.RatingKey
		want bool
	}{
		{2026, modern, true}, {2025, modern, true}, {1962, modern, false}, {2026, old, false}, {1962, old, true}, {0, modern, false},
	} {
		md := pmsMetadata{Type: "movie", Title: "Runner", Year: flexInt(tc.year)}
		if got := s.heldYearAgrees(ctx, md, tc.key); got != tc.want {
			t.Fatalf("year %d key %v: %v, want %v", tc.year, tc.key, got, tc.want)
		}
	}
}

func TestCappedHeldScanReusesFallbackMatchesAndKeepsSnapshot(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("capped-held", 100, 0)
	if _, err := h.svc.SetStepAside(h.ctx, srv.ID, true); err != nil {
		t.Fatal(err)
	}
	if !h.svc.Held().HasMovie(movieA) {
		t.Fatal("initial held snapshot missing movie")
	}
	f.mu.Lock()
	delete(f.items, 101)
	f.mu.Unlock()
	h.catalog.external["imdb:tt0137523:movie"] = movieC
	for i := range pmsHeldUncachedLookups + 1 {
		f.addItem(pmsMetadata{RatingKey: flexInt(1000 + i), Type: "movie", Year: 1999, GUID: "com.plexapp.agents.imdb://tt0137523"})
	}
	capped, err := h.svc.runHeldPass(h.ctx, srv.ID)
	if err != nil || !capped || !h.svc.Held().HasMovie(movieA) {
		t.Fatalf("capped pass: capped=%v err=%v snapshot=%+v", capped, err, h.svc.Held().Movies)
	}
	capped, err = h.svc.runHeldPass(h.ctx, srv.ID)
	if err != nil || capped || h.svc.Held().HasMovie(movieA) || !h.svc.Held().HasMovie(movieC) {
		t.Fatalf("catch-up pass: capped=%v err=%v snapshot=%+v", capped, err, h.svc.Held().Movies)
	}
}

func TestHeldEpisodeSharesParentLookupBudget(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("held-parent-budget", 100, 0)
	client, err := h.svc.clientFor(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	p := &pmsPair{
		client:      client,
		serverToken: "owner-held-parent-budget",
		items:       make(map[int64]pmsCachedItem),
	}
	md := f.items[111]

	if key, err := h.svc.matchHeldMetadata(h.ctx, p, md); !errors.Is(err, errHeldLookupDeferred) || key != 0 {
		t.Fatalf("episode with uncached parent and exhausted budget = %v, %v", key, err)
	}
	if len(p.items) != 0 || p.heldLookupsRemaining != 0 {
		t.Fatal("deferred episode changed the held cache or lookup budget")
	}

	p.heldLookupsRemaining = 1
	if key, err := h.svc.matchHeldMetadata(h.ctx, p, md); err != nil || key != episodeE {
		t.Fatalf("episode using the last lookup for its parent = %v, %v", key, err)
	}
	if p.heldLookupsRemaining != 0 {
		t.Fatal("uncached parent resolution did not exhaust the lookup budget")
	}
	md.RatingKey++
	md.Index++
	if key, err := h.svc.matchHeldMetadata(h.ctx, p, md); err != nil || key != core.EpisodeKey(episodeE.TMDB(), 1, 3) {
		t.Fatalf("episode with cached parent and exhausted budget = %v, %v", key, err)
	}
}

func TestHeldRejectionPreservesSyncMatchAndBackfillRetriesLegacyMiss(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("held-replay", 100, pmsReceive)
	f.addItem(pmsMetadata{RatingKey: 101, Type: "movie", Year: 0, GUID: "tmdb://11974"})
	if _, err := h.svc.db.Exec(`INSERT INTO plexwatch_pms_item(server_id,pms_key,rating_key,checked_at) VALUES(?,101,?,?)`,
		srv.ID, movieA, h.clock.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetStepAside(h.ctx, srv.ID, true); err != nil {
		t.Fatal(err)
	}
	var cached core.RatingKey
	if err := h.svc.db.QueryRow(`SELECT rating_key FROM plexwatch_pms_item WHERE server_id=? AND pms_key=101`, srv.ID).Scan(&cached); err != nil || cached != movieA || h.svc.Held().HasMovie(movieA) {
		t.Fatalf("rejected held title: watch-sync match=%v err=%v, held=%v", cached, err, h.svc.Held().HasMovie(movieA))
	}
	if _, err := h.svc.db.Exec(`UPDATE plexwatch_pms_item SET rating_key=0 WHERE server_id=? AND pms_key=101`, srv.ID); err != nil {
		t.Fatal(err)
	}
	f.view(1, 101, h.clock.Now())
	h.pass()
	if h.localWatched(movieA) {
		t.Fatal("expected incremental sync to skip the legacy cached miss")
	}
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 1); err != nil {
		t.Fatal(err)
	}
	h.svc.RunOnce(h.ctx)
	if !h.localWatched(movieA) {
		t.Fatal("backfill did not recover the view skipped by the legacy miss")
	}
}
