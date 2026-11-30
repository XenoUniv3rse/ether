package newznab

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
)

func TestCategoryWarmSearchAdmitsEligibleSources(t *testing.T) {
	first := newFakeIndexer(t, "")
	second := newFakeIndexer(t, "")
	firstCfg, secondCfg := testConfig(first.server.URL), testConfig(second.server.URL)
	firstCfg.ID, firstCfg.Priority = "music-first", 2
	secondCfg.ID, secondCfg.Priority = "music-second", 3
	m := NewManager(nil, []config.Indexer{
		firstCfg,
		secondCfg,
		{ID: "stremio", Kind: config.IndexerKindStremio, Enabled: true, Priority: 0},
		{ID: "addon", Kind: config.IndexerKindAddon, Enabled: true, Priority: 1},
	}, Options{Backend: func(config.Indexer) (Backend, error) { return &fakeBackend{}, nil }})
	t.Cleanup(m.Close)
	for _, c := range m.Clients() {
		if c.Config().UsesBackend() {
			continue
		}
		c.caps, c.capsAt, c.capsEP = &Caps{Categories: []int{3000}}, c.now(), c.capsEndpoint()
	}
	ctx := core.WithUnattendedSearch(core.WithIndexerPurpose(context.Background(), core.IndexerPurposeWarmup))
	req := core.SearchRequest{Title: "An Album", Category: "music"}
	if _, err := m.SearchWithOptions(ctx, req, SearchOptions{}); err != nil {
		t.Fatal(err)
	}
	if first.hitsFor("search") == 0 || second.hitsFor("search") == 0 {
		t.Fatal("both eligible Newznab sources should receive the cold category search")
	}
}
