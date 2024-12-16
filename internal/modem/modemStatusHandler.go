package modem

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/modemLocator"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// Updated response structure to include mac-domain and primaryDs_ifIndex
type ModemStatusResponse struct {
	ModemID                    string `json:"modem_id"`
	SysDescr                   string `json:"sysDescr"`
	DocsDevSerialNumber        string `json:"docsDevSerialNumber"`
	DocsDevMaxCpe              uint   `json:"docsDevMaxCpe"`
	DocsDevSwFilename          string `json:"docsDevSwFilename"`
	DocsDevSwAdminStatus       string `json:"docsDevSwAdminStatus"`
	DocsDevSwOperStatus        string `json:"docsDevSwOperStatus"`
	DocsDevSwCurrentVers       string `json:"docsDevSwCurrentVers"`
	MacDomain                  string `json:"mac-domain"`
	DocsIfDocsisBaseCapability string `json:"docsIfDocsisBaseCapability"`
	DocsIfCmStatusValue        string `json:"docsIfCmStatusValue"`
	CmMac                      string `json:"cm_mac"`
	modemLocator.ModemLocation        // Embedded ModemLocation struct from modemLocator
}

// ModemStatusHandler fetches modem information and additional CMTS-related fields
func ModemStatusHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	//cmMacBytes, err := modemLocator.FindModemMac(modemID)
	//if err != nil {
	//	http.Error(w, fmt.Sprintf("Failed to locate MAC address for modem ID %s: %v", modemID, err), http.StatusInternalServerError)
	//	return
	//}
	//config.LogDebug("Discovered MAC: %v", cmMacBytes)
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Define OIDs
	oids := []string{
		mib.SysDescr,
		mib.DocsDevSerialNumber,
		mib.DocsDevMaxCpe,
		mib.DocsDevSwFilename,
		mib.DocsDevSwAdminStatus,
		mib.DocsDevSwOperStatus,
		mib.DocsDevSwCurrentVers,
		mib.DocsIfDocsisBaseCapability,
		mib.DocsIfCmStatusValue,
		mib.IfPhysAddress + ".2",
	}

	// Perform SNMP bulk request
	result, err := snmpClient.Get(oids)
	if err != nil || len(result.Variables) == 0 {
		http.Error(w, "Failed to retrieve modem status", http.StatusInternalServerError)
		return
	}

	// Initialize response
	response := ModemStatusResponse{ModemID: modemID}
	//response.CmMac = parseMAC(cmMacBytes)
	// Parse and map OID values to the response struct
	var cmMacBytes []byte
	for i, variable := range result.Variables {
		switch oids[i] {
		case mib.SysDescr:
			response.SysDescr = parseString(variable.Value)
		case mib.DocsDevSerialNumber:
			response.DocsDevSerialNumber = parseString(variable.Value)
		case mib.DocsDevMaxCpe:
			response.DocsDevMaxCpe = parseUint(variable.Value)
		case mib.DocsDevSwAdminStatus:
			response.DocsDevSwAdminStatus = parseSwAdminStatus(parseInt(variable.Value))
		case mib.DocsDevSwOperStatus:
			response.DocsDevSwOperStatus = parseSwOperStatus(parseInt(variable.Value))
		case mib.DocsDevSwFilename:
			response.DocsDevSwFilename = parseString(variable.Value)
		case mib.DocsDevSwCurrentVers:
			response.DocsDevSwCurrentVers = parseString(variable.Value)
		case mib.DocsIfDocsisBaseCapability:
			response.DocsIfDocsisBaseCapability = parseDocsisBaseCapability(parseInt(variable.Value))
		case mib.DocsIfCmStatusValue:
			response.DocsIfCmStatusValue = parseCmStatusValue(parseInt(variable.Value))
		case mib.IfPhysAddress + ".2":
			if macBytes, ok := variable.Value.([]byte); ok {
				cmMacBytes = macBytes
				response.CmMac = parseMAC(macBytes)
			}
		}
	}

	// Perform GetNext for docsIfCmCmtsAddress and parse the result
	_, cmtsAddressValue, err := snmpGetNext(snmpClient, mib.DocsIfCmCmtsAddress)
	if err != nil {
		http.Error(w, "Failed to retrieve CMTS address", http.StatusInternalServerError)
		return
	}

	// Parse docsIfCmCmtsAddress to extract mac-domain components
	macDomain := parseMacDomain(cmtsAddressValue)
	response.MacDomain = macDomain

	// Locate the modem on the CMTS
	location, err := modemLocator.LocateModem(cmMacBytes)
	if err == nil {
		// Embed the location details into the response
		response.ModemLocation = *location
	} else {
		config.LogDebug("Failed to locate modem on CMTS: %v", err)
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Failed to send response: %v", err)
		http.Error(w, "Failed to send response", http.StatusInternalServerError)
	}
}

