package plex

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/experience"
)

func TestHomeCacheShelfLinksAcrossDevices(t *testing.T) {
	f := newFixture(func(d *testServerDeps) {
		d.Recommender = &fakeRecommender{home: []core.Hub{{ID: "trending.week.movie", Title: "Alien Collection", Type: core.TypeMovie, Context: "hub.movie.trending", Promoted: true, Key: core.CollectionKey(8092), Items: []core.Title{fightClub}}}}
		cols := d.Collections.(*fakeCollections)
		cols.cols[core.CollectionKey(8092)] = core.Collection{Key: core.CollectionKey(8092), Title: "Fight Collection", Kind: "franchise", Type: core.TypeMovie, ChildCount: 1}
		cols.items[core.CollectionKey(8092)] = []core.Title{fightClub}
		d.HomeCache = &testHomeCache{Revision: func(context.Context, *core.User) (experience.HomeRevision, error) {
			return experience.HomeRevision{}, nil
		}}
	})
	defer f.srv.Close()
	hdr := func(client, device string) []string {
		return []string{"Accept", "application/json", "X-Plex-Token", ownerToken, "X-Plex-Client-Identifier", client, "X-Plex-Device-Name", device, "X-Plex-Product", "Plex for Apple TV", "X-Plex-Platform", "tvOS"}
	}
	a := f.get(t, "/hubs/promoted?count=12", hdr("living-room", "Living Room")...)
	b := f.get(t, "/hubs/promoted?count=12", hdr("bedroom", "Bedroom")...)
	if a.Code != 200 || b.Code != 200 {
		t.Fatalf("status %d %d", a.Code, b.Code)
	}
	var v struct {
		MediaContainer struct {
			Hub []struct {
				HubIdentifier string `json:"hubIdentifier"`
				Key           string `json:"key"`
				HubKey        string `json:"hubKey"`
			} `json:"Hub"`
		} `json:"MediaContainer"`
	}
	if err := json.Unmarshal(b.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range v.MediaContainer.Hub {
		if !strings.Contains(h.Key, "etherShelf=") {
			continue
		}
		found = true
		for _, p := range []string{h.Key, h.HubKey} {
			other := f.get(t, p, hdr("bedroom", "Bedroom")...)
			if other.Code != 200 {
				t.Errorf("client served the cached Home cannot open its row %s: %d", p, other.Code)
			}
		}
	}
	if !found {
		t.Fatalf("no etherShelf row: %s", b.Body.String())
	}
}
