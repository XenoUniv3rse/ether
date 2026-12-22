package adapters_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

func TestHistoryRecapHonorsPluginViewerVisibility(t *testing.T) {
	h := newKindTestHarness(t, 250*time.Millisecond, nil)
	ctx := context.Background()
	const pluginID, kind = "community.example.recap", "films"
	installStudioManifest(t, h.mgr, map[string]any{
		"id": pluginID, "version": "1.0.0", "name": "Recap films",
		"ether": map[string]any{
			"protocol": 1, "kind": "content", "summary": "Recap fixture",
			"runtime":      map[string]any{"kind": "hosted", "entry": "dist/plugin.js"},
			"capabilities": []string{"catalog_provider", "kind_resolver"},
			"contributes": map[string]any{"mediaKinds": []any{map[string]any{
				"key": kind, "label": "Films", "media": "video",
				"library": map[string]any{"name": "Films", "card": "poster"},
				"levels":  []any{map[string]any{"key": "film", "label": "Film", "playable": true}},
				"present": map[string]any{"plex": map[string]any{"base": "movie"}},
				"browse":  map[string]any{"sorts": []string{"title"}},
				"sync":    map[string]any{"mode": "push"},
			}}},
		},
	}, nil)
	if _, err := h.items.KindUpsert(ctx, pluginID, kind, []core.KindItem{
		{ID: "hidden", Level: "film", Title: "Hidden", Playable: true},
		{ID: "visible", Level: "film", Title: "Visible", Playable: true},
	}); err != nil {
		t.Fatal(err)
	}
	hidden, libID, err := h.items.GetByExternal(ctx, pluginID, kind, "hidden")
	if err != nil {
		t.Fatal(err)
	}
	visible, _, err := h.items.GetByExternal(ctx, pluginID, kind, "visible")
	if err != nil {
		t.Fatal(err)
	}
	viewer := h.users[1]
	if _, err := h.db.ExecContext(ctx, `INSERT INTO favorites_items(viewer_id, kind, subject_id, added_at, sort_order)
		VALUES (?, 'title', ?, 1, 0)`, viewer.ID, strconv.FormatInt(int64(hidden.Key), 10)); err != nil {
		t.Fatal(err)
	}
	if err := h.libs.SetRules(ctx, libID, []core.LibraryExclusion{{
		Action: "hide", Match: "all",
		Rules: []core.CollectionRule{{Field: "viewer", Op: "is", Value: json.RawMessage(`{"favorite":true}`)}},
	}}, "show"); err != nil {
		t.Fatal(err)
	}
	if err := h.state.ScrobbleMany(ctx, viewer.ID, []core.RatingKey{hidden.Key, visible.Key}); err != nil {
		t.Fatal(err)
	}
	recap, err := h.experienceFor(t, "plex").HistoryRecap(ctx, viewer, frontend.RecapQuery{Period: "year"})
	if err != nil || recap.Plays != 1 {
		t.Fatalf("recap should count only the non-favorite film, got %d plays: %v", recap.Plays, err)
	}
}
