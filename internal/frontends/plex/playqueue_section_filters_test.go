package plex

import (
	"net/http"
	"testing"
)

func TestPlayQueueSectionUnwatched(t *testing.T) {
	f := newFixture()
	defer f.srv.Close()
	f.state.set(ownerUser.ID, ws(alien.Key, 0, 1))
	for _, path := range []string{"/library/sections/1/all?type=1&unwatched=1", "/library/sections/1/unwatched"} {
		t.Run(path, func(t *testing.T) {
			rec := f.request(t, http.MethodPost, "/playQueues?type=video&uri="+urlEsc("library://x/directory/"+urlEsc(path)), map[string]string{"Accept": "application/json"})
			if rec.Code != http.StatusOK {
				t.Fatalf("playQueue: %d %s", rec.Code, rec.Body.String())
			}
			items, _ := decodeJSON(t, rec)["Metadata"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["title"] != "Fjord Harbor" {
				t.Fatalf("unwatched queue items = %v", items)
			}
		})
	}
}
