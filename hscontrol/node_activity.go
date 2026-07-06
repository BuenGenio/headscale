package hscontrol

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/juanfont/headscale/hscontrol/types"
)

// NodeActivityHandler returns the recent activity/audit events for a node,
// newest first. It is served on the authenticated /api subrouter.
//
//	GET /api/v1/node/{id}/activity?limit=N
func (h *Headscale) NodeActivityHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid node id", http.StatusBadRequest)
		return
	}

	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, perr := strconv.Atoi(l); perr == nil {
			limit = parsed
		}
	}

	events, err := h.state.ListNodeEvents(types.NodeID(id), limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"events": events})
}
