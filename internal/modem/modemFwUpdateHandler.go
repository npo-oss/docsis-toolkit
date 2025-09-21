package modem

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemFwUpdateResponse represents the response sent after a firmware update request.
type ModemFwUpdateResponse struct {
	ModemID         string                 `json:"modem_id"`
	FirmwareVersion string                 `json:"firmware_version"`
	AvailableFw     []config.FirmwareEntry `json:"available_firmware"`
}

type ModemFwInfo struct {
	SysDescr string `json:"sysDescr"`
	HWRev    string `json:"hw_rev"`
	Vendor   string `json:"vendor"`
	SWRev    string `json:"docsDevSwCurrentVers"`
	Model    string `json:"model"`
}

func ModemAvaliableFwUpdateHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	startcomplete := time.Now()
	// Create SNMP client.
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("SNMP connect error: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()
	fwInfo, err := FetchModemFw(snmpClient, modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem status: %v", err), http.StatusInternalServerError)
		return
	}

	fwVersion := fwInfo.SWRev
	model := fwInfo.Model

	availableFw, err := GetAvailableFirmwareForModem(model, fwVersion, "config.yaml")
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to get available firmware: %v", err), http.StatusInternalServerError)
		return
	}

	// Build final response embedding the passed fwVersion.
	response := ModemFwUpdateResponse{
		ModemID:         modemID,
		FirmwareVersion: fwVersion,
		AvailableFw:     availableFw,
	}
	config.LogDebug("ModemFwUpdateHandler took: %v for %s", time.Since(startcomplete), modemID)
	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logging.Logger().Error("failed to encode modem firmware response", slog.Any("err", err))
		http.Error(w, "Failed to send response", http.StatusInternalServerError)
	}
}

// GetAvailableFirmwareForModem returns a list of available firmware updates for a given model and current firmware.
func GetAvailableFirmwareForModem(model string, currentFirmware string, configPath string) ([]config.FirmwareEntry, error) {
	fc := config.Config.ModemFirmware
	for _, mf := range fc {
		if mf.Model == model {
			var available []config.FirmwareEntry
			for _, fw := range mf.Firmwares {
				// Only consider firmware that is available.
				if !fw.Available {
					continue
				}
				// Allowed if upgrade-path is "current" or equals the modem's current firmware.
				if fw.UpgradePath == "current" || fw.UpgradePath == currentFirmware {
					available = append(available, fw)
				}
			}
			return available, nil
		}
	}
	return nil, fmt.Errorf("no firmware configuration found for model %s", model)
}

func FetchModemFw(snmpClient *gosnmp.GoSNMP, modemID string) (ModemFwInfo, error) {
	var modemInfo ModemFwInfo

	// Mapping of OIDs to setter functions.
	mappings := []struct {
		oid    string
		setter func(*ModemFwInfo, interface{})
	}{
		{oid: mib.SysDescr, setter: func(s *ModemFwInfo, val interface{}) {
			if b, ok := val.([]byte); ok {
				s.SysDescr = string(b)
			}
		}},
	}

	// Build the OIDs slice.
	var oids []string
	for _, m := range mappings {
		oids = append(oids, m.oid)
	}
	startTime := time.Now()
	// Execute SNMP Get.
	result, err := snmpClient.Get(oids)
	if err != nil || len(result.Variables) == 0 {
		return modemInfo, fmt.Errorf("failed to retrieve modem status via SNMP")
	}

	// Map SNMP variables.

	for _, variable := range result.Variables {
		for _, mapping := range mappings {
			if strings.HasPrefix(variable.Name, mapping.oid) {
				mapping.setter(&modemInfo, variable.Value)
			}
		}
	}

	// Extract extra details from SysDescr.
	if idx1 := strings.Index(modemInfo.SysDescr, "<<"); idx1 != -1 {
		if idx2 := strings.Index(modemInfo.SysDescr, ">>"); idx2 != -1 && idx2 > idx1 {
			details := modemInfo.SysDescr[idx1+2 : idx2]
			parts := strings.Split(details, ";")
			for _, part := range parts {
				part = strings.TrimSpace(part)
				kv := strings.SplitN(part, ":", 2)
				if len(kv) == 2 {
					key := strings.TrimSpace(kv[0])
					value := strings.TrimSpace(kv[1])
					switch key {
					case "HW_REV":
						modemInfo.HWRev = value
					case "VENDOR":
						modemInfo.Vendor = value
					case "SW_REV":
						modemInfo.SWRev = value
					case "MODEL":
						modemInfo.Model = value
					}
				}
			}
		}
	}

	config.LogDebug("Getting and Mapping of SNMP values took: %v", time.Since(startTime))
	return modemInfo, nil
}
