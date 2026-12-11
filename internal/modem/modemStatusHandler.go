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
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/modemLocator"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemStatus holds all SNMP–derived fields.
type ModemStatus struct {
	ModemID              string `json:"modem_id"`
	SysDescr             string `json:"sysDescr"`
	DocsDevSerialNumber  string `json:"docsDevSerialNumber"`
	DocsDevMaxCpe        uint   `json:"docsDevMaxCpe"`
	DocsDevSwFilename    string `json:"docsDevSwFilename"`
	DocsDevSwAdminStatus string `json:"docsDevSwAdminStatus"`
	DocsDevSwOperStatus  string `json:"docsDevSwOperStatus"`
	//DocsDevSwCurrentVers       string `json:"docsDevSwCurrentVers"`
	DocsIfDocsisBaseCapability string `json:"docsIfDocsisBaseCapability"`
	DocsIfCmStatusValue        string `json:"docsIfCmStatusValue"`
	HWRev                      string `json:"hw_rev"`
	Vendor                     string `json:"vendor"`
	SWRev                      string `json:"docsDevSwCurrentVers"`
	Model                      string `json:"model"`
}

// ModemStatusResponse is the final response embedding SNMP status and modem location.
type ModemStatusResponse struct {
	ModemStatus
	modemLocator.ModemLocation
	CmMac string `json:"cm_mac"`
}

// ModemStatusHandler handles the HTTP request.
// It retrieves SNMP status via FetchModemStatus, then queries the database for the modem location,
// and combines both pieces into a final response.
func ModemStatusHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	startcomplete := time.Now()
	// Create SNMP client.
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("SNMP connect error: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Fetch SNMP–derived modem status.
	status, err := FetchModemStatus(snmpClient, modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve modem status: %v", err), http.StatusInternalServerError)
		return
	}

	// --- Database Lookup for Modem ---
	var location modemLocator.ModemLocation
	var CmMac string
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		config.LogDebug("DB connection error: %v", err)
	} else {
		defer database.Close()
		queries := db.New(database)
		modemRow, err := queries.GetModemByCmIpWithMdName(r.Context(), modemID)
		if err != nil {
			config.LogDebug("Failed to retrieve modem from DB: %v", err)
		} else {
			location = modemLocator.ModemLocation{
				CMTSHostname:  modemRow.CmtsHostname,
				CMTSIndex:     int(modemRow.CmtsCmID),
				CMTSMdIfIndex: int(modemRow.CmtsMdIfIndex),
				CMTSMdIfName:  modemRow.CmtsMdIfName,
			}
			CmMac = fmt.Sprintf("%s:%s:%s:%s:%s:%s", modemRow.CmMac[0:2], modemRow.CmMac[2:4], modemRow.CmMac[4:6], modemRow.CmMac[6:8], modemRow.CmMac[8:10], modemRow.CmMac[10:12])
		}
	}
	// --- End DB Lookup ---

	// Build final response embedding SNMP status and DB–derived location.
	finalResponse := ModemStatusResponse{
		ModemStatus:   status,
		ModemLocation: location,
		CmMac:         CmMac,
	}
	config.LogDebug("ModemStatusHandler took: %v for %s", time.Since(startcomplete), modemID)
	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(finalResponse); err != nil {
		logging.Logger().Error("failed to encode modem status response", slog.Any("err", err))
		http.Error(w, "Failed to send response", http.StatusInternalServerError)
	}
}

