package trackprefs

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestScopedSelectionPrecedence(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	s := New(db)
	info := core.MediaInfo{Streams: []core.StreamInfo{{Type: "audio", Language: "en"}, {Type: "audio", Language: "fr"}, {Type: "audio", Language: "de"}, {Type: "audio", Language: "es"}}}
	key := core.EpisodeKey(123, 1, 1)
	global := Default()
	global.AudioLanguages = []string{"en"}
	if err := s.PutRules(ctx, 7, global); err != nil {
		t.Fatal(err)
	}
	scope := Scope{Device: "tv", Series: "123", Library: "1"}
	if _, changed, err := s.SelectScoped(ctx, 7, key, info, "", scope); err != nil || changed {
		t.Fatalf("empty scope changed selection: %v %v", changed, err)
	}
	for _, entry := range []struct {
		scope, id, language string
		want                int
	}{{"library", "1", "fr", 1}, {"series", "123", "de", 2}, {"device", "tv", "es", 3}} {
		languages := []string{entry.language}
		if err := s.PutScoped(ctx, 7, entry.scope, entry.id, ScopedRules{AudioLanguages: &languages}); err != nil {
			t.Fatal(err)
		}
		selected, changed, err := s.SelectScoped(ctx, 7, key, info, "", scope)
		if err != nil || !changed || selected.Audio != entry.want {
			t.Fatalf("%s: %+v %v %v", entry.scope, selected, changed, err)
		}
	}
	if err := s.Remember(ctx, 7, key, "audio", &info.Streams[0]); err != nil {
		t.Fatal(err)
	}
	selected, _, err := s.SelectScoped(ctx, 7, key, info, "", scope)
	if err != nil || selected.Audio != 0 {
		t.Fatalf("remembered choice: %+v %v", selected, err)
	}
}

func TestViewerBitrateNeverRaisesExistingCap(t *testing.T) {
	for _, tc := range []struct{ existing, preference, want int }{{2000, 8000, 2000}, {8000, 2000, 2000}, {0, 3000, 3000}, {3000, 0, 3000}} {
		if got := LimitBitrate(tc.existing, tc.preference); got != tc.want {
			t.Fatalf("limit(%d,%d) = %d, want %d", tc.existing, tc.preference, got, tc.want)
		}
	}
}

func TestScopedFieldUpdatesDoNotReplaceOtherFields(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	s := New(db)
	audio, subs := []string{"fr"}, []string{"de"}
	if err := s.PutScoped(ctx, 1, "device", "tv", ScopedRules{AudioLanguages: &audio}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutScoped(ctx, 1, "device", "tv", ScopedRules{SubtitleLanguages: &subs}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteScopedField(ctx, 1, "device", "tv", "audio"); err != nil {
		t.Fatal(err)
	}
	r, changed, err := s.ScopedRules(ctx, 1, Scope{Device: "tv"})
	if err != nil || !changed || len(r.AudioLanguages) != 0 || len(r.SubtitleLanguages) != 1 || r.SubtitleLanguages[0] != "de" {
		t.Fatalf("scope: %+v %v %v", r, changed, err)
	}
}

func TestScopedRulesDoesNotRefillAfterWrite(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	read, resume := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	s := New(db, Options{AccountLayer: func(context.Context, int64) (AccountLayer, bool) {
		if calls.Add(1) == 2 {
			close(read)
			<-resume
		}
		return AccountLayer{}, false
	}})
	done := make(chan error, 1)
	scope := Scope{Series: "123"}
	go func() {
		_, _, err := s.ScopedRules(ctx, 7, scope)
		done <- err
	}()
	<-read
	r := Default()
	r.SubtitleMode = "always"
	err := s.PutRules(ctx, 7, r)
	close(resume)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got, _, err := s.ScopedRules(ctx, 7, scope)
	if err != nil || got.SubtitleMode != "always" {
		t.Fatalf("rules after concurrent write: %+v, %v", got, err)
	}
}

func TestScopedRulesRefreshWhenViewerGenerationChanges(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	var generation uint64
	language := "en"
	s := New(db, Options{
		ViewerGeneration: func() uint64 { return generation },
		AccountLayer: func(context.Context, int64) (AccountLayer, bool) {
			return AccountLayer{Source: "plex", AudioLanguage: language, AutoSelectAudio: true}, true
		},
	})
	scope := Scope{Series: "123"}
	check := func(want string) {
		t.Helper()
		got, _, err := s.ScopedRules(ctx, 7, scope)
		if err != nil || len(got.AudioLanguages) != 1 || got.AudioLanguages[0] != want {
			t.Fatalf("scoped audio: %+v, %v", got, err)
		}
	}
	check("en")
	language = "fr"
	generation++
	check("fr")

	de := []string{"de"}
	if err := s.PutScoped(ctx, 8, "series", "123", ScopedRules{AudioLanguages: &de}); err != nil {
		t.Fatal(err)
	}
	check("fr")
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := store.MergeViewer(ctx, tx, 8, 7); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	generation++
	check("de")
}
