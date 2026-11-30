package adapters

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPluginReleaseKeepsDirectSourceIdentity(t *testing.T) {
	src := core.PlayableSource{Pattern: "release", Release: &core.ReleaseHint{
		Candidate: &core.SourceCandidate{PluginRelease: &core.PluginReleaseRef{Plugin: "soulseek", ID: "track"}},
	}}
	if got := playableSourceRelease(src, "Track"); got.DeliveryOrigin() != "soulseek" {
		t.Fatalf("delivery origin = %q for protocol %q", got.DeliveryOrigin(), got.Protocol)
	}
}
