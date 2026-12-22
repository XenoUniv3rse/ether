package plex

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/state"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestSmartPlaylistAppearsOnlyInItsSectionHub(t *testing.T) {
	db := store.OpenTest(t)
	ps := state.New(db, state.Options{}).Playlists()
	f := newFixture(func(d *testServerDeps) { d.Playlists = ps })
	defer f.srv.Close()
	rec := f.request(t, http.MethodPost, "/playlists?smart=1&type=video&title=MoviesSmartZZ&uri="+url.QueryEscape("/library/sections/1/all?type=1"), map[string]string{"Accept": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	key := decodeJSON(t, rec)["Metadata"].([]any)[0].(map[string]any)["ratingKey"].(string)
	if own := f.get(t, "/hubs/sections/1?includeLibraryPlaylists=1").Body.String(); !strings.Contains(own, "MoviesSmartZZ") {
		t.Fatal("movie smart playlist missing from its own section hub")
	}
	listing := f.get(t, "/playlists/all?type=15&playlistType=video&sectionID=2").Body.String()
	hub := f.get(t, "/hubs/sections/2?includeLibraryPlaylists=1").Body.String()
	inListing := strings.Contains(listing, `ratingKey="`+key+`"`)
	inHub := strings.Contains(hub, "recent.library.playlists.2") && strings.Contains(hub, "MoviesSmartZZ")
	if inHub || inListing {
		t.Fatalf("movie smart playlist leaked into section 2: hub=%v listing=%v\nhub=%s", inHub, inListing, hub)
	}
}
