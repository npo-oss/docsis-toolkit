package api

import (
	"net/http"
	"strings"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/cmts"
)

// CMTSRouter routes requests for CMTS-related API endpoints
func CMTSRouter(w http.ResponseWriter, r *http.Request) {
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path format. Use /api/cmts/<hostname>/<function>", http.StatusBadRequest)
		return
	}

	hostname := pathParts[3]
	function := ""
	if len(pathParts) > 4 {
		function = pathParts[4]
	}

	if hostname == "modem-tree" && function == "" {
		cmts.CMTSModemTreeHandler(w, r)
		return
	}

	// Get CMTS configuration
	cmtsConfig, err := config.GetCMTSConfig(hostname)
	if err != nil {
		http.Error(w, "Error retrieving CMTS configuration: "+err.Error(), http.StatusBadRequest)
		return
	}

	switch function {
	case "status":
		cmts.CMTSStatusHandler(w, r, hostname, cmtsConfig)
	case "modemlist":
		cmts.CMTSModemListHandler(w, r, hostname, cmtsConfig)
	// Temp Handler for CM List.
	case "modemlistdb":
		cmts.CMTSModemListfromDBHandler(w, r, hostname, cmtsConfig)
	default:
		http.Error(w, "Unsupported function: "+function, http.StatusNotFound)
	}
}
