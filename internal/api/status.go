package api

import (
	"encoding/json"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/collector"
)

// StatusHandler reports whether the initial collection pass has finished.
// It always answers 200 so that load balancers keep routing to the UI while it starts.
func StatusHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(collector.GetStatus())
}
