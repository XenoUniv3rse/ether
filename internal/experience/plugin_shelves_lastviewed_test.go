package experience

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

type lastViewedShelfPluginLibs struct {
	fakePluginLibraries
	pres       PluginPresentation
	lastQuery  frontend.ItemQuery
	emptyWhen  func(q frontend.ItemQuery) bool
	itemsByLvl map[string][]core.Title
}

func (f *lastViewedShelfPluginLibs) Presentation(_ context.Context, _ core.Library) (PluginPresentation, bool) {
	return f.pres, true
}

func (f *lastViewedShelfPluginLibs) FacetBuckets(context.Context, core.Library, string) ([]frontend.FacetBucket, error) {
	return nil, nil
}

func (f *lastViewedShelfPluginLibs) FacetCollections(context.Context, core.Library, string, string, string, int, int) (frontend.FacetCollectionPage, error) {
	return frontend.FacetCollectionPage{}, nil
}

func (f *lastViewedShelfPluginLibs) FacetPeople(context.Context, core.Library, string, string, string, int, int) (PluginFacetPeoplePage, error) {
	return PluginFacetPeoplePage{}, nil
}

func (f *lastViewedShelfPluginLibs) Browse(_ context.Context, _ core.Library, q frontend.ItemQuery, _ string, _ int) (PluginBrowsePage, error) {
	f.lastQuery = q
	if f.emptyWhen != nil && f.emptyWhen(q) {
		return PluginBrowsePage{Items: []core.Title{}}, nil
	}
	items := f.itemsByLvl[q.Level]
	return PluginBrowsePage{Items: items, Total: len(items), TotalExact: true}, nil
}

func TestDeclaredLastViewedShelfRequiresViewerHistoryAndHidesWhenEmpty(t *testing.T) {
	ctx := context.Background()
	lib := core.Library{
		ID:        88,
		Key:       "plugin:community.music:music",
		Name:      "Music",
		Source:    core.LibraryPlugin,
		PluginID:  "community.music",
		KindKey:   "music",
		MediaType: core.TypeShow,
	}
	album := core.Title{
		Key:        core.PluginKey(501),
		LibraryID:  88,
		Type:       core.TypeSeason,
		Title:      "Kind of Blue",
		MediaClass: core.MediaClassMusic,
		MediaRole:  core.MediaRoleAlbum,
	}
	var seenHistoryRule bool
	plug := &lastViewedShelfPluginLibs{
		fakePluginLibraries: fakePluginLibraries{
			libs: []core.Library{lib},
		},
		pres: PluginPresentation{
			Media: core.MediaClassMusic,
			Card:  "square",
			Shelves: []PluginShelf{
				{Key: "recent", Label: "Jump back in", Level: "album", Sort: core.SortLastViewed, Direction: "desc"},
			},
		},
		itemsByLvl: map[string][]core.Title{"album": {album}},
		emptyWhen: func(q frontend.ItemQuery) bool {
			for _, g := range q.Filter.TabRules {
				for _, r := range g.Rules {
					if r.Field == "viewer" && r.Op == "is" {
						var v map[string]any
						if json.Unmarshal(r.Value, &v) == nil && v["history"] == true {
							seenHistoryRule = true
						}
					}
				}
			}
			// Simulate viewer having no watch history yet.
			return true
		},
	}

	svc, _ := peopleFixture()
	svc.d.PluginLibraries = plug
	svc.d.LibraryPresentation = func(_ core.Presentations, mt core.MediaType) (core.MediaType, string, bool) {
		return mt, "shows", true
	}
	owner := &core.User{ID: 1, IsOwner: true}

	// Views propagates Media class onto frontend.View.
	views, err := svc.Views(ctx, owner)
	if err != nil {
		t.Fatalf("Views: %v", err)
	}
	var gotMedia core.MediaClass
	for _, vw := range views {
		if vw.ID == "88" {
			gotMedia = vw.Media
		}
	}
	if gotMedia != core.MediaClassMusic {
		t.Fatalf("View.Media = %q, want %q", gotMedia, core.MediaClassMusic)
	}

	// Empty history: shelf must inject viewer history filter AND hide cleanly (0 rows).
	rowsResult, err := svc.PluginLibraryRows(ctx, owner, core.Device{}, "88", "")
	rows := rowsResult.Rows
	if err != nil {
		t.Fatalf("PluginLibraryRows err=%v", err)
	}
	if !seenHistoryRule {
		t.Fatalf("expected sort:lastViewed shelf to inject viewer history TabRules, got %+v (fallback=%q)", plug.lastQuery.Filter.TabRules, plug.lastQuery.Filter.TabFallback)
	}
	if plug.lastQuery.Filter.TabFallback != "hide" {
		t.Fatalf("TabFallback = %q, want hide", plug.lastQuery.Filter.TabFallback)
	}
	if len(rows) != 0 {
		t.Fatalf("empty lastViewed shelf should hide, got %d rows: %+v", len(rows), rows)
	}

	// Once viewer has history, the shelf appears with the rolled-up album.
	plug.emptyWhen = nil
	rowsResult, err = svc.PluginLibraryRows(ctx, owner, core.Device{}, "88", "")
	rows = rowsResult.Rows
	if err != nil {
		t.Fatalf("PluginLibraryRows with history err=%v", err)
	}
	if len(rows) != 1 || rows[0].Title != "Jump back in" || len(rows[0].Items) != 1 || rows[0].Items[0].Title != "Kind of Blue" {
		t.Fatalf("unexpected rows with history: %+v", rows)
	}
}