func parseMacDomain(value interface{}) string {
	if val, ok := value.([]byte); ok && len(val) >= 6 {
		// Check for the OUI "00-80-41"
		oui := hex.EncodeToString(val[:3])
		if oui == "008041" || oui == "0090f0" {
			mdVC := int(val[3]) // 4th byte in decimal
			mdVS := int(val[4]) // 5th byte in decimal
			return fmt.Sprintf("%d:%d/0.0", mdVC, mdVS)
		}
		return fmt.Sprintf("No D3.1 MD: %s", oui)
	}
	return ""
}

// Helper function to perform SNMP GetNext request
func snmpGetNext(snmp *gosnmp.GoSNMP, oid string) (string, interface{}, error) {
	// Perform GetNext on a single OID
	result, err := snmp.GetNext([]string{oid})
	if err != nil || len(result.Variables) == 0 {
		return "", nil, err
	}
	return result.Variables[0].Name, result.Variables[0].Value, nil
}

// Helper function to parse a hex-encoded string from SNMP response
//func parseHexString(value interface{}) string {
//	if val, ok := value.([]byte); ok {
//		return hex.EncodeToString(val)
//	}
//	return ""
//}

// Helper function to parse a string from SNMP response
func parseString(value interface{}) string {
	if val, ok := value.([]byte); ok {
		return string(val)
	}
	return ""
}

// Helper function to parse unsigned integer
func parseUint(value interface{}) uint {
	if val, ok := value.(uint); ok {
		return val
	}
	return 0
}

// Helper function to parse an integer
func parseInt(value interface{}) int {
	if val, ok := value.(int); ok {
		return val
	}
	return 0
}

// Helper function to extract the index from OID string
//
//	func extractIndex(oid string) string {
//		oidParts := strings.Split(oid, ".")
//		return oidParts[len(oidParts)-1] // Get the last part
//	}
//
// parseSwOperStatus maps integer values to DOCSIS software operational status descriptions
func parseSwOperStatus(value int) string {
	switch value {
	case 1:
		return "inProgress"
	case 2:
		return "completeFromProvisioning"
	case 3:
		return "completeFromMgt"
	case 4:
		return "failed"
	case 5:
		return "other"
	default:
		return "unknown"
	}
}

// parseSwAdminStatus maps integer values to DOCSIS software administrative status descriptions
func parseSwAdminStatus(value int) string {
	switch value {
	case 1:
		return "upgradeFromMgt"
	case 2:
		return "allowProvisioningUpgrade"
	case 3:
		return "ignoreProvisioningUpgrade"
	default:
		return "unknown"
	}
}

// parseDocsisBaseCapability maps integer values to DOCSIS versions
func parseDocsisBaseCapability(value int) string {
	switch value {
	case 1:
		return "docsis10"
	case 2:
		return "docsis11"
	case 3:
		return "docsis20"
	case 4:
		return "docsis30"
	case 5:
		return "docsis31"
	default:
		return "unknown"
	}
}

// parseCmStatusValue maps integer values to CM status descriptions
func parseCmStatusValue(value int) string {
	switch value {
	case 1:
		return "other"
	case 2:
		return "notReady"
	case 3:
		return "notSynchronized"
	case 4:
		return "phySynchronized"
	case 21:
		return "dsTopologyResolutionInProgress"
	case 5:
		return "usParametersAcquired"
	case 22:
		return "rangingInProgress"
	case 6:
		return "rangingComplete"
	case 14:
		return "eaeInProgress"
	case 15:
		return "dhcpv4InProgress"
	case 16:
		return "dhcpv6InProgress"
	case 7:
		return "dhcpv4Complete"
	case 17:
		return "dhcpv6Complete"
	case 8:
		return "todEstablished"
	case 9:
		return "securityEstablished"
	case 10:
		return "configFileDownloadComplete"
	case 18:
		return "registrationInProgress"
	case 11:
		return "registrationComplete"
	case 13:
		return "accessDenied"
	case 12:
		return "operational"
	case 19:
		return "bpiInit"
	case 20:
		return "forwardingDisabled"
	case 23:
		return "rfMuteAll"
	default:
		return "unknown"
	}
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
