package playback

import (
	"fmt"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func englishRequiredProfile() core.QualityProfile {
	return core.QualityProfile{
		Name:      "English Dub Only",
		MaxHeight: 1080,
		MinHeight: 720,
		ReleaseRules: []core.ReleaseRule{{
			ID:         "eng-only",
			Name:       "English audio",
			Action:     "require",
			Conditions: []core.ReleaseCondition{{Field: "language", Operator: "equals", Value: "en"}},
		}},
	}
}

func TestOpenInitialVerifiesUnknownAudioAndKeepsPlayableFallback(t *testing.T) {
	jpnOnly := mkv("jpn-untagged", 10_000, time.Minute)
	jpnOnly.AudioLanguages = []string{"jpn"}

	dualEng := mkv("dual-eng", 10_000, time.Minute)
	dualEng.AudioLanguages = []string{"jpn", "eng"}

	h := newHarness(t, []*fakeRelease{jpnOnly, dualEng}, []string{"jpn-untagged", "dual-eng"})
	h.catalog.titles[movieKey].Language = "ja"
	profile := englishRequiredProfile()
	h.m.deps.SelectProfile = func(core.ClientCaps, *core.User, string) core.QualityProfile { return profile }
	h.resolver.candidates = []core.Release{
		{ID: "jpn-untagged", Name: "[SubsPlease] One Piece - 001 (1080p).mkv", Info: releaseparse.Parse("[SubsPlease] One Piece - 001 (1080p).mkv")},
		{ID: "dual-eng", Name: "[Group] One Piece - 001 [Dual Audio].mkv", Info: releaseparse.Parse("[Group] One Piece - 001 [Dual Audio].mkv")},
	}

	ps := h.prepare(owner, movieKey, "c1")
	if ps.Resolution.Release.ID != "dual-eng" {
		t.Fatalf("Prepare selected %s, want dual-eng after rejecting Japanese-only probe", ps.Resolution.Release.ID)
	}
	h.m.Stop(ps.ID)

	// A playable original remains available when neither release has English.
	jpnSpa := mkv("dual-spa", 10_000, time.Minute)
	jpnSpa.AudioLanguages = []string{"jpn", "spa"}
	h2 := newHarness(t, []*fakeRelease{jpnOnly, jpnSpa}, []string{"jpn-untagged", "dual-spa"})
	h2.catalog.titles[movieKey].Language = "ja"
	h2.m.deps.SelectProfile = func(core.ClientCaps, *core.User, string) core.QualityProfile { return profile }
	h2.resolver.candidates = []core.Release{
		{ID: "jpn-untagged", Name: "[SubsPlease] One Piece - 001 (1080p).mkv", Info: releaseparse.Parse("[SubsPlease] One Piece - 001 (1080p).mkv")},
		{ID: "dual-spa", Name: "[Group] One Piece - 001 [Dual Audio].mkv", Info: releaseparse.Parse("[Group] One Piece - 001 [Dual Audio].mkv")},
	}

	fallback := h2.prepare(owner, movieKey, "c2")
	if fallback.Resolution.Release.ID != "jpn-untagged" || fallback.AudioFallback == nil {
		t.Fatalf("Prepare selected %s without the expected original-audio fallback", fallback.Resolution.Release.ID)
	}
}

func TestOpenInitialBoundsLanguageSearchWithUnverifiedCandidates(t *testing.T) {
	var fakes []*fakeRelease
	var ids []string
	var cands []core.Release
	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("u%d", i)
		fr := mkv(id, 10_000, time.Minute)
		if i <= 4 {
			fr.AudioLanguages = []string{"jpn"}
		} else {
			fr.AudioLanguages = []string{"jpn", "eng"}
		}
		fakes = append(fakes, fr)
		ids = append(ids, id)
		name := fmt.Sprintf("[Group%d] One Piece - 001 [Dual Audio].mkv", i)
		cands = append(cands, core.Release{ID: id, Name: name, Info: releaseparse.Parse(name)})
	}

	h := newHarness(t, fakes, ids)
	h.m.opts.MaxAttempts = 8
	h.catalog.titles[movieKey].Language = "ja"
	profile := englishRequiredProfile()
	h.m.deps.SelectProfile = func(core.ClientCaps, *core.User, string) core.QualityProfile { return profile }
	h.resolver.candidates = cands

	ps := h.prepare(owner, movieKey, "c1")
	if ps.Resolution.Release.ID != ids[0] || ps.AudioFallback == nil {
		t.Fatalf("Prepare selected %s without the expected original-audio fallback", ps.Resolution.Release.ID)
	}
	if got := h.engine.openCount(); got > 3 {
		t.Fatalf("opened %d candidates, want at most 3", got)
	}
}