type failingShelfLibraries struct {
	lastViewedShelfPluginLibs
	batchErr, browseErr error
}

func (f *failingShelfLibraries) BrowseBatch(_ context.Context, _ core.Library, qs []frontend.ItemQuery) ([]PluginBrowsePage, error) {
	return make([]PluginBrowsePage, len(qs)), f.batchErr
}

func (f *failingShelfLibraries) Browse(context.Context, core.Library, frontend.ItemQuery, string, int) (PluginBrowsePage, error) {
	return PluginBrowsePage{}, f.browseErr
}

func TestPluginLibraryRowsPropagatesReadFailures(t *testing.T) {
	failure := errors.New("catalogue read failed")
	for _, tc := range []struct {
		name                string
		batchErr, browseErr error
	}{
		{name: "batch", batchErr: failure},
		{name: "individual history shelf", browseErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib := core.Library{ID: 88, Source: core.LibraryPlugin, PluginID: "community.music", KindKey: "music", MediaType: core.TypeShow}
			plug := &failingShelfLibraries{
				lastViewedShelfPluginLibs: lastViewedShelfPluginLibs{
					fakePluginLibraries: fakePluginLibraries{libs: []core.Library{lib}},
					pres: PluginPresentation{Media: core.MediaClassMusic, Shelves: []PluginShelf{
						{Key: "recent", Level: "album", Sort: core.SortLastViewed},
					}},
				},
				batchErr: tc.batchErr, browseErr: tc.browseErr,
			}
			svc, _ := peopleFixture()
			svc.d.PluginLibraries = plug
			svc.d.LibraryPresentation = func(_ core.Presentations, mt core.MediaType) (core.MediaType, string, bool) {
				return mt, "shows", true
			}
			rowsResult, err := svc.PluginLibraryRows(context.Background(), &core.User{ID: 1, IsOwner: true}, core.Device{}, "88", "")
			rows := rowsResult.Rows
			if !errors.Is(err, failure) || len(rows) != 0 {
				t.Fatalf("rows = %v, err = %v, want read failure", rows, err)
			}
		})
	}
}

type pagedShelfLibraries struct {
	fakePluginLibraries
	browse func(context.Context, string, int) (PluginBrowsePage, error)
}

