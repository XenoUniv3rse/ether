package adapters

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plugins"
)

// NormalizeManualSource checks the active plugin declaration and its current
// grants. FetchNZB and the stream engine recheck them when opening the source.
func (s *StreamSources) NormalizeManualSource(ctx context.Context, src core.ManualTitleSource) (core.ManualTitleSource, error) {
	mgr := s.manager()
	if mgr == nil || len(src.Ref) > 4096 || strings.TrimSpace(src.Ref) == "" {
		return core.ManualTitleSource{}, core.ErrUnsupported
	}
	rec, err := mgr.Get(ctx, src.Plugin)
	if err != nil || !rec.Enabled || !rec.Manifest.HasCapability(plugins.CapStreamSource) {
		return core.ManualTitleSource{}, core.ErrUnsupported
	}
	switch src.Kind {
	case "file":
		if s.isRemote(ctx, src.Plugin) {
			file, err := s.validateRemoteFile(ctx, src.Plugin, src.Ref)
			if err != nil {
				return core.ManualTitleSource{}, core.ErrUnsupported
			}
			src.Ref = file.full
		} else {
			path, _, err := s.validateLocalFile(ctx, src.Plugin, src.Ref)
			if err != nil {
				return core.ManualTitleSource{}, core.ErrUnsupported
			}
			src.Ref = path
		}
	case "lazy":
	default:
		return core.ManualTitleSource{}, core.ErrUnsupported
	}
	return src, nil
}

func (s *StreamSources) SetManualSource(fn func(context.Context, core.RatingKey) (core.ManualTitleSource, error)) {
	s.manualSource = fn
}

func (s *StreamSources) attachedReleases(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
	if req.AttachedKey == 0 || s.manualSource == nil {
		return nil, nil
	}
	src, err := s.manualSource(ctx, req.AttachedKey)
	if err != nil || src.Plugin == "" {
		return nil, err
	}
	src, err = s.NormalizeManualSource(ctx, src)
	if err != nil {
		return nil, nil
	}
	rec, err := s.manager().Get(ctx, src.Plugin)
	if err != nil {
		return nil, err
	}
	spec := etherStream{ReleaseName: req.Title}
	if src.Kind == "file" {
		spec.File, spec.ReleaseName = src.Ref, filepath.Base(src.Ref)
	} else {
		spec.ID, spec.Lazy = src.Ref, true
	}
	rel, ok := s.directRelease(ctx, rec, req, spec)
	if !ok {
		return nil, nil
	}
	if req.Type == core.TypeEpisode {
		rel.Info.Seasons, rel.Info.Episodes = []int{req.Season}, []int{req.Episode}
		rel.Info.AirDate = ""
	}
	rel.ID = fmt.Sprintf("attached:%x", sha256.Sum256([]byte(rel.GUID)))
	rel.Indexer = rec.Name
	return []core.Release{rel}, nil
}
