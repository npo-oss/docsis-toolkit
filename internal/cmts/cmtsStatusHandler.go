package cmts

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// CMTSStatusResponse represents the JSON response for the CMTS status endpoint
type CMTSStatusResponse struct {
	Hostname   string            `json:"hostname"`
	SysUptime  uint32            `json:"sys_uptime"`
	ModemCount map[string]uint64 `json:"modem_count"`
}

// CMTSStatusHandler retrieves the system uptime and modem status counts of a CMTS
func CMTSStatusHandler(w http.ResponseWriter, r *http.Request, hostname string, cmtsConfig *config.DefaultSNMPConfig) {
	config.LogDebug("Found CMTS configuration for hostname: %s", hostname)

	// Create SNMP client
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Perform SNMP Get for system uptime
	result, err := snmp.SNMPGet(snmpClient, mib.SysUpTime)
	if err != nil || len(result.Variables) == 0 {
		http.Error(w, "Failed to retrieve system uptime", http.StatusInternalServerError)
		return
	}

	// SNMP Walk for modem status values
	modemCounts := make(map[string]uint64)
	modemStatusWalkResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmtsCmRegStatusValue)
	if err != nil {
		http.Error(w, "Failed to retrieve modem counts", http.StatusInternalServerError)
		return
	}

	// Initialize counts for all possible statuses
	for _, status := range getCmStatusValues() {
		modemCounts[status] = 0
	}

	// Count modems by status value
	for _, pdu := range modemStatusWalkResults {
		if value, ok := pdu.Value.(int); ok {
			status := parseCmtsModemStatus(value)
			modemCounts[status]++
		}
	}

	// Create response
	response := CMTSStatusResponse{
		Hostname:   hostname,
		SysUptime:  result.Variables[0].Value.(uint32),
		ModemCount: modemCounts,
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "Failed to encode response", http.StatusInternalServerError)
	}
}

// Helper function to parse modem status value into a string
func parseCmtsModemStatus(value int) string {
	switch value {
	case 1:
		return "other"
	case 2:
		return "initialRanging"
	case 4:
		return "rangingAutoAdjComplete"
	case 10:
		return "startEae"
	case 11:
		return "startDhcpv4"
	case 12:
		return "startDhcpv6"
	case 5:
		return "dhcpv4Complete"
	case 13:
		return "dhcpv6Complete"
	case 14:
		return "startConfigFileDownload"
	case 15:
		return "configFileDownloadComplete"
	case 16:
		return "startRegistration"
	case 6:
		return "registrationComplete"
	case 8:
		return "operational"
	case 9:
		return "bpiInit"
	case 17:
		return "forwardingDisabled"
	case 18:
		return "rfMuteAll"
	default:
		return "unknown"
	}
}

// Helper function to get all possible status values
func getCmStatusValues() []string {
	return []string{
		"other",
		"initialRanging",
		"rangingAutoAdjComplete",
		"startEae",
		"startDhcpv4",
		"startDhcpv6",
		"dhcpv4Complete",
		"dhcpv6Complete",
		"startConfigFileDownload",
		"configFileDownloadComplete",
		"startRegistration",
		"registrationComplete",
		"operational",
		"bpiInit",
		"forwardingDisabled",
		"rfMuteAll",
	}
}
