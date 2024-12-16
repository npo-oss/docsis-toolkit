package modemLocator

import (
	"fmt"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemLocation represents the details of a modem's location in the CMTS network.
type ModemLocation struct {
	CMTSHostname    string `json:"cmts_hostname"`
	CMTSIndex       int    `json:"cmts_modem_index"`
	LastUpdateDelta uint32 `json:"last_cm_status_change"`
	CMTSUsIfIndex   int    `json:"cmts_us_index"`
	CMTSMdIfIndex   int    `json:"cmts_md_index"`
	CMTSUsIfName    string `json:"cmts_us_name"`
	CMTSMdIfName    string `json:"cmts_md_name"`
}

// LocateModem locates a modem across all configured CMTSes.
func LocateModem(macBytes []byte) (*ModemLocation, error) {
	config.LogDebug("Starting modem location search for MAC: %v", macBytes)

	var wg sync.WaitGroup
	results := make(chan *ModemLocation)
	errors := make(chan error, len(config.Config.CMTS)) // Buffer errors for all CMTSes

	// Pre-construct the OID for the MAC address once
	macOID := fmt.Sprintf("%s.%d.%d.%d.%d.%d.%d", mib.DocsIfCmtsCmPtr, macBytes[0], macBytes[1], macBytes[2], macBytes[3], macBytes[4], macBytes[5])

	// Iterate through all CMTS configurations in parallel. elect the one with the latest cm status data
	for hostname, cmtsConfig := range config.Config.CMTS {
		wg.Add(1)

		go func(hostname string, cmtsConfig config.DefaultSNMPConfig) {
			defer wg.Done()

			config.LogDebug("Querying CMTS: %s", hostname)

			/*
				Every cmts that kows the modem will need to return that cm ID within 40ms.
				I have not found this to be an issue with Cisco and Harmonic CMTS within 10ms RTT.
				The timeout is very short, as a snmp agent not having a instance of the mac adress may not answer fast enough.
				Query performance unfortunaely directly correleates with this -> may be tuned
			*/
			//Create SNMP client with short timeout and no retries.
			snmpClient, err := newSNMPClientWithConfig(hostname, &cmtsConfig, 40*time.Millisecond, 0)
			if err != nil {
				errors <- fmt.Errorf("failed to create SNMP client for %s: %v", hostname, err)
				return
			}
			defer snmpClient.Conn.Close()

			// Query the OID for docsIfCmtsCmPtr
			macResult, err := snmpClient.Get([]string{macOID})
			if err != nil || len(macResult.Variables) == 0 || macResult.Variables[0].Value == nil {
				// Skip if CM Index not found
				config.LogDebug("MAC not found on CMTS %s", hostname)
				return
			}

			// Parse the CM Index
			cmIndex, ok := macResult.Variables[0].Value.(int)
			if !ok {
				errors <- fmt.Errorf("invalid CM Index returned by %s", hostname)
				return
			}
			config.LogDebug("Found CM Index %d on %s", cmIndex, hostname)

			// Query DocsIfCmtsCmStatusValueLastUpdate
			lastUpdateOID := fmt.Sprintf("%s.%d", mib.DocsIfCmtsCmStatusValueLastUpdate, cmIndex)
			lastUpdateResult, err := snmpClient.Get([]string{lastUpdateOID})
			if err != nil || len(lastUpdateResult.Variables) == 0 {
				errors <- fmt.Errorf("failed to retrieve LastUpdate from %s", hostname)
				return
			}
			lastUpdate := parseUint(lastUpdateResult.Variables[0].Value)
			config.LogDebug("LastUpdate for CM Index %d on %s: %d", cmIndex, hostname, lastUpdate)

			// Fetch SysUpTime now that the modem is confirmed on this CMTS
			sysUptimeResult, err := snmpClient.Get([]string{mib.SysUpTime})
			if err != nil || len(sysUptimeResult.Variables) == 0 || sysUptimeResult.Variables[0].Value == nil {
				errors <- fmt.Errorf("failed to retrieve SysUpTime from %s: %v", hostname, err)
				return
			}
			sysUptime := parseUint(sysUptimeResult.Variables[0].Value)
			config.LogDebug("SysUpTime for %s: %d", hostname, sysUptime)

			// Calculate the delta
			lastUpdateDelta := sysUptime - lastUpdate
			config.LogDebug("LastUpdateDelta for CM Index %d on %s: %d", cmIndex, hostname, lastUpdateDelta)

			// Send results back to the channel
			results <- &ModemLocation{
				CMTSHostname:    hostname,
				CMTSIndex:       cmIndex,
				LastUpdateDelta: lastUpdateDelta,
			}
		}(hostname, cmtsConfig)
	}

	// Close results channel after all goroutines complete
	go func() {
		wg.Wait()
		close(results)
		close(errors)
	}()

	// Select the best location from the results
	var bestLocation *ModemLocation
	for loc := range results {
		if bestLocation == nil || loc.LastUpdateDelta < bestLocation.LastUpdateDelta {
			bestLocation = loc
		}
	}

	// If no results, return an error
	if bestLocation == nil {
		return nil, fmt.Errorf("modem not found across all CMTS configurations")
	}

	// Retrieve additional details for the best location
	finalDetails, err := retrieveModemDetails(bestLocation)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve modem details: %v", err)
	}
	config.LogDebug("Final Location: %+v", finalDetails)

	return finalDetails, nil
}

