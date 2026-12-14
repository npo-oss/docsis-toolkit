package modem

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/modemLocator"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemStatus holds all SNMP–derived fields.
type ModemStatus struct {
	ModemID                    string  `json:"modem_id"`
	SysDescr                   string  `json:"sys_descr"`
	DocsDevSerialNumber        *string `json:"docs_dev_serial_number"`
	DocsDevMaxCpe              *uint   `json:"docs_dev_max_cpe"`
	DocsDevSwFilename          *string `json:"docs_dev_sw_filename"`
	DocsDevSwAdminStatus       *string `json:"docs_dev_sw_admin_status"`
	DocsDevSwOperStatus        *string `json:"docs_dev_sw_oper_status"`
	DocsIfDocsisBaseCapability *string `json:"docs_if_docsis_base_capability"`
	DocsIfCmStatusValue        *string `json:"docs_if_cm_status_value"`
	HWRev                      *string `json:"hw_rev"`
	Vendor                     *string `json:"vendor"`
	SWRev                      *string `json:"docs_dev_sw_current_vers"`
	Model                      *string `json:"model"`
}

// ModemStatusResponse is the final response embedding SNMP status and modem location.
type ModemStatusResponse struct {
	ModemStatus
	*modemLocator.ModemLocation
	CmMac *string `json:"cm_mac"`
}

// ModemStatusHandler handles the HTTP request.
// It retrieves SNMP status via FetchModemStatus, then queries the database for the modem location,
// and combines both pieces into a final response.
func ModemStatusHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	startcomplete := time.Now()
	// Create SNMP client.
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		httpjson.Failure(w, 502, "SNMP connect error", err)
		return
	}
	defer snmpClient.Conn.Close()

	// Fetch SNMP–derived modem status.
	status, err := FetchModemStatus(snmpClient, modemID)
	if err != nil {
		httpjson.Failure(w, 502, "Failed to retrieve modem status", err)
		return
	}

	// --- Database Lookup for Modem ---
	var location *modemLocator.ModemLocation
	var cmMAC *string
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
			location = &modemLocator.ModemLocation{
				CMTSHostname:  modemRow.CmtsHostname,
				CMTSIndex:     int(modemRow.CmtsCmID),
				CMTSMdIfIndex: int(modemRow.CmtsMdIfIndex),
				CMTSMdIfName:  modemRow.CmtsMdIfName,
			}
			if b, err := hex.DecodeString(modemRow.CmMac); err == nil && len(b) == 6 {
				cmMAC = new(parseMAC(b))
			}
		}
	}
	// --- End DB Lookup ---

	// Build final response embedding SNMP status and DB–derived location.
	finalResponse := ModemStatusResponse{
		ModemStatus:   status,
		ModemLocation: location,
		CmMac:         cmMAC,
	}
	config.LogDebug("ModemStatusHandler took: %v for %s", time.Since(startcomplete), modemID)
	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(finalResponse); err != nil {
		logging.Logger().Error("failed to encode modem status response", slog.Any("err", err))
		httpjson.Error(w, http.StatusInternalServerError, "Failed to send response")
	}
}

