package resolver

import (
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestBulkInvalidationOrdersAgainstAvailabilityWrite(t *testing.T) {
	for _, kind := range []string{"sources", "VOD"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			db := store.OpenTest(t)
			svc := New(&fakeIndexer{}, fakeHealth{}, db, testCfg(), Options{})
			defer svc.Close()
			key := core.MovieKey(1)
			now := time.Now()
			invalidate := svc.SourcesChanged
			if kind == "VOD" {
				invalidate = svc.VODCatalogChanged
			}

			// Model a queued write that holds the persistence lock and has
			// already checked its verdict in memory.
			svc.availPersistMu.Lock()
			started, done := make(chan struct{}), make(chan struct{})
			go func() {
				close(started)
				invalidate(ctx)
				close(done)
			}()
			<-started
			select {
			case <-done:
			case <-time.After(50 * time.Millisecond):
			}
			_, err := db.ExecContext(ctx, `INSERT INTO resolver_availability(rating_key,available,checked_at,expires_at,profile_key)
				VALUES(?,0,?,?,?)`, key, now.Unix(), now.Add(time.Hour).Unix(), svc.availabilityProfileKey(ctx, key))
			svc.availPersistMu.Unlock()
			<-done
			if err != nil {
				t.Fatal(err)
			}
			if verdict, ok := svc.getAvailability(ctx, int64(key)); ok {
				t.Fatalf("invalidated verdict survived in storage: %+v", verdict)
			}
		})
	}
}