func (f *pagedShelfLibraries) Browse(ctx context.Context, _ core.Library, _ frontend.ItemQuery, cursor string, limit int) (PluginBrowsePage, error) {
	return f.browse(ctx, cursor, limit)
}

func TestPluginShelfBoundedViewerScan(t *testing.T) {
	for _, tc := range []struct {
		name          string
		size, blocked int
		stall         bool
		wantItems     int
		wantTruncated bool
		wantErr       bool
	}{
		{name: "fills past the old window", size: 540, blocked: 520, wantItems: 20},
		{name: "exhausts with a short shelf", size: 525, blocked: 520, wantItems: 5},
		{name: "fills at the candidate cap", size: 5_100, blocked: 4_980, wantItems: 20},
		{name: "cap returns a partial shelf", size: 5_100, blocked: 4_990, wantItems: 10, wantTruncated: true},
		{name: "cap with no matches is incomplete", size: 5_100, blocked: 5_100, wantTruncated: true},
		{name: "budget returns a partial shelf", size: 540, blocked: 190, stall: true, wantItems: 10, wantTruncated: true},
		{name: "budget with no matches is retryable", size: 540, blocked: 520, stall: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				lib := core.Library{ID: 88, Source: core.LibraryPlugin, PluginID: "test", KindKey: "test", MediaType: core.TypeMovie}
				svc, _ := peopleFixture()
				svc.d.PluginLibraries = &pagedShelfLibraries{
					fakePluginLibraries: fakePluginLibraries{libs: []core.Library{lib}},
					browse: func(ctx context.Context, cursor string, limit int) (PluginBrowsePage, error) {
						offset, _ := strconv.Atoi(cursor)
						if tc.stall && offset > 0 {
							<-ctx.Done()
							return PluginBrowsePage{}, ctx.Err()
						}
						end := min(offset+limit, tc.size)
						var page PluginBrowsePage
						for i := offset; i < end; i++ {
							rating := "PG"
							if i < tc.blocked {
								rating = "R"
							}
							page.Items = append(page.Items, core.Title{Key: core.PluginKey(int64(i + 1)), Type: core.TypeMovie, ContentRating: rating})
						}
						if end < tc.size {
							page.NextCursor = strconv.Itoa(end)
						}
						return page, nil
					},
				}
				svc.d.LibraryPresentation = func(_ core.Presentations, mt core.MediaType) (core.MediaType, string, bool) {
					return mt, "movies", true
				}
				svc.d.PageExclusions = func(context.Context, *core.User, core.MediaType) LibraryPageExclusions {
					return LibraryPageExclusions{}
				}
				svc.d.ViewerRules = func(*core.User) (int64, bool) { return 1, true }
				viewer := &core.User{ID: 1, IsOwner: true, MaxContentRating: "PG"}
				svc.d.Active = func(context.Context, int64) (*core.User, error) { return viewer, nil }
				rowsResult, err := svc.PluginLibraryRows(t.Context(), viewer, core.Device{}, "88", "")
				rows := rowsResult.Rows
				if tc.wantErr {
					if !errors.Is(err, frontend.ErrNotAvailable) || len(rows) != 0 {
						t.Fatalf("incomplete shelves: rows=%d err=%v", len(rows), err)
					}
					return
				}
				if err != nil || rowsResult.ScanTruncated != tc.wantTruncated {
					t.Fatalf("shelves: truncated=%v err=%v", rowsResult.ScanTruncated, err)
				}
				if tc.wantItems == 0 {
					if len(rows) != 0 {
						t.Fatalf("empty truncated scan returned %d rows", len(rows))
					}
					return
				}
				if len(rows) == 0 {
					t.Fatal("eligible shelf missing")
				}
				row := rows[0]
				if len(row.Items) != tc.wantItems || row.Items[0].Key != core.PluginKey(int64(tc.blocked+1)) || row.ScanTruncated != tc.wantTruncated {
					t.Fatalf("eligible shelf: items=%d truncated=%v", len(row.Items), row.ScanTruncated)
				}
			})
		})
	}
}