// retrieveModemDetails fetches additional modem details from the specified CMTS.
func retrieveModemDetails(location *ModemLocation) (*ModemLocation, error) {
	cmtsConfig := config.Config.CMTS[location.CMTSHostname]

	// Create SNMP client
	snmpClient, err := snmp.NewSNMPClient(location.CMTSHostname, &cmtsConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create SNMP client for %s: %v", location.CMTSHostname, err)
	}
	defer snmpClient.Conn.Close()

	// Fetch downstream and upstream indices
	//dsOID := fmt.Sprintf("%s.%d", mib.DocsIfCmtsCmStatusDownChannelIfIndex, location.CMTSIndex) // Ds is irrelevant for now
	usOID := fmt.Sprintf("%s.%d", mib.DocsIfCmtsCmStatusUpChannelIfIndex, location.CMTSIndex)
	mdOID := fmt.Sprintf("%s.%d", mib.DocsIf3CmtsCmRegStatusMdIfIndex, location.CMTSIndex)

	mdResult, err := snmpClient.Get([]string{mdOID})
	if err != nil || len(mdResult.Variables) == 0 {
		return nil, fmt.Errorf("failed to retrieve downstream index for %s: %v", location.CMTSHostname, err)
	}
	location.CMTSMdIfIndex = parseInt(mdResult.Variables[0].Value)

	usResult, err := snmpClient.Get([]string{usOID})
	if err != nil || len(usResult.Variables) == 0 {
		return nil, fmt.Errorf("failed to retrieve upstream index for %s: %v", location.CMTSHostname, err)
	}
	location.CMTSUsIfIndex = parseInt(usResult.Variables[0].Value)

	// Fetch interface names
	ifNameOID := fmt.Sprintf("%s.%d", mib.IfName, location.CMTSMdIfIndex)
	ifNameResult, err := snmpClient.Get([]string{ifNameOID})
	if err == nil && len(ifNameResult.Variables) > 0 {
		location.CMTSMdIfName = parseString(ifNameResult.Variables[0].Value)
	}

	ifNameOID = fmt.Sprintf("%s.%d", mib.IfName, location.CMTSUsIfIndex)
	ifNameResult, err = snmpClient.Get([]string{ifNameOID})
	if err == nil && len(ifNameResult.Variables) > 0 {
		location.CMTSUsIfName = parseString(ifNameResult.Variables[0].Value)
	}

	return location, nil
}

// Helper functions for parsing SNMP values
func parseUint(value interface{}) uint32 {
	if val, ok := value.(uint32); ok {
		return val
	}
	return 0
}

func parseInt(value interface{}) int {
	if val, ok := value.(int); ok {
		return val
	}
	return 0
}

func parseString(value interface{}) string {
	if val, ok := value.([]byte); ok {
		return string(val)
	}
	return ""
}

func newSNMPClientWithConfig(hostname string, config *config.DefaultSNMPConfig, timeout time.Duration, retries int) (*gosnmp.GoSNMP, error) {
	client := &gosnmp.GoSNMP{
		Target:    hostname,
		Port:      161,
		Community: config.ReadCommunity,
		Version:   gosnmp.Version2c, // Default to SNMP v2c
		Timeout:   timeout,
		Retries:   retries,
	}

	// Set SNMP version and security details if SNMPv3 is used
	if config.SNMPVersion == "3" {
		client.Version = gosnmp.Version3
		client.SecurityModel = gosnmp.UserSecurityModel
		client.MsgFlags = gosnmp.NoAuthNoPriv
		client.SecurityParameters = &gosnmp.UsmSecurityParameters{
			UserName: config.Username,
		}

		// Configure authentication and privacy settings if provided
		if config.SecurityLevel == "authPriv" {
			client.MsgFlags = gosnmp.AuthPriv
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).AuthenticationProtocol = gosnmp.SHA
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).AuthenticationPassphrase = config.AuthPassword
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).PrivacyProtocol = gosnmp.AES
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).PrivacyPassphrase = config.PrivPassword
		} else if config.SecurityLevel == "authNoPriv" {
			client.MsgFlags = gosnmp.AuthNoPriv
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).AuthenticationProtocol = gosnmp.SHA
			client.SecurityParameters.(*gosnmp.UsmSecurityParameters).AuthenticationPassphrase = config.AuthPassword
		}
	}

	err := client.Connect()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to SNMP target %s: %w", hostname, err)
	}

	return client, nil
}
