package catalog

import (
	"bytes"
	"context"
	"database/sql"

	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestManualTitleIdentityRestores(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := store.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c, err := New(db, nil, config.Catalog{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	in := ManualTitleInput{Type: "other", Title: "Family archive", Year: 1999}
	source := core.ManualTitleSource{Plugin: "example.files", Kind: "file", Ref: "/films/archive.mkv"}
	title, err := c.CreateManualTitle(ctx, in, nil, &source)
	if err != nil {
		t.Fatal(err)
	}
	if !title.Key.Allocated() || title.ContentRating != "Unrated" || !title.IsReleased(time.Now()) {
		t.Fatalf("unexpected manual title: %+v", title)
	}
	var dump bytes.Buffer
	if err := store.ExportLogical(ctx, db, &dump); err != nil {
		t.Fatal(err)
	}
	assertStored := func(c *Catalog) {
		t.Helper()
		got, err := c.Get(ctx, title.Key)
		if err != nil || got.Key != title.Key || got.ManualType != "other" || got.Title != in.Title || got.Year != in.Year {
			t.Fatalf("stored title: %+v, %v", got, err)
		}
		if attached, err := c.ManualSource(ctx, title.Key); err != nil || attached != source || !got.AttachedSource {
			t.Fatalf("manual source or its attached flag did not survive restore: %v", err)
		}
		if exists, err := c.HasManualSource(ctx, source); err != nil || !exists {
			t.Fatalf("manual source reverse lookup: exists=%v, err=%v", exists, err)
		}
		page, err := c.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie}, Limit: 8})
		if err != nil || len(page.Items) != 1 || page.Items[0].Key != title.Key {
			t.Fatalf("browse: %+v, %v", page, err)
		}
		restricted, err := c.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie, MaxContentRating: "PG"}, Limit: 8})
		if err != nil || len(restricted.Items) != 0 {
			t.Fatalf("restricted browse: %+v, %v", restricted, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted, err := New(reopened, nil, config.Catalog{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	assertStored(restarted)
	for _, dialect := range []store.Dialect{store.SQLite, store.Postgres} {
		t.Run(string(dialect), func(t *testing.T) {
			target, err := store.Open(ctx, t.TempDir())
			if dialect == store.Postgres {
				if err == nil {
					target.Close()
				}
				dsn := os.Getenv(store.TestPostgresEnv)
				if dsn == "" {
					t.Skip("PostgreSQL is not configured")
				}
				target, err = store.OpenTestPostgres(ctx, dsn)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer target.Close()
			if err := store.ImportLogical(ctx, target, bytes.NewReader(dump.Bytes())); err != nil {
				t.Fatal(err)
			}
			restored, err := New(target, nil, config.Catalog{}, slog.Default())
			if err != nil {
				t.Fatal(err)
			}
			assertStored(restored)
			next, err := restored.CreateManualTitle(ctx, in, nil, nil)
			if err != nil || next.Key == title.Key {
				t.Fatalf("identity reused: %+v, %v", next, err)
			}
		})
	}
}

func TestManualTitleLockSurvivesProviderRefresh(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	c, err := New(db, nil, config.Catalog{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	key := core.MovieKey(77)
	title := core.Title{Key: key, Type: core.TypeMovie, Title: "Source title", Summary: "Source summary", Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
	opts := upsertOpts{detail: true, browsable: true, replaceMetadata: true}
	if err := c.upsert(ctx, title, opts); err != nil {
		t.Fatal(err)
	}
	edit := TitleEdit{Fields: map[string]json.RawMessage{"title": json.RawMessage(`"Owner title"`)}}
	if err := c.EditTitle(ctx, key, edit); err != nil {
		t.Fatal(err)
	}
	title.Title, title.Summary = "Updated source title", "Updated source summary"
	if err := c.upsert(ctx, title, opts); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(ctx, key)
	if err != nil || got.Title != "Owner title" || got.Summary != title.Summary {
		t.Fatalf("after refresh: %+v, %v", got, err)
	}
	if err := c.EditTitle(ctx, key, TitleEdit{Reset: []string{"title"}}); err != nil {
		t.Fatal(err)
	}
	got, err = c.Get(ctx, key)
	if err != nil || got.Title != title.Title {
		t.Fatalf("after reset: %+v, %v", got, err)
	}
}

func TestManualShowEpisodeKeysRestore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	open := func(root string) (*sql.DB, *Catalog) {
		t.Helper()
		db, err := store.Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		c, err := New(db, nil, config.Catalog{}, slog.Default())
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		return db, c
	}
	db, c := open(root)
	show, err := c.CreateManualTitle(ctx, ManualTitleInput{Type: "show", Title: "Family films", Seasons: []ManualSeasonInput{{
		Number: 1, Title: "Trips", Episodes: []ManualEpisodeInput{{Number: 1, Title: "Train"}, {Number: 2, Title: "Ferry"}},
	}}}, nil, nil)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	layout, err := c.EpisodeLayout(ctx, show.Key)
	if err != nil || len(layout.Episodes) != 2 || len(layout.Seasons) != 1 {
		db.Close()
		t.Fatalf("manual layout: %+v, %v", layout, err)
	}
	seasonKey, first, second := layout.Seasons[1], layout.Episodes[0].Key, layout.Episodes[1].Key
	check := func(c *Catalog) {
		t.Helper()
		seasons, err := c.Children(ctx, show.Key)
		if err != nil || len(seasons) != 1 || seasons[0].Key != seasonKey || seasons[0].Title != "Trips" {
			t.Fatalf("seasons: %+v, %v", seasons, err)
		}
		episodes, err := c.Children(ctx, seasonKey)
		if err != nil || len(episodes) != 2 || episodes[0].Key != first || episodes[1].Key != second || episodes[0].ParentKey != seasonKey {
			t.Fatalf("episodes: %+v, %v", episodes, err)
		}
		next, err := c.NextStoredEpisode(ctx, first)
		if err != nil || next.Key != second {
			t.Fatalf("next episode: %+v, %v", next, err)
		}
	}
	for _, edit := range []TitleEdit{
		{Fields: map[string]json.RawMessage{"episode": json.RawMessage(`3`)}},
		{Reset: []string{"episode"}},
	} {
		if err := c.EditTitle(ctx, first, edit); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	check(c)

	var backup bytes.Buffer
	if err := store.ExportLogical(ctx, db, &backup); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, restarted := open(root)
	defer reopened.Close()
	check(restarted)
	for _, dialect := range []store.Dialect{store.SQLite, store.Postgres} {
		t.Run(string(dialect), func(t *testing.T) {
			var target *sql.DB
			if dialect == store.Postgres {
				dsn := os.Getenv(store.TestPostgresEnv)
				if dsn == "" {
					t.Skip("PostgreSQL is not configured")
				}
				target, err = store.OpenTestPostgres(ctx, dsn)
			} else {
				target, err = store.Open(ctx, t.TempDir())
			}
			if err != nil {
				t.Fatal(err)
			}
			defer target.Close()
			if err := store.ImportLogical(ctx, target, bytes.NewReader(backup.Bytes())); err != nil {
				t.Fatal(err)
			}
			restored, err := New(target, nil, config.Catalog{}, slog.Default())
			if err != nil {
				t.Fatal(err)
			}
			check(restored)
		})
	}
}

func TestManualEpisodeLockSurvivesProviderRefresh(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	c, err := New(db, nil, config.Catalog{}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	show := core.Title{Key: core.ShowKey(77), Type: core.TypeShow, Title: "The show", IDs: core.IDs{TMDB: 77, TVDB: 81}}
	opts := upsertOpts{detail: true, browsable: true, replaceMetadata: true}
	if err := c.upsert(ctx, show, opts); err != nil {
		t.Fatal(err)
	}
	canonical := core.Title{Key: core.EpisodeKey(77, 1, 1), Type: core.TypeEpisode, ShowKey: show.Key, ShowIDs: show.IDs,
		Season: 1, Episode: 1, Title: "Original", Released: metadataDate("2020-01-01")}
	for _, source := range []core.MetadataSourceID{core.MetadataTMDB, core.MetadataTVDB} {
		t.Run(string(source), func(t *testing.T) {
			row := canonical
			if err := c.upsert(ctx, row, opts); err != nil {
				t.Fatal(err)
			}
			refresh := func() error {
				if source == core.MetadataTMDB {
					return c.upsert(ctx, row, opts)
				}
				order := core.EpisodeOrder{Source: source, Kind: core.OrderAired}
				if err := c.storeOrderManifest(ctx, &show, order, []core.SeasonSummary{{Season: 1, EpisodeCount: 1}}); err != nil {
					return err
				}
				seasons, _, err := c.orderManifest(ctx, show.Key, order)
				if err != nil {
					return err
				}
				if _, err := db.Exec(`INSERT INTO catalog_episode_order(show_key,provider,order_kind) VALUES(?,?,?) ON CONFLICT DO NOTHING`, show.Key, source, order.Kind); err != nil {
					return err
				}
				return c.storeOrderSeason(ctx, &show, order, seasons[0], []core.EpisodeDetail{{
					Ref: core.ProviderRef{Source: source, ID: "81:1:1"}, Season: 1, Episode: 1, Title: row.Title, AirDate: "2020-01-01",
				}})
			}
			if err := refresh(); err != nil {
				t.Fatal(err)
			}
			if err := c.EditTitle(ctx, row.Key, TitleEdit{Fields: map[string]json.RawMessage{"title": json.RawMessage(`"Owner title"`)}}); err != nil {
				t.Fatal(err)
			}
			row.Title = "Refreshed"
			if err := refresh(); err != nil {
				t.Fatal(err)
			}
			got, err := c.StoredTitle(ctx, row.Key)
			if err != nil || got.Title != "Owner title" {
				t.Fatalf("locked episode: %+v, %v", got, err)
			}
			if err := c.EditTitle(ctx, row.Key, TitleEdit{ResetAll: true}); err != nil {
				t.Fatal(err)
			}
			got, err = c.StoredTitle(ctx, row.Key)
			if err != nil || got.Title != "Refreshed" {
				t.Fatalf("reset episode: %+v, %v", got, err)
			}
		})
	}
}
