package screens

import (
	"context"
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestPublishStoreRetriesFailedLoad(t *testing.T) {
	db := store.OpenTest(t)
	ctx := context.Background()
	if err := NewPublishStore(db).Set(ctx, "plugin", "screen", "home", "app", false); err != nil {
		t.Fatal(err)
	}
	p := NewPublishStore(db)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	p.Published(canceled, "plugin", "screen", "home", "app", true)
	if p.Published(ctx, "plugin", "screen", "home", "app", true) {
		t.Fatal("saved off switch missing after retry")
	}
}

func TestOverlayOrderLoadsAfterFailedReadOrEarlyWrite(t *testing.T) {
	db := store.OpenTest(t)
	ctx := context.Background()
	want := []string{"first", "second"}
	if err := NewPublishStore(db).SetOverlayOrder(ctx, "app", want); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	p := NewPublishStore(db)
	p.OverlayOrder(canceled, "app")
	if got := p.OverlayOrder(ctx, "app"); !slices.Equal(got, want) {
		t.Fatalf("after failed read: %v", got)
	}
	p = NewPublishStore(db)
	if err := p.SetOverlayOrder(ctx, "other", []string{"third"}); err != nil {
		t.Fatal(err)
	}
	if got := p.OverlayOrder(ctx, "app"); !slices.Equal(got, want) {
		t.Fatalf("after early write: %v", got)
	}
}
