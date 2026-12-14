package cmts

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// CMTSStatusResponse represents the JSON response for the CMTS status endpoint
type CMTSStatusResponse struct {
	Hostname   string            `json:"hostname"`
	SysUptime  uint32            `json:"sys_uptime_ticks"`
	ModemCount map[string]uint64 `json:"modem_count"`
}

// CMTSStatusHandler retrieves the system uptime and modem status counts of a CMTS
func CMTSStatusHandler(w http.ResponseWriter, r *http.Request, hostname string, cmtsConfig *config.DefaultSNMPConfig) {
	start := time.Now()
	config.LogDebug("status: cmts=%s starting", hostname)

	// Create SNMP client
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig)
	if err != nil {
		config.LogDebug("status: cmts=%s snmp connect error=%v", hostname, err)
		httpjson.Failure(w, 502, "Failed to connect to SNMP", err)
		return
	}
	defer snmpClient.Conn.Close()

	// Perform SNMP Get for system uptime
	result, err := snmp.SNMPGet(snmpClient, mib.SysUpTime)
	var uptime uint32
	if err == nil {
		var ok bool
		if uptime, ok = result.Variables[0].Value.(uint32); !ok { // TimeTicks; e.g. noSuchObject otherwise
			err = fmt.Errorf("unexpected sysUpTime value %v", result.Variables[0].Value)
		}
	}
	if err != nil {
		config.LogDebug("status: cmts=%s uptime get error=%v", hostname, err)
		httpjson.Error(w, http.StatusBadGateway, "Failed to retrieve system uptime")
		return
	}

	// SNMP Walk for modem status values
	modemCounts := make(map[string]uint64)
	modemStatusWalkResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmtsCmRegStatusValue)
	if err != nil {
		config.LogDebug("status: cmts=%s modem status walk error=%v", hostname, err)
		httpjson.Error(w, http.StatusBadGateway, "Failed to retrieve modem counts")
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
		SysUptime:  uptime,
		ModemCount: modemCounts,
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Failed to encode response")
	}
	// Log summary after successful response encode
	total := uint64(0)
	for _, v := range modemCounts {
		total += v
	}
	config.LogDebug("status: cmts=%s uptime=%d modems_total=%d in %s", hostname, response.SysUptime, total, time.Since(start))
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
