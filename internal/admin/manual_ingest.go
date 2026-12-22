package admin

import (
	"context"
	"net/http"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/core"
)

func (h *Handler) handleManualNFO(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ownerTitles(w, r); !ok {
		return
	}
	svc, ok := h.deps.TitleManagement.(interface {
		ImportManualNFO(context.Context, catalog.ManualSidecarSelection) (catalog.ManualNFO, error)
		ManualNFOImage(context.Context, catalog.ManualSidecarSelection, string) ([]byte, error)
	})
	if !ok {
		writeTitleManagementError(w, core.ErrNotAvailable)
		return
	}
	q := r.URL.Query()
	selection := catalog.ManualSidecarSelection{Plugin: q.Get("plugin"), Root: q.Get("root"), Path: q.Get("path"), Directory: q.Get("directory") == "true"}
	if kind := q.Get("artwork"); kind != "" {
		data, err := svc.ManualNFOImage(r.Context(), selection, kind)
		if err != nil {
			writeTitleManagementError(w, err)
			return
		}
		ct := http.DetectContentType(data)
		if ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" {
			writeTitleManagementError(w, core.ErrUnsupported)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = w.Write(data)
		return
	}
	draft, err := svc.ImportManualNFO(r.Context(), selection)
	if err != nil {
		writeTitleManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (h *Handler) handleManualEpisodePreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ownerTitles(w, r); !ok {
		return
	}
	svc, ok := h.deps.TitleManagement.(interface {
		PreviewManualEpisodes(context.Context, []core.ManualTitleSource) ([]catalog.ManualEpisodeProposal, error)
	})
	if !ok {
		writeTitleManagementError(w, core.ErrNotAvailable)
		return
	}
	var files []core.ManualTitleSource
	if decodeJSON(r, &files) != nil {
		writeTitleManagementError(w, core.ErrUnsupported)
		return
	}
	draft, err := svc.PreviewManualEpisodes(r.Context(), files)
	if err != nil {
		writeTitleManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

func (h *Handler) handleManualHierarchy(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.ownerTitles(w, r); !ok {
		return
	}
	svc, ok := h.deps.TitleManagement.(interface {
		ManualHierarchy(context.Context, core.RatingKey) (catalog.EpisodeLayout, error)
	})
	key, err := core.ParseRatingKey(r.PathValue("key"))
	if !ok || err != nil {
		writeTitleManagementError(w, core.ErrNotFound)
		return
	}
	layout, err := svc.ManualHierarchy(r.Context(), key)
	if err != nil {
		writeTitleManagementError(w, err)
		return
	}
	type child struct {
		Season  int    `json:"season"`
		Episode int    `json:"episode,omitempty"`
		Key     string `json:"key"`
	}
	items := make([]child, 0, len(layout.Seasons)+len(layout.Episodes))
	for season, key := range layout.Seasons {
		items = append(items, child{Season: season, Key: key.String()})
	}
	for _, episode := range layout.Episodes {
		items = append(items, child{Season: episode.Season, Episode: episode.Episode, Key: episode.Key.String()})
	}
	writeJSON(w, http.StatusOK, items)
}
