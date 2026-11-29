package personalize

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// Rows Ether adds to Home itself are served under their hub id; the
// preview names them by their page source so the console can open, hide
// and pin them like any other row.
func TestPreviewNamesEtherRowsBySource(t *testing.T) {
	h := newHarness(t, nil)
	u := core.User{ID: 1, Username: "mia", IsOwner: true}
	h.users.users = []core.User{u}
	key := core.MovieKey(77901)
	item := core.Title{Key: key, Type: core.TypeMovie, IDs: core.IDs{TMDB: key.TMDB()}, Title: "Fresh Off The Feed", Year: 2026,
		Genres: []string{"Drama"}, Language: "en", Rating: 7.4, VoteCount: 900, Popularity: 9, Runtime: 100 * time.Minute,
		Released: testNow.AddDate(0, -1, 0)}
	h.cat.add(item)
	h.e.SetExtraHomeRows(func(context.Context, *core.User, core.HubContext, string, int) []core.Hub {
		return []core.Hub{{ID: "availability.movies", Title: "Newly available movies", Type: core.TypeMovie, Items: []core.Title{item}}}
	})
	p, err := h.e.PreviewPage(context.Background(), &u, core.PageHome, core.PagePreviewRequest{Device: core.DeviceTV})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rows {
		if r.HubID == "availability.movies" {
			if r.Kind != KindNewlyAvail {
				t.Fatalf("kind = %q, want %q", r.Kind, KindNewlyAvail)
			}
			return
		}
	}
	for _, pk := range p.Picks {
		if pk.Title == "Newly available movies" {
			if pk.Kind != KindNewlyAvail {
				t.Fatalf("pick kind = %q, want %q", pk.Kind, KindNewlyAvail)
			}
			return
		}
	}
	t.Fatalf("newly available row not in preview: %+v", p.Rows)
}

func TestPreviewSourceKindKeepsParamSources(t *testing.T) {
	h := newHarness(t, nil)
	for _, tc := range []struct{ hub, kind, want string }{
		{"availability.episodes", "availability.episodes", KindNewlyAvail},
		{"watchlist.coming", "watchlist.coming", KindWatchlist},
		{"home.collection.42", KindCollectionPrefix + "42", KindCollectionPrefix + "42"},
		{"home.top10", KindTop10, KindTop10},
	} {
		if got := h.e.previewSourceKind(tc.hub, tc.kind); got != tc.want {
			t.Errorf("previewSourceKind(%q, %q) = %q, want %q", tc.hub, tc.kind, got, tc.want)
		}
	}
}

// Removing the row in the console stores its source hidden; both of
// Ether's Newly available rows then stay off the page.
func TestHiddenNewlyAvailableKeepsEtherRowsOff(t *testing.T) {
	h := newHarness(t, nil)
	u := core.User{ID: 1, Username: "mia", IsOwner: true}
	h.users.users = []core.User{u}
	movie := core.Title{Key: core.MovieKey(77902), Type: core.TypeMovie, IDs: core.IDs{TMDB: 77902}, Title: "Fresh Film", Year: 2026,
		Genres: []string{"Drama"}, Language: "en", Rating: 7.4, VoteCount: 900, Popularity: 9, Runtime: 100 * time.Minute,
		Released: testNow.AddDate(0, -1, 0)}
	h.cat.add(movie)
	h.e.SetExtraHomeRows(func(context.Context, *core.User, core.HubContext, string, int) []core.Hub {
		return []core.Hub{{ID: "availability.movies", Title: "Newly available movies", Type: core.TypeMovie, Items: []core.Title{movie}}}
	})
	mustSavePage(t, h.e, rpage(core.PageHome, core.Row{
		ID:        "rnewly001",
		Source:    core.RowSource{Kind: KindNewlyAvail},
		Placement: core.RowPlacement{Mode: core.PlacementHide},
	}))
	p, err := h.e.PreviewPage(context.Background(), &u, core.PageHome, core.PagePreviewRequest{Device: core.DeviceTV})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rows {
		if r.HubID == "availability.movies" {
			t.Fatalf("hidden newly available row still shown: %+v", r)
		}
	}
}

// The console lists the row types Ether adds by itself under In rotation.
func TestAutoSourcePerPage(t *testing.T) {
	movies := []core.PageLibrary{{ID: 1, MediaType: core.TypeMovie}}
	shows := []core.PageLibrary{{ID: 2, MediaType: core.TypeShow}}
	plugin := []core.PageLibrary{{ID: 3, Plugin: "Music"}}
	for _, tc := range []struct {
		kind string
		key  core.PageKey
		libs []core.PageLibrary
		want bool
	}{
		{KindTrending, core.PageHome, nil, true},
		{KindNewlyAvail, core.PageHome, nil, true},
		{KindLive, core.PageHome, nil, true},
		{KindLive, "library:1/recommended", movies, false},
		{KindWatchlist, "library:1/recommended", movies, true},
		{KindNewSeasons, "library:1/recommended", movies, false},
		{KindNewSeasons, "library:2/recommended", shows, true},
		{SourceCollection, core.PageHome, nil, false},
		{KindTrending, "library:3/home", plugin, false},
	} {
		if got := autoSource(tc.kind, tc.key, tc.libs); got != tc.want {
			t.Errorf("autoSource(%q, %q) = %v, want %v", tc.kind, tc.key, got, tc.want)
		}
	}
}
