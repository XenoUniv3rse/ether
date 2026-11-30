package plex

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestDownloadQueueResumesOnRemount(t *testing.T) {
	ctx := context.Background()
	f := newDownloadFixture(t, true)
	deps := f.srv.currentTestDeps()
	if err := f.srv.Close(); err != nil {
		t.Fatal(err)
	}
	deps.DB = store.OpenTest(t)
	f.remux.block = make(chan struct{})
	f.srv = newTestServer(deps)
	defer f.srv.Close()
	adapter := Frontend{Server: f.srv}
	first, err := adapter.Mount(ctx, deps.Host)
	if err != nil {
		t.Fatal(err)
	}
	qid := f.queue(t)
	path := "/downloadQueue/" + itoa(qid) + "/add?key=" + fightClub.Key.String()
	if rec := f.do(t, http.MethodPost, path, ownerToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	waitRun := func(want int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			f.remux.mu.Lock()
			got := len(f.remux.requests)
			f.remux.mu.Unlock()
			if got == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("remux run %d never started", want)
	}
	waitRun(1)
	if err := first.Close(ctx); err != nil {
		t.Fatal(err)
	}
	second, err := adapter.Mount(ctx, deps.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(ctx)
	waitRun(2)
	close(f.remux.block)
	f.waitStatus(t, qid, downloadAvailable)
}
