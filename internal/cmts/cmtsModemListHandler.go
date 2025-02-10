package cmts

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/collector"
	"github.com/npo-oss/docsis-toolkit/internal/db"
)

// CMTSModemListResponse holds the response containing the list of modems for a CMTS.
type CMTSModemListResponse struct {
	CMTSHostname string                `json:"cmts"`
	ModemList    []collector.CMTSModem `json:"modems"`
}

// CMTSModemListHandler handles the request and calls the retrieval function.
func CMTSModemListHandler(w http.ResponseWriter, r *http.Request, hostname string, cmtsConfig *config.DefaultSNMPConfig) {
	config.LogDebug("Retrieving modem list from CMTS: %s", hostname)

	modems, err := collector.RetrieveCMTSModemList(hostname, cmtsConfig)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem list: %v", err), http.StatusInternalServerError)
		return
	}

	response := CMTSModemListResponse{
		CMTSHostname: hostname,
		ModemList:    modems,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// CMTSModemListfromDBHandler retrieves the list of modems from the database for a given CMTS.
func CMTSModemListfromDBHandler(w http.ResponseWriter, r *http.Request, hostname string, cmtsConfig *config.DefaultSNMPConfig) {
	config.LogDebug("Retrieving modem list from database for CMTS: %s", hostname)

	// Initialize a new read-only connection for this handler
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to initialize database connection: %v", err), http.StatusInternalServerError)
		return
	}
	defer database.Close() // Close connection after function exits

	queries := db.New(database) // Create a new queries instance

	// Query modems from the database
	dbModems, err := queries.GetAllModemsByCMTSWithMdName(r.Context(), hostname)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem list from DB: %v", err), http.StatusInternalServerError)
		return
	}

	// Convert from DBModem to CMTSModem
	var modems []collector.CMTSModem
	for _, row := range dbModems {
		modems = append(modems, collector.CMTSModem{
			CMTS_CMID:      uint64(row.CmtsCmID),
			MacAddress:     row.CmMac,
			IpAddress:      row.CmIp,
			CMTS_MdIfIndex: uint64(row.CmtsMdIfIndex),
			CMTS_MdIfName:  row.CmtsMdIfName,
		})
	}

	// Prepare response
	response := CMTSModemListResponse{
		CMTSHostname: hostname,
		ModemList:    modems,
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}
