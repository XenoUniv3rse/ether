package plex

import (
	"context"
	"net/http"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/safety"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestDownloadQueueReAddCompletedAfterDayRollover(t *testing.T) {
	f := newDownloadFixture(t, true)
	cfg := f.srv.cfg()
	cfg.Downloads.AllowFriends = true
	setDownloadConfig(f, cfg)
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	svc, err := safety.New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFriendsDownloads(func() bool { return true })
	svc.SetDownloadDefaults(func() core.DownloadAllowance { return core.DownloadAllowance{} })
	f.srv.setTestPolicy(svc)
	if err := svc.Put(ctx, friendUser.ID, safety.Policy{DownloadLimitUnit: "titles", DownloadLimitAmount: 1, DownloadLimitPeriod: "day"}); err != nil {
		t.Fatal(err)
	}

	qid := f.queueAs(t, friendToken, "")
	add := func(k string) {
		rec := f.do(t, http.MethodPost, "/downloadQueue/"+itoa(qid)+"/add?keys=/library/metadata/"+k, friendToken, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("add %s: %d %s", k, rec.Code, rec.Body.String())
		}
	}
	add(fightClub.Key.String())
	f.waitItemStatusAs(t, qid, friendToken, fightClub.Key, downloadAvailable)
	first := f.findItemAs(t, qid, friendToken, fightClub.Key)
	id := int64(first["id"].(float64))

	// Simulate UTC midnight passing: yesterday's usage row.
	if _, err := db.ExecContext(ctx, `UPDATE safety_download_usage SET day='2000-01-01'`); err != nil {
		t.Fatal(err)
	}
	// Today's one slot goes to a new title.
	add(alien.Key.String())
	f.waitItemStatusAs(t, qid, friendToken, alien.Key, downloadAvailable)

	// Client re-posts the already-finished title.
	add(fightClub.Key.String())
	again := f.findItemAs(t, qid, friendToken, fightClub.Key)
	rec := f.do(t, http.MethodGet, "/downloadQueue/"+itoa(qid)+"/item/"+itoa(id)+"/media", friendToken, nil)
	if again["id"] != first["id"] || again["status"] != downloadAvailable || rec.Code != http.StatusOK {
		t.Fatalf("re-added completed download has status %v and media response %d", again["status"], rec.Code)
	}
}
