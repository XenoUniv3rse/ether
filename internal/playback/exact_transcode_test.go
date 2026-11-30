package playback

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestSelectedSourceServesAcrossSurfaces(t *testing.T) {
	for _, tc := range []struct {
		name, protocol string
		exact          bool
	}{
		{"exact jellyfin", "jellyfin", true},
		{"nonexact jellyfin", "jellyfin", false},
		{"exact plex", "plex", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, []*fakeRelease{mkv("alternate", 10000, time.Minute), mkv("selected", 20000, time.Minute)}, []string{"alternate", "selected"})
			caps := defaultCaps(tc.name)
			caps.Protocol = core.Protocol(tc.protocol)
			caps.Profiles = &core.ClientCapabilityProfiles{Transcoding: []core.ClientTranscodeProfile{{MediaType: "video", VideoCodecs: []string{"h264"}}}}
			ps, err := h.m.PrepareSurface(context.Background(), owner, movieKey, caps, "selected", tc.exact)
			if err != nil || ps == nil || ps.Resolution.Release.ID != "selected" {
				t.Fatalf("selected session %+v: %v", ps, err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("Range", "bytes=0-63")
			h.m.ServeRange(rec, req, ps.ID)
			if rec.Code != 206 || !bytes.Equal(rec.Body.Bytes(), expected("selected", 0, 64)) {
				t.Fatalf("selected source bytes: status %d, body %x", rec.Code, rec.Body.Bytes())
			}
		})
	}
}
