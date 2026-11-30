package plex

import (
	"context"
	"net/url"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
)

type plexMetaCtxKey struct{}

type plexMetaBatch struct {
	rows  map[frontend.RatingKey]frontend.CachedMetadataOverlay
	guids map[frontend.RatingKey]string
}

func (s *Server) plexMetaOn() bool {
	if s == nil || s.libraryMetadata() == nil || !s.hasConfig() {
		return false
	}
	cfg := s.cfg()
	return cfg.Plex.Claimed && cfg.Plex.PlexMetadataOn()
}

// withPlexMeta preloads cached Plex overlays for keys. schedule=false
// (stored-only list pages) only reads what is cached: a section walk
// must not mint refresh work — and its writes — for every page it passes.
func (s *Server) withPlexMeta(ctx context.Context, keys []frontend.RatingKey, guids map[frontend.RatingKey]string, schedule, searchIdentity bool) context.Context {
	if !s.plexMetaOn() {
		return ctx
	}
	metaSrc := s.libraryMetadata()
	batch, _ := ctx.Value(hubTitlePageKey{}).(hubTitlePage)
	cached := batch.plexMeta
	if !batch.hasPlexMeta || searchIdentity {
		cached = metaSrc.CachedMany(ctx, keys)
	}
	if !schedule {
		return context.WithValue(ctx, plexMetaCtxKey{}, plexMetaBatch{rows: cached, guids: guids})
	}
	now := s.now()
	refresh := make([]frontend.RatingKey, 0, len(keys))
	seen := map[frontend.RatingKey]bool{}
	for _, k := range keys {
		if k == 0 || seen[k] {
			continue
		}
		seen[k] = true
		guid := guids[k]
		if guid == "" {
			continue
		}
		row, ok := cached[k]
		if !ok || row.Stale(now) || row.GUID != guid {
			refresh = append(refresh, k)
		}
	}
	metaSrc.Schedule(refresh...)
	return context.WithValue(ctx, plexMetaCtxKey{}, plexMetaBatch{rows: cached, guids: guids})
}

// withCachedPlexMeta batches the overlays and their identity proofs for
// queue and playlist rows, which render their own item IDs.
func (s *Server) withCachedPlexMeta(ctx context.Context, titles []frontend.Title) context.Context {
	if !s.plexMetaOn() || len(titles) == 0 {
		return ctx
	}
	keys := titleKeys(titles)
	var guids map[frontend.RatingKey]string
	if source := s.libraryGUIDs(); source != nil {
		guids = source.CachedMany(ctx, keys)
	}
	return s.withPlexMeta(ctx, keys, guids, false, false)
}

func (s *Server) plexMetaCached(ctx context.Context, k frontend.RatingKey) (frontend.CachedMetadataOverlay, bool) {
	if !s.plexMetaOn() || k == 0 {
		return frontend.CachedMetadataOverlay{}, false
	}
	var (
		row  frontend.CachedMetadataOverlay
		ok   bool
		guid string
	)
	if batch, has := ctx.Value(plexMetaCtxKey{}).(plexMetaBatch); has {
		row, ok = batch.rows[k]
		guid = batch.guids[k]
	} else {
		row, ok = s.libraryMetadata().Cached(ctx, k)
		if guidSrc := s.libraryGUIDs(); guidSrc != nil {
			guid = guidSrc.Cached(ctx, k)
		}
	}
	if !ok || row.Empty() || guid == "" || row.GUID != guid {
		return frontend.CachedMetadataOverlay{}, false
	}
	return row, true
}

func (s *Server) plexMetaOverlay(ctx context.Context, k frontend.RatingKey) (frontend.CachedMetadataOverlay, bool) {
	return s.plexMetaCached(ctx, k)
}

func (s *Server) plexMetaRatingAllowed(u *frontend.Viewer, t *frontend.Title) bool {
	if !s.needPlexRatingFilter(u) || t == nil {
		return true
	}
	row, ok := s.plexMetaCached(context.Background(), t.Key)
	return s.plexMetaRatingOK(u, t, row, ok)
}

func (s *Server) needPlexRatingFilter(u *frontend.Viewer) bool {
	return u != nil && u.MaxContentRating != "" && s.plexMetaOn()
}

func (s *Server) plexMetaRatingOK(u *frontend.Viewer, t *frontend.Title, row frontend.CachedMetadataOverlay, ok bool) bool {
	if !ok {
		return true
	}
	return frontend.MetadataOverlayTitleAllowed(u, t, row.ContentRating)
}

func (s *Server) plexMetaRatingAllowedCached(u *frontend.Viewer, t *frontend.Title, rows map[frontend.RatingKey]frontend.CachedMetadataOverlay, guids map[frontend.RatingKey]string) bool {
	if !s.needPlexRatingFilter(u) || t == nil {
		return true
	}
	guid := guids[t.Key]
	row, ok := rows[t.Key]
	if !ok || row.Empty() || guid == "" || row.GUID != guid {
		return true
	}
	return s.plexMetaRatingOK(u, t, row, true)
}

func (s *Server) plexMetaRemoteImage(ctx context.Context, key frontend.RatingKey, element string) string {
	switch key.Kind() {
	case frontend.KindMovie, frontend.KindShow, frontend.KindSeason, frontend.KindEpisode:
	default:
		return ""
	}
	o, ok := s.plexMetaCached(ctx, key)
	if !ok {
		return ""
	}
	switch element {
	case "thumb", "poster":
		return o.ThumbURL
	case "art", "background":
		return o.ArtURL
	}
	return ""
}

func plexImageURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return false
	}
	return frontend.MetadataImageHost(u.Host)
}

func overlayPeople(o frontend.CachedMetadataOverlay, kind string) []frontend.MetadataPerson {
	switch kind {
	case "actor":
		return o.Cast
	case "director":
		return o.Directors
	case "writer":
		return o.Writers
	}
	return nil
}

func applyPlexMetaTitle(t *frontend.Title, o frontend.MetadataOverlay) *frontend.Title {
	cp := *t
	frontend.ApplyMetadataDisplay(&cp, o)
	return &cp
}

func applyPlexMetaDates(t *frontend.Title, m *model.Metadata, o frontend.MetadataOverlay) {
	if o.AvailableAt.IsZero() && o.Year == 0 {
		return
	}
	if t.Type == frontend.TypeSeason {
		return
	}
	if !o.AvailableAt.IsZero() {
		m.OriginallyAvailableAt = o.AvailableAt.Format("2006-01-02")
	}
	if t.Type == frontend.TypeEpisode {
		return
	}
	if o.Year > 0 {
		m.Year = o.Year
	} else if !o.AvailableAt.IsZero() {
		m.Year = o.AvailableAt.Year()
	}
}

// Slugs are Plex catalogue identities, not a formatting of a title. Only use
// the provider's slug when its cached record still matches the verified GUID.
// Non-detail list paths only check the batched plexmeta overlay and never fall
// back to per-item provider-credit lookups.
func (s *Server) verifiedPlexSlug(ctx context.Context, key frontend.RatingKey, allowCredits bool) string {
	if row, ok := s.plexMetaCached(ctx, key); ok && row.Slug != "" {
		return row.Slug
	}
	if allowCredits {
		if credits, ok := s.plexCreditsCached(ctx, key); ok && credits.Slug != "" {
			return credits.Slug
		}
	}
	return ""
}
