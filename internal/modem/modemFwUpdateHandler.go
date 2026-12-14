package modem

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemFwUpdateResponse represents the response sent for the firmware catalogue.
type ModemFwUpdateResponse struct {
	ModemID         string                 `json:"modem_id"`
	FirmwareVersion string                 `json:"firmware_version"`
	Unavailable     string                 `json:"unavailable,omitempty"`
	AvailableFw     []config.FirmwareEntry `json:"available_firmware"`
}

func ModemFirmwareHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	startcomplete := time.Now()
	// Create SNMP client.
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		httpjson.Failure(w, 502, "SNMP connect error", err)
		return
	}
	defer snmpClient.Conn.Close()
	fwInfo, err := FetchModemSysDescr(snmpClient, modemID)
	if err != nil {
		httpjson.Failure(w, 502, "Failed to retrieve modem status", err)
		return
	}

	fwVersion := fwInfo.SWRev
	model := fwInfo.Model

	availableFw := GetAvailableFirmwareForModem(model, fwVersion)
	response := ModemFwUpdateResponse{
		ModemID:         modemID,
		FirmwareVersion: fwVersion,
		AvailableFw:     availableFw,
	}
	if len(availableFw) == 0 {
		response.Unavailable = "No eligible firmware in the catalogue"
	}
	config.LogDebug("ModemFwUpdateHandler took: %v for %s", time.Since(startcomplete), modemID)
	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logging.Logger().Error("failed to encode modem firmware response", slog.Any("err", err))
		httpjson.Error(w, http.StatusInternalServerError, "Failed to send response")
	}
}

// GetAvailableFirmwareForModem returns a list of available firmware updates for a given model and current firmware.
func GetAvailableFirmwareForModem(model string, currentFirmware string) []config.FirmwareEntry {
	fc := config.Config.ModemFirmware
	for _, mf := range fc {
		if mf.Model == model {
			available := []config.FirmwareEntry{}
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
			return available
		}
	}
	return []config.FirmwareEntry{}
}