// FetchModemStatus queries SNMP for modem status fields (excluding location).
func FetchModemStatus(snmpClient *gosnmp.GoSNMP, modemID string) (ModemStatus, error) {
	var status ModemStatus
	status.ModemID = modemID

	// Mapping of OIDs to setter functions.
	mappings := []struct {
		oid    string
		setter func(*ModemStatus, interface{})
	}{
		{oid: mib.SysDescr, setter: func(s *ModemStatus, val interface{}) {
			if b, ok := val.([]byte); ok {
				s.SysDescr = string(b)
			}
		}},
		{oid: mib.DocsDevSerialNumber, setter: func(s *ModemStatus, val interface{}) {
			if b, ok := val.([]byte); ok {
				s.DocsDevSerialNumber = string(b)
			}
		}},
		{oid: mib.DocsDevMaxCpe, setter: func(s *ModemStatus, val interface{}) {
			switch v := val.(type) {
			case uint:
				s.DocsDevMaxCpe = v
			case int:
				s.DocsDevMaxCpe = uint(v)
			}
		}},
		{oid: mib.DocsDevSwFilename, setter: func(s *ModemStatus, val interface{}) {
			if b, ok := val.([]byte); ok {
				s.DocsDevSwFilename = string(b)
			}
		}},
		{oid: mib.DocsDevSwAdminStatus, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsDevSwAdminStatus = "upgradeFromMgt"
				case 2:
					s.DocsDevSwAdminStatus = "allowProvisioningUpgrade"
				case 3:
					s.DocsDevSwAdminStatus = "ignoreProvisioningUpgrade"
				default:
					s.DocsDevSwAdminStatus = "unknown"
				}
			}
		}},
		{oid: mib.DocsDevSwOperStatus, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsDevSwOperStatus = "inProgress"
				case 2:
					s.DocsDevSwOperStatus = "completeFromProvisioning"
				case 3:
					s.DocsDevSwOperStatus = "completeFromMgt"
				case 4:
					s.DocsDevSwOperStatus = "failed"
				case 5:
					s.DocsDevSwOperStatus = "other"
				default:
					s.DocsDevSwOperStatus = "unknown"
				}
			}
		}},
		//{oid: mib.DocsDevSwCurrentVers, setter: func(s *ModemStatus, val interface{}) {
		//	if b, ok := val.([]byte); ok {
		//		s.DocsDevSwCurrentVers = string(b)
		//	}
		//}},
		{oid: mib.DocsIfDocsisBaseCapability, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsIfDocsisBaseCapability = "docsis10"
				case 2:
					s.DocsIfDocsisBaseCapability = "docsis11"
				case 3:
					s.DocsIfDocsisBaseCapability = "docsis20"
				case 4:
					s.DocsIfDocsisBaseCapability = "docsis30"
				case 5:
					s.DocsIfDocsisBaseCapability = "docsis31"
				default:
					s.DocsIfDocsisBaseCapability = "unknown"
				}
			}
		}},
		{oid: mib.DocsIfCmStatusValue, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsIfCmStatusValue = "other"
				case 2:
					s.DocsIfCmStatusValue = "notReady"
				case 3:
					s.DocsIfCmStatusValue = "notSynchronized"
				case 4:
					s.DocsIfCmStatusValue = "phySynchronized"
				case 21:
					s.DocsIfCmStatusValue = "dsTopologyResolutionInProgress"
				case 5:
					s.DocsIfCmStatusValue = "usParametersAcquired"
				case 22:
					s.DocsIfCmStatusValue = "rangingInProgress"
				case 6:
					s.DocsIfCmStatusValue = "rangingComplete"
				case 14:
					s.DocsIfCmStatusValue = "eaeInProgress"
				case 15:
					s.DocsIfCmStatusValue = "dhcpv4InProgress"
				case 16:
					s.DocsIfCmStatusValue = "dhcpv6InProgress"
				case 7:
					s.DocsIfCmStatusValue = "dhcpv4Complete"
				case 17:
					s.DocsIfCmStatusValue = "dhcpv6Complete"
				case 8:
					s.DocsIfCmStatusValue = "todEstablished"
				case 9:
					s.DocsIfCmStatusValue = "securityEstablished"
				case 10:
					s.DocsIfCmStatusValue = "configFileDownloadComplete"
				case 18:
					s.DocsIfCmStatusValue = "registrationInProgress"
				case 11:
					s.DocsIfCmStatusValue = "registrationComplete"
				case 13:
					s.DocsIfCmStatusValue = "accessDenied"
				case 12:
					s.DocsIfCmStatusValue = "operational"
				case 19:
					s.DocsIfCmStatusValue = "bpiInit"
				case 20:
					s.DocsIfCmStatusValue = "forwardingDisabled"
				case 23:
					s.DocsIfCmStatusValue = "rfMuteAll"
				default:
					s.DocsIfCmStatusValue = "unknown"
				}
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
		return status, fmt.Errorf("failed to retrieve modem status via SNMP")
	}

	// Map SNMP variables.

	for _, variable := range result.Variables {
		for _, mapping := range mappings {
			if strings.HasPrefix(variable.Name, mapping.oid) {
				mapping.setter(&status, variable.Value)
			}
		}
	}

	// Extract extra details from SysDescr.
	status.HWRev, status.Vendor, status.SWRev, status.Model = parseSysDescrDetails(status.SysDescr)

	config.LogDebug("Getting and Mapping of SNMP values took: %v", time.Since(startTime))
	return status, nil
}

func parseMAC(value interface{}) string {
	if macBytes, ok := value.([]byte); ok {
		var macParts []string
		for _, b := range macBytes {
			macParts = append(macParts, fmt.Sprintf("%02X", b))
		}
		return strings.Join(macParts, ":")
	}
	return ""
}

// parseSysDescrDetails extracts HWRev, Vendor, SWRev, Model from a sysDescr string.
func parseSysDescrDetails(sysDescr string) (hw, vendor, sw, model string) {
	if idx1 := strings.Index(sysDescr, "<<"); idx1 != -1 {
		if idx2 := strings.Index(sysDescr, ">>"); idx2 != -1 && idx2 > idx1 {
			details := sysDescr[idx1+2 : idx2]
			parts := strings.Split(details, ";")
			for _, part := range parts {
				part = strings.TrimSpace(part)
				kv := strings.SplitN(part, ":", 2)
				if len(kv) == 2 {
					key := strings.TrimSpace(kv[0])
					value := strings.TrimSpace(kv[1])
					switch key {
					case "HW_REV":
						hw = value
					case "VENDOR":
						vendor = value
					case "SW_REV":
						sw = value
					case "MODEL":
						model = value
					}
				}
			}
		}
	}
	return
}

// ModemSysDescr contains only sysDescr-derived fields used by the modem collector.
type ModemSysDescr struct {
	SysDescr string
	HWRev    string
	Vendor   string
	SWRev    string
	Model    string
}

// FetchModemSysDescr performs a slim SNMP get (sysDescr only) and parses values.
// Same calling pattern as FetchModemStatus: pass prepared snmpClient and modemID (IP).
func FetchModemSysDescr(snmpClient *gosnmp.GoSNMP, modemID string) (ModemSysDescr, error) {
	var out ModemSysDescr
	// Only sysDescr.0
	result, err := snmpClient.Get([]string{mib.SysDescr})
	if err != nil || len(result.Variables) == 0 {
		return out, fmt.Errorf("failed to retrieve sysDescr via SNMP")
	}
	for _, variable := range result.Variables {
		if strings.HasPrefix(variable.Name, mib.SysDescr) {
			if b, ok := variable.Value.([]byte); ok {
				out.SysDescr = string(b)
			}
		}
	}
	out.HWRev, out.Vendor, out.SWRev, out.Model = parseSysDescrDetails(out.SysDescr)
	return out, nil
}
