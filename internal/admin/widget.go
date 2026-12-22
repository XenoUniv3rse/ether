package admin

import "net/http"

func (h *Handler) handleWidget(w http.ResponseWriter, r *http.Request) {
	widget := h.deps.ExtraStatus["widget"]
	if widget == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, widget(r.Context()))
}