// FetchModemStatus queries SNMP for modem status fields (excluding location).
func FetchModemStatus(snmpClient *gosnmp.GoSNMP, modemID string) (ModemStatus, error) {
	var status ModemStatus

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
				s.DocsDevSerialNumber = new(string(b))
			}
		}},
		{oid: mib.DocsDevMaxCpe, setter: func(s *ModemStatus, val interface{}) {
			switch v := val.(type) {
			case uint:
				s.DocsDevMaxCpe = &v
			case int:
				if v >= 0 {
					value := uint(v)
					s.DocsDevMaxCpe = &value
				}
			}
		}},
		{oid: mib.DocsDevSwFilename, setter: func(s *ModemStatus, val interface{}) {
			if b, ok := val.([]byte); ok {
				s.DocsDevSwFilename = new(string(b))
			}
		}},
		{oid: mib.DocsDevSwAdminStatus, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsDevSwAdminStatus = new("upgradeFromMgt")
				case 2:
					s.DocsDevSwAdminStatus = new("allowProvisioningUpgrade")
				case 3:
					s.DocsDevSwAdminStatus = new("ignoreProvisioningUpgrade")
				default:
					s.DocsDevSwAdminStatus = new("unknown")
				}
			}
		}},
		{oid: mib.DocsDevSwOperStatus, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsDevSwOperStatus = new("inProgress")
				case 2:
					s.DocsDevSwOperStatus = new("completeFromProvisioning")
				case 3:
					s.DocsDevSwOperStatus = new("completeFromMgt")
				case 4:
					s.DocsDevSwOperStatus = new("failed")
				case 5:
					s.DocsDevSwOperStatus = new("other")
				default:
					s.DocsDevSwOperStatus = new("unknown")
				}
			}
		}},
		{oid: mib.DocsIfDocsisBaseCapability, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsIfDocsisBaseCapability = new("docsis10")
				case 2:
					s.DocsIfDocsisBaseCapability = new("docsis11")
				case 3:
					s.DocsIfDocsisBaseCapability = new("docsis20")
				case 4:
					s.DocsIfDocsisBaseCapability = new("docsis30")
				case 5:
					s.DocsIfDocsisBaseCapability = new("docsis31")
				default:
					s.DocsIfDocsisBaseCapability = new("unknown")
				}
			}
		}},
		{oid: mib.DocsIfCmStatusValue, setter: func(s *ModemStatus, val interface{}) {
			if v, ok := val.(int); ok {
				switch v {
				case 1:
					s.DocsIfCmStatusValue = new("other")
				case 2:
					s.DocsIfCmStatusValue = new("notReady")
				case 3:
					s.DocsIfCmStatusValue = new("notSynchronized")
				case 4:
					s.DocsIfCmStatusValue = new("phySynchronized")
				case 21:
					s.DocsIfCmStatusValue = new("dsTopologyResolutionInProgress")
				case 5:
					s.DocsIfCmStatusValue = new("usParametersAcquired")
				case 22:
					s.DocsIfCmStatusValue = new("rangingInProgress")
				case 6:
					s.DocsIfCmStatusValue = new("rangingComplete")
				case 14:
					s.DocsIfCmStatusValue = new("eaeInProgress")
				case 15:
					s.DocsIfCmStatusValue = new("dhcpv4InProgress")
				case 16:
					s.DocsIfCmStatusValue = new("dhcpv6InProgress")
				case 7:
					s.DocsIfCmStatusValue = new("dhcpv4Complete")
				case 17:
					s.DocsIfCmStatusValue = new("dhcpv6Complete")
				case 8:
					s.DocsIfCmStatusValue = new("todEstablished")
				case 9:
					s.DocsIfCmStatusValue = new("securityEstablished")
				case 10:
					s.DocsIfCmStatusValue = new("configFileDownloadComplete")
				case 18:
					s.DocsIfCmStatusValue = new("registrationInProgress")
				case 11:
					s.DocsIfCmStatusValue = new("registrationComplete")
				case 13:
					s.DocsIfCmStatusValue = new("accessDenied")
				case 12:
					s.DocsIfCmStatusValue = new("operational")
				case 19:
					s.DocsIfCmStatusValue = new("bpiInit")
				case 20:
					s.DocsIfCmStatusValue = new("forwardingDisabled")
				case 23:
					s.DocsIfCmStatusValue = new("rfMuteAll")
				default:
					s.DocsIfCmStatusValue = new("unknown")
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
	vars, err := snmp.SNMPBulkGet(snmpClient, oids)
	if err != nil {
		return status, err
	}
	for i, v := range vars {
		mappings[i].setter(&status, v.Value)
	}
	if status == (ModemStatus{}) {
		return status, fmt.Errorf("no usable modem status fields")
	}
	status.ModemID = modemID
	hw, vendor, sw, model := parseSysDescrDetails(status.SysDescr)
	if hw != "" {
		status.HWRev = &hw
	}
	if vendor != "" {
		status.Vendor = &vendor
	}
	if sw != "" {
		status.SWRev = &sw
	}
	if model != "" {
		status.Model = &model
	}
	config.LogDebug("Getting and Mapping of SNMP values took: %v", time.Since(startTime))
	return status, nil
}

func parseMAC(value interface{}) string {
	if macBytes, ok := value.([]byte); ok && len(macBytes) == 6 {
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
	result, err := snmp.SNMPGet(snmpClient, mib.SysDescr)
	if err != nil {
		return out, err
	}
	value, ok := result.Variables[0].Value.([]byte)
	if !ok || len(value) == 0 {
		return out, fmt.Errorf("missing system description")
	}
	out.SysDescr = string(value)
	out.HWRev, out.Vendor, out.SWRev, out.Model = parseSysDescrDetails(out.SysDescr)
	return out, nil
}
