package personalize

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// Reset to default gives Home its default rows: Continue Watching pinned
// first, the rest Auto, and no rows of Ether's own (picks off).
func templateHarness(t *testing.T) *harness {
	caps := []string{core.CapCharts, core.CapTaste, core.CapProgress, core.CapAdded, core.CapReleased, core.CapPopularity, core.CapCatalogue}
	return newHarness(t, func(o *Options) {
		o.PageLibraries = func(context.Context) []core.PageLibrary {
			return []core.PageLibrary{
				{ID: 1, Name: "Movies", MediaType: core.TypeMovie, Experience: "watch", Caps: append([]string{core.CapMovies}, caps...)},
				{ID: 2, Name: "TV Shows", MediaType: core.TypeShow, Experience: "watch", Caps: append([]string{core.CapEpisodes}, caps...)},
				{ID: 9, Name: "Music", Experience: "listen", Plugin: "Music", Caps: []string{core.CapShelves}},
			}
		}
	})
}

func TestTemplatePageHome(t *testing.T) {
	h := templateHarness(t)
	p, err := h.e.TemplatePage(context.Background(), core.PageHome)
	if err != nil {
		t.Fatal(err)
	}
	if p.Picks {
		t.Fatal("template keeps Ether's own rows on")
	}
	if len(p.Rows) < 8 {
		t.Fatalf("only %d default rows: %+v", len(p.Rows), p.Rows)
	}
	first := p.Rows[0]
	if first.Source.Kind != KindContinue || first.Placement.Mode != core.PlacementPinned || first.Placement.Position != 1 {
		t.Fatalf("first row = %+v, want Continue Watching pinned #1", first)
	}
	names := map[string]bool{}
	ids := map[string]bool{}
	for _, r := range p.Rows[1:] {
		if r.Placement.Mode != core.PlacementAuto && r.Source.Kind != SourceSurface {
			t.Errorf("%s is %s, want auto", r.Source.Kind, r.Placement.Mode)
		}
		if ids[r.ID] {
			t.Errorf("duplicate row id %s", r.ID)
		}
		ids[r.ID] = true
		names[r.Name] = true
	}
	if !names["Trending Now"] || !names["Trending This Week"] {
		t.Fatalf("Trending Now and This Week missing: %v", names)
	}
	// The template is a valid page: it saves as is.
	if _, err := h.e.SavePage(context.Background(), p); err != nil {
		t.Fatalf("template doesn't save: %v", err)
	}
}

// Movies and TV Shows get their own lenses; series rows stay off Movies.
func TestTemplatePageLibraries(t *testing.T) {
	h := templateHarness(t)
	kinds := func(key core.PageKey) map[string]bool {
		p, err := h.e.TemplatePage(context.Background(), key)
		if err != nil {
			t.Fatal(err)
		}
		if p.Picks {
			t.Fatalf("%s template keeps Ether's own rows on", key)
		}
		out := map[string]bool{}
		for _, r := range p.Rows {
			out[r.Source.Kind] = true
		}
		return out
	}
	movies := kinds(core.LibraryPage(1, "recommended"))
	if !movies[KindPerson] || !movies[KindTopRated] || movies[KindNewSeasons] {
		t.Fatalf("movies template = %v", movies)
	}
	shows := kinds(core.LibraryPage(2, "recommended"))
	if !shows[KindNewSeasons] || !shows[KindBinge] || shows[KindEra] {
		t.Fatalf("shows template = %v", shows)
	}
}

// A plugin library or an unknown one keeps its own default.
func TestTemplatePageOtherLibraries(t *testing.T) {
	h := templateHarness(t)
	for _, key := range []core.PageKey{core.LibraryPage(9, "home"), core.LibraryPage(99, "recommended")} {
		p, err := h.e.TemplatePage(context.Background(), key)
		if err != nil {
			t.Fatal(err)
		}
		if !p.Picks || len(p.Rows) != 0 {
			t.Fatalf("%s = picks %v, %d rows; want its default", key, p.Picks, len(p.Rows))
		}
	}
}
