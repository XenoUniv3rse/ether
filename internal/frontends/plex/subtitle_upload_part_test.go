package plex

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestSubtitleUploadAfterVariantPick(t *testing.T) {
	f, _ := newSubtitleFixture(t)
	key := fightClub.Key.String()
	// State left by handleSubtitlePick on a variant Part (id 999 != key).
	prev := sidecar("en", "ether-subtitle:picked-en")
	f.srv.selections.update(ownerUser.ID, int64(fightClub.Key), func(sel *selection) {
		sel.subtitle, sel.subtitleSet, sel.subtitleStream, sel.subtitlePart = -1, true, &prev, 999
	})
	body := []byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n\n")
	if rec := f.requestBody(t, http.MethodPost, "/library/metadata/"+key+"/subtitles?title=movie.en.srt&format=srt", body, nil); rec.Code != http.StatusOK {
		t.Fatalf("upload: %d", rec.Code)
	}
	sel := f.srv.selections.get(ownerUser.ID, int64(fightClub.Key))
	uploadID := externalID(fightClub.Key, "ether-subtitle:upload-movie.en.srt")
	found, selected := false, false
	for _, tag := range subtitleTags(f.get(t, "/library/metadata/"+key).Body.String()) {
		if strings.Contains(tag, fmt.Sprintf(`id="%d"`, uploadID)) {
			found = true
			selected = strings.Contains(tag, `selected="1"`)
		}
	}
	if !found || !selected {
		t.Fatalf("uploaded track found=%v selected=%v (subtitlePart=%d stale)", found, selected, sel.subtitlePart)
	}
}
