package cmts

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
)

type CMTSListResponse struct {
	CMTS []string `json:"cmts"`
}

func CMTSListHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	config.LogDebug("cmtslist: request received")
	hosts := make([]string, 0, len(config.Config.CMTS))
	for h := range config.Config.CMTS {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	config.LogDebug("cmtslist: returning %d hosts in %s", len(hosts), time.Since(start))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(CMTSListResponse{CMTS: hosts})
}
