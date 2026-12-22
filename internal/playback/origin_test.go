package playback

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

type originSrc struct{ fakeOriginless }

func (originSrc) Origin() string { return "TorBox" }

type blankOriginSrc struct{ fakeOriginless }

func (blankOriginSrc) Origin() string { return "" }

type fakeOriginless struct{ core.MediaSource }

func TestSourceOrigin(t *testing.T) {
	cases := []struct {
		src     core.MediaSource
		release core.Release
		want    string
	}{
		{originSrc{}, core.Release{Protocol: core.ProtocolTorrent}, "TorBox"},
		{fakeOriginless{}, core.Release{Protocol: core.ProtocolUsenet, NZBRef: "release"}, "Usenet"},
		{fakeOriginless{}, core.Release{Protocol: core.ProtocolTorrent}, "Debrid"},
		{fakeOriginless{}, core.Release{Protocol: core.ProtocolHTTP}, "HTTP"},
		{blankOriginSrc{}, core.Release{Protocol: core.ProtocolUsenet, NZBRef: "release"}, "Usenet"},
		{fakeOriginless{}, core.Release{}, ""},
		{blankOriginSrc{}, core.Release{Protocol: "direct", Indexer: "soulseek"}, "soulseek"},
	}
	for _, c := range cases {
		if got := sourceOrigin(c.src, c.release); got != c.want {
			t.Errorf("sourceOrigin(%T, %q) = %q, want %q", c.src, c.release.Protocol, got, c.want)
		}
	}
}
