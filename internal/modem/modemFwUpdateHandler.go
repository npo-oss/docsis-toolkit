package modem

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemFwUpdateResponse represents the response sent after a firmware update request.
type ModemFwUpdateResponse struct {
	ModemID         string                 `json:"modem_id"`
	FirmwareVersion string                 `json:"firmware_version"`
	AvailableFw     []config.FirmwareEntry `json:"available_firmware"`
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
	fwInfo, err := FetchModemSysDescr(snmpClient, modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem status: %v", err), http.StatusInternalServerError)
		return
	}

	fwVersion := fwInfo.SWRev
	model := fwInfo.Model

	availableFw, err := GetAvailableFirmwareForModem(model, fwVersion)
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
func GetAvailableFirmwareForModem(model string, currentFirmware string) ([]config.FirmwareEntry, error) {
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
