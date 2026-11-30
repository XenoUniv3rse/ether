package app

import (
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/favorites"
	"github.com/braedonsaunders/ether/internal/state"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestFavoriteEpisodeCandidatesSkipHiddenShow(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	favs, err := favorites.New(favorites.Options{
		DB: db, Marked: state.New(db, state.Options{}).Playlists().(core.TransactionalMarkedPlaylists),
		Active:  func(_ context.Context, id int64) (*core.User, error) { return &core.User{ID: id}, nil },
		Allowed: func(context.Context, *core.User, favorites.Subject) bool { return true },
		Changed: func(context.Context, int64, favorites.Subject) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	key := core.ShowKey(201)
	if err := cat.UpsertDetailedTitle(ctx, core.Title{
		Key: key, Type: core.TypeShow, Title: "Hidden", IDs: core.IDs{TMDB: 201}, Adult: true,
	}); err != nil {
		t.Fatal(err)
	}
	viewer := &core.User{ID: 1}
	if _, err := favs.Set(ctx, viewer, favorites.Subject{Kind: favorites.KindTitle, ID: key.String()}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := cat.Get(ctx, key); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("hidden show returned %v", err)
	}
	a := &App{catalog: cat, favorites: favs}
	if episodes, err := a.favoriteEpisodeCandidates(ctx, viewer); err != nil || len(episodes) != 0 {
		t.Fatalf("hidden favorite returned episodes=%v error=%v", episodes, err)
	}
}
