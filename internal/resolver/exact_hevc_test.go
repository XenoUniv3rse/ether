package resolver

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/transcode"
)

func TestStreamingCapsShapeDelivery(t *testing.T) {
	for _, tc := range []struct {
		name, release string
		caps          core.ClientCaps
	}{
		{"height and bitrate", "The.Signal.1999.1080p.WEB-DL.H264-GRP", core.ClientCaps{MaxHeight: 480, MaxBitrateKbps: 1500, VideoCodecs: []string{"h264"}}},
		{"HEVC to H.264", "The.Signal.1999.1080p.WEB-DL.HEVC-GRP", core.ClientCaps{VideoCodecs: []string{"h264"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&fakeIndexer{releases: []core.Release{rel("only", tc.release, 4000)}}, fakeHealth{}, nil, testCfg(), Options{})
			defer s.Close()
			req := core.ResolveRequest{Title: matrixTitle(), Client: tc.caps}
			got, err := s.Resolve(context.Background(), req)
			if err != nil || got == nil || got.Release.ID != "only" {
				t.Fatalf("resolve: %v, want sole source", err)
			}
			info := core.MediaInfo{Container: "mp4", BitrateKbps: 6000, Streams: []core.StreamInfo{
				{Type: "video", Codec: got.Release.Info.VideoCodec, Width: 1920, Height: got.Release.Info.Height},
			}}
			d := transcode.Decide(info, tc.caps, core.DecideOptions{DirectPlay: true, DirectStream: true, AudioStream: -1}, transcode.Policy{HEVCEncoder: true, HEVCHardware: true})
			if d.Kind != core.DecisionTranscode || d.VideoCopy || d.VideoCodec != "h264" || d.AudioStream != -1 || d.AudioCodec != "" ||
				tc.caps.MaxHeight > 0 && d.MaxHeight > tc.caps.MaxHeight || tc.caps.MaxBitrateKbps > 0 && d.BitrateKbps > tc.caps.MaxBitrateKbps {
				t.Fatalf("incompatible output: %+v", d)
			}
			req.Client.Download = true
			if _, err := s.Resolve(context.Background(), req); err == nil {
				t.Fatal("download accepted a source outside its native-file limits")
			}
		})
	}
}

func TestInfuseAndTVOSPoolPicksHEVCOverAV1UnlessAdvertised(t *testing.T) {
	pool := []core.Release{
		rel("av1", "The.Signal.1999.1080p.WEB-DL.DDP5.1.AV1-GRP", 3500),
		rel("hevc", "The.Signal.1999.1080p.WEB-DL.DDP5.1.HEVC-GRP", 3500),
	}
	cfg := testCfg()
	for i := range cfg.Quality.Profiles {
		cfg.Quality.Profiles[i].CustomFormatScores[core.CodecFormat("av1")] = 30
	}

	for _, tc := range []struct {
		name string
		caps core.ClientCaps
		want string
	}{
		{
			name: "Infuse-Direct on AppleTV without declared codecs picks HEVC",
			caps: core.ClientCaps{Protocol: "jellyfin", Product: "Infuse-Direct", DeviceName: "AppleTV", MaxHeight: 2160},
			want: "hevc",
		},
		{
			name: "Swiftfin on tvOS picks HEVC",
			caps: core.ClientCaps{Protocol: "jellyfin", Product: "Swiftfin", Platform: "tvOS", MaxHeight: 2160},
			want: "hevc",
		},
		{
			name: "Infuse with apple-tv floor codecs picks HEVC",
			caps: core.ClientCaps{Protocol: "jellyfin", Product: "Infuse-Direct", DeviceName: "AppleTV", MaxHeight: 2160, VideoCodecs: []string{"h264", "hevc"}},
			want: "hevc",
		},
		{
			name: "Client that explicitly advertises AV1 can still get AV1",
			caps: core.ClientCaps{Protocol: "jellyfin", Product: "Infuse-Direct", DeviceName: "AppleTV", MaxHeight: 2160, VideoCodecs: []string{"h264", "hevc", "av1"}},
			want: "av1",
		},
		{
			name: "Plex Apple TV profile without AV1 picks HEVC unchanged",
			caps: core.ClientCaps{Protocol: "plex", PreserveEmptyVideoCodecs: true, Product: "Plex for Apple TV", Platform: "tvOS", Device: "Apple TV", MaxHeight: 2160, VideoCodecs: []string{"h264", "hevc"}},
			want: "hevc",
		},
		{
			name: "Plex client with unrestricted codecs is unchanged",
			caps: core.ClientCaps{Protocol: "plex", PreserveEmptyVideoCodecs: true, Product: "Plex for Windows", Platform: "Windows", MaxHeight: 2160},
			want: "av1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idx := &fakeIndexer{releases: pool}
			s := New(idx, fakeHealth{}, nil, cfg, Options{})
			defer s.Close()
			got, err := s.Resolve(context.Background(), core.ResolveRequest{Title: matrixTitle(), Client: tc.caps})
			if err != nil || got == nil || got.Release.ID != tc.want {
				t.Fatalf("got %+v (err=%v), want %s", got, err, tc.want)
			}
		})
	}
}
