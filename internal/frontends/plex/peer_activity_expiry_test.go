package plex

import (
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
)

func TestPeerActivityExpiresAfterLastUpdate(t *testing.T) {
	var elapsed atomic.Int64
	f := newFixture(func(d *testServerDeps) {
		d.DisableEnrichment = true
		setDepsNow(d, func() time.Time { return fixedNow.Add(time.Duration(elapsed.Load())) })
	})
	defer f.srv.Close()
	cl := &clusterState{s: f.srv, origin: "node-b"}
	notify := func(event, id string) {
		a := model.Activity{UUID: id, Type: "subtitle.download", UserID: ownerUser.ID, Title: "Downloading subtitles"}
		data, _ := json.Marshal(struct{ NotificationContainer model.NotificationContainer }{model.NotificationContainer{
			Type: "activity", Size: 1, ActivityNotification: []model.ActivityNotification{{Event: event, UUID: id, Activity: &a}},
		}})
		ev, _ := json.Marshal(notifyEvent{UserID: ownerUser.ID, Type: "activity", Data: data})
		cl.onNotify(frontend.TagClusterMessage("node-a", ev))
	}
	checkCount := func(want float64) {
		t.Helper()
		rec := f.get(t, "/activities", jsonAccept...)
		if got := decodeJSON(t, rec)["size"]; got != want {
			t.Fatalf("activities = %v, want %v: %s", got, want, rec.Body)
		}
	}
	notify("started", "remote-task")
	notify("started", "completed-task")
	checkCount(2)
	notify("ended", "completed-task")
	checkCount(1)
	elapsed.Add(int64(peerActivityTTL / 2))
	notify("updated", "remote-task")
	elapsed.Add(int64(peerActivityTTL / 2))
	checkCount(1)
	elapsed.Add(int64(peerActivityTTL))
	checkCount(0)
}
