package collector

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// CMTSModem represents a modem's MAC, IP address, and Mac-Domain Interface.
type CMTSModem struct {
	CMTS_CMID      uint64 `json:"cmts_cm_id"`
	CMTS_MdIfName  string `json:"cmts_md_if_name"`
	CMTS_MdIfIndex uint64 `json:"cmts_md_ifindex"`
	MacAddress     string `json:"cm_mac"`
	IpAddress      string `json:"cm_ip"`
}

// RetrieveCMTSModemList fetches the list of all modems on a given CMTS.
func RetrieveCMTSModemList(hostname string, cmtsConfig *config.DefaultSNMPConfig) ([]CMTSModem, error) {
	logger := logging.Logger().With(slog.String("cmts", hostname))
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to SNMP: %w", err)
	}
	defer snmpClient.Conn.Close()

	// Fetch modem MAC addresses, IP addresses, and Mac-Domain indices
	macResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIfCmtsCmStatusMacAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve modem MAC addresses: %w", err)
	}
	ipResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIfCmtsCmStatusIpAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve modem IP addresses: %w", err)
	}
	mdResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmtsCmRegStatusMdIfIndex)
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve modem mac-domain interfaces: %w", err)
	}

	// Map MAC addresses to SNMP index
	macToIdx := make(map[string]string)
	for _, pdu := range macResults {
		if macBytes, ok := pdu.Value.([]byte); ok {
			mac := parseMAC(macBytes)
			index := strings.TrimPrefix(pdu.Name, mib.DocsIfCmtsCmStatusMacAddress+".")
			macToIdx[index] = mac
		}
	}

	// Map CMTS CMID to MD Index and collect unique MD Indices
	mdIdxMap := make(map[string]uint64)
	uniqueMdIndices := make(map[uint64]bool)

	for _, pdu := range mdResults {
		index := strings.TrimPrefix(pdu.Name, mib.DocsIf3CmtsCmRegStatusMdIfIndex+".")

		// Convert MD index from SNMP response
		mdIndex, err := strconv.ParseUint(fmt.Sprintf("%v", pdu.Value), 10, 64)
		if err != nil {
			logger.Warn("invalid md ifindex value", slog.String("cmid", index), slog.Any("value", pdu.Value), slog.Any("err", err))
			continue
		}

		mdIdxMap[index] = mdIndex
		uniqueMdIndices[mdIndex] = true
	}

	// Construct modem list
	var modems []CMTSModem
	for _, pdu := range ipResults {
		index := strings.TrimPrefix(pdu.Name, mib.DocsIfCmtsCmStatusIpAddress+".")
		if mac, exists := macToIdx[index]; exists {
			ip, ok := pdu.Value.(string)
			if !ok { // a panic here would take down the whole process (collector goroutine)
				logger.Warn("unexpected cm ip value", slog.String("cmid", index), slog.Any("value", pdu.Value))
				continue
			}

			// Convert CM ID to uint64
			cmID, err := strconv.ParseUint(index, 10, 64)
			if err != nil {
				logger.Warn("invalid cm id", slog.String("cmid", index), slog.Any("err", err))
				continue
			}

			// Lookup MD IfIndex
			mdIfIndex, exists := mdIdxMap[index]
			if !exists {
				mdIfIndex = 0 // Default if missing
			}

			modems = append(modems, CMTSModem{
				CMTS_CMID:      cmID,
				MacAddress:     mac,
				IpAddress:      ip,
				CMTS_MdIfIndex: mdIfIndex,
			})
		}
	}
	// TODO -> this will be redundant with further db integration.
	// Fetch IfNames for MD indices
	mdIfNameMap := fetchIfNames(snmpClient, uniqueMdIndices)

	// Map IfNames to modems
	for i, modem := range modems {
		if ifName, exists := mdIfNameMap[modem.CMTS_MdIfIndex]; exists {
			modems[i].CMTS_MdIfName = ifName
		}
	}

	return modems, nil
}

// fetchIfNames retrieves interface names for unique MD indices
func fetchIfNames(snmpClient *gosnmp.GoSNMP, uniqueMdIndices map[uint64]bool) map[uint64]string {
	mdIfNameMap := make(map[uint64]string)

	for mdIndex := range uniqueMdIndices {
		oid := fmt.Sprintf("%s.%d", mib.IfName, mdIndex)
		result, err := snmp.SNMPGet(snmpClient, oid)
		if err != nil || len(result.Variables) == 0 {
			config.LogDebug("Failed to retrieve IfName for OID %s: %v", oid, err)
			continue
		}

		if val, ok := result.Variables[0].Value.([]byte); ok {
			mdIfNameMap[mdIndex] = string(val) // Convert []byte to string
		}
	}
	return mdIfNameMap
}

// parseMAC converts SNMP byte array to a readable MAC address format
func parseMAC(value []byte) string {
	if len(value) != 6 {
		return "invalid-mac"
	}
	return fmt.Sprintf("%02X%02X%02X%02X%02X%02X", value[0], value[1], value[2], value[3], value[4], value[5])
}

func buildIfStringMap(results []gosnmp.SnmpPDU, baseOID string) map[uint64]string {
	values := make(map[uint64]string)
	prefix := baseOID + "."
	for _, pdu := range results {
		indexStr := strings.TrimPrefix(pdu.Name, prefix)
		if indexStr == pdu.Name {
			continue
		}
		ifIndex, err := strconv.ParseUint(indexStr, 10, 64)
		if err != nil {
			config.LogDebug("Skipping invalid ifIndex for OID %s: %s", baseOID, indexStr)
			continue
		}
		values[ifIndex] = snmpValueToString(pdu.Value)
	}
	return values
}

func snmpValueToString(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// RetrieveCMTSIfTable walks the IfName MIB to get all interface indexes and names for a CMTS,
// then writes the data into the DB using DBExt function.
func RetrieveCMTSIfTable(ctx context.Context, hostname string, cmtsConfig *config.DefaultSNMPConfig) error {
	logger := logging.Logger().With(slog.String("cmts", hostname), slog.String("phase", "if_table"))
	logger.Info("retrieving ifTable")

	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig, uint32(30))
	if err != nil {
		return fmt.Errorf("failed to connect to SNMP: %w", err)
	}
	defer snmpClient.Conn.Close()

	// Walk IfName to retrieve all interfaces
	ifNameResults, err := snmp.SNMPWalk(snmpClient, mib.IfName)
	if err != nil {
		return fmt.Errorf("failed to retrieve IfName values: %w", err)
	}

	ifAliasResults, err := snmp.SNMPWalk(snmpClient, mib.IfAlias)
	if err != nil {
		logger.Warn("failed to retrieve IfAlias values", slog.Any("err", err))
	}

	aliasByIndex := buildIfStringMap(ifAliasResults, mib.IfAlias)

	dbExt := db.GetDBExt()
	// Process retrieved IfName values
	for _, pdu := range ifNameResults {
		// Extract ifIndex from OID
		indexStr := strings.TrimPrefix(pdu.Name, mib.IfName+".")
		ifIndex, err := strconv.ParseUint(indexStr, 10, 64)
		if err != nil {
			config.LogDebug("Skipping invalid ifIndex: %s", indexStr)
			continue
		}

		// Convert SNMP string value properly
		ifName := snmpValueToString(pdu.Value)

		alias := aliasByIndex[ifIndex]
		aliasValue := sql.NullString{}
		if alias != "" {
			aliasValue = sql.NullString{String: alias, Valid: true}
		}

		// Use DBExt to store the ifTable entry.
		if err := dbExt.InsertOrUpdateIfTable(ctx, db.InsertOrUpdateIfTableParams{
			CmtsHostname: hostname,
			Ifindex:      int64(ifIndex), // #nosec G115 -- ifIndex is an SNMP Integer32 (< 2^31)
			Ifname:       ifName,
			Ifalias:      aliasValue,
		}); err != nil {
			logger.Warn("failed to store iftable entry", slog.Int64("ifindex", int64(ifIndex)), slog.String("ifname", ifName), slog.Any("err", err)) // #nosec G115 -- ifIndex is an SNMP Integer32 (< 2^31)
			cmtsCollectorDBErrors.WithLabelValues("if_table").Inc()
		}
	}

	logger.Info("iftable stored")
	return nil
}

// RetrieveCMTSDsChannelTable queries SNMP for Docsis downchannel configuration and writes the results to the DB.
func RetrieveCMTSDsChannelTable(ctx context.Context, hostname string, cmtsConfig *config.DefaultSNMPConfig) error {
	logger := logging.Logger().With(slog.String("cmts", hostname), slog.String("phase", "ds_channel_table"))
	logger.Info("retrieving ds channel table")
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig, uint32(30))
	if err != nil {
		return fmt.Errorf("failed to connect to SNMP: %w", err)
	}
	defer snmpClient.Conn.Close()

	// walkInt returns a map[ifIndex]int for a given OID.
	walkInt := func(oid string) (map[int]int, error) {
		res, err := snmp.SNMPWalk(snmpClient, oid)
		if err != nil {
			return nil, err
		}
		m := make(map[int]int)
		for _, pdu := range res {
			// Extract ifIndex by trimming the OID prefix and converting.
			idxStr := strings.TrimPrefix(pdu.Name, oid+".")
			ifIndex, err := strconv.Atoi(idxStr)
			if err != nil {
				config.LogDebug("Skipping invalid ifIndex in %s: %s", oid, idxStr)
				continue
			}
			if v, ok := pdu.Value.(int); ok {
				m[ifIndex] = v
			} else {
				config.LogDebug("Unexpected type for %s value on ifIndex %d", oid, ifIndex)
			}
		}
		return m, nil
	}

	// Define the fields to retrieve with their OIDs and keys.
	fields := []struct {
		key string
		oid string
	}{
		{"id", mib.DocsIfDownChannelId},
		{"freq", mib.DocsIfDownChannelFrequency},
		{"width", mib.DocsIfDownChannelWidth},
		{"mod", mib.DocsIfDownChannelModulation},
	}

	results := make(map[string]map[int]int)
	for _, f := range fields {
		m, err := walkInt(f.oid)
		if err != nil {
			return fmt.Errorf("failed to walk %s: %w", f.oid, err)
		}
		results[f.key] = m
	}

	dbExt := db.GetDBExt()
	var processed float64
	// Loop over the channel IDs and update the DB.
	for ifIndex, chId := range results["id"] {
		// OFDM Channels have a zero value response in the downChannelTable for everything exept id.
		// Therfore we drop OFDM channels here and get ofdm data in a diffrent function
		if results["width"][ifIndex] == 0 {
			continue // skip further processing of OFDM-Channels
		}
		err = dbExt.InsertOrUpdateDsChannelTable(ctx, db.InsertOrUpdateDsChannelTableParams{
			CmtsHostname: hostname,
			Ifindex:      int64(ifIndex),
			ChType:       1, // Fixed for Docsis QAM downchannels. OFDM handled elsewhere
			ChID:         int64(chId),
			Freq:         int64(results["freq"][ifIndex]),
			Width:        int64(results["width"][ifIndex]),
			Modulation:   int64(results["mod"][ifIndex]),
		})
		if err != nil {
			logger.Warn("failed to store ds channel", slog.Int("ifindex", ifIndex), slog.Any("err", err))
			cmtsCollectorDBErrors.WithLabelValues("ds_channel").Inc()
		}
		if err == nil {
			processed++
		}
	}
	if processed > 0 {
		cmtsCollectorChannelsProcessed.WithLabelValues(hostname, "downstream").Add(processed)
	}

	logger.Info("ds channel table stored", slog.Float64("processed", processed))
	return nil
}

// RetrieveCMTSUsChannelTable queries SNMP for Docsis upchannel configuration and writes the results to the DB.
func RetrieveCMTSUsChannelTable(ctx context.Context, hostname string, cmtsConfig *config.DefaultSNMPConfig) error {
	logger := logging.Logger().With(slog.String("cmts", hostname), slog.String("phase", "us_channel_table"))
	logger.Info("retrieving us channel table")
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig, uint32(30))
	if err != nil {
		return fmt.Errorf("failed to connect to SNMP: %w", err)
	}
	defer snmpClient.Conn.Close()

	// walkInt returns a map[ifIndex]int for the given OID.
	walkInt := func(oid string) (map[int]int, error) {
		res, err := snmp.SNMPWalk(snmpClient, oid)
		if err != nil {
			return nil, err
		}
		m := make(map[int]int)
		prefix := oid + "."
		for _, pdu := range res {
			idxStr := strings.TrimPrefix(pdu.Name, prefix)
			ifIndex, err := strconv.Atoi(idxStr)
			if err != nil {
				config.LogDebug("Skipping invalid ifIndex in %s: %s", oid, idxStr)
				continue
			}
			if v, ok := pdu.Value.(int); ok {
				m[ifIndex] = v
			} else if u, ok := pdu.Value.(uint); ok {
				m[ifIndex] = int(u) // unsafe type conversion. only used because ModProf values are never negative
			} else {
				config.LogDebug("Unexpected type for %s on ifIndex %d", oid, ifIndex)
			}
		}
		return m, nil
	}

	// Define the fields to retrieve.
	fields := []struct {
		key string
		oid string
	}{
		{"id", mib.DocsIfUpChannelId},
		{"freq", mib.DocsIfUpChannelFrequency},
		{"width", mib.DocsIfUpChannelWidth},
		{"mod", mib.DocsIfUpChannelModulationProfile},
		{"RxPowerTarget", mib.DocsIf3CmtsSignalQualityExtExpectedRxSignalPower},
	}

	// Collect results for each field.
	results := make(map[string]map[int]int)
	for _, f := range fields {
		m, err := walkInt(f.oid)
		if err != nil {
			return fmt.Errorf("failed to walk %s: %w", f.oid, err)
		}
		results[f.key] = m
	}

	dbExt := db.GetDBExt()
	var processed float64
	// Insert/update each upstream channel into the DB.
	for ifIndex, chId := range results["id"] {
		err = dbExt.InsertOrUpdateUsChannelTable(ctx, db.InsertOrUpdateUsChannelTableParams{
			CmtsHostname: hostname,
			Ifindex:      int64(ifIndex),
			ChType:       2, // Docsis upstream channel type fixed to 2.
			ChID:         int64(chId),
			Freq:         int64(results["freq"][ifIndex]),
			Width:        int64(results["width"][ifIndex]),
			ModProf:      int64(results["mod"][ifIndex]),
			RxPower:      int64(results["RxPowerTarget"][ifIndex]) / 10,
		})
		if err != nil {
			logger.Warn("failed to store us channel", slog.Int("ifindex", ifIndex), slog.Any("err", err))
			cmtsCollectorDBErrors.WithLabelValues("us_channel").Inc()
		}
		if err == nil {
			processed++
		}
	}
	if processed > 0 {
		cmtsCollectorChannelsProcessed.WithLabelValues(hostname, "upstream").Add(processed)
	}

	logger.Info("us channel table stored", slog.Float64("processed", processed))
	return nil
}

// RetrieveCMTSChannelMapping retrieves the channel mapping from the CMTS via SNMP and writes the results into the cmts_us_ds_md_mapping table.
// The SNMP OID is of the form:
//
//	mib.DocsIf3MdUsToDsChMappingMdIfIndex.<us_ifIndex>.<ds_ifIndex>.<md_ifIndex>
func RetrieveCMTSChannelMapping(ctx context.Context, hostname string, cmtsConfig *config.DefaultSNMPConfig) error {
	logger := logging.Logger().With(slog.String("cmts", hostname), slog.String("phase", "channel_mapping"))
	logger.Info("retrieving channel mapping")

	// Initialize SNMP client.
	snmpClient, err := snmp.NewSNMPClient(hostname, cmtsConfig, uint32(30))
	if err != nil {
		return fmt.Errorf("failed to connect to SNMP: %w", err)
	}
	defer snmpClient.Conn.Close()

	// Walk the channel mapping OID.
	mappingResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3MdUsToDsChMappingMdIfIndex)
	if err != nil {
		return fmt.Errorf("failed to walk %s: %w", mib.DocsIf3MdUsToDsChMappingMdIfIndex, err)
	}

	dbExt := db.GetDBExt()
	var processed float64
	// Process each returned PDU.
	for _, pdu := range mappingResults {
		// Remove the prefix to get the indices string.
		indexStr := strings.TrimPrefix(pdu.Name, mib.DocsIf3MdUsToDsChMappingMdIfIndex+".")
		indices := strings.Split(indexStr, ".")
		if len(indices) != 3 {
			logger.Warn("skipping oid with unexpected number of indices", slog.String("oid", pdu.Name))
			continue
		}

		// Parse the three indices.
		usIfIndex, err := strconv.Atoi(indices[0])
		if err != nil {
			logger.Warn("invalid us_ifindex", slog.String("value", indices[0]), slog.String("oid", pdu.Name), slog.Any("err", err))
			continue
		}
		dsIfIndex, err := strconv.Atoi(indices[1])
		if err != nil {
			logger.Warn("invalid ds_ifindex", slog.String("value", indices[1]), slog.String("oid", pdu.Name), slog.Any("err", err))
			continue
		}
		mdIfIndex, err := strconv.Atoi(indices[2])
		if err != nil {
			logger.Warn("invalid md_ifindex", slog.String("value", indices[2]), slog.String("oid", pdu.Name), slog.Any("err", err))
			continue
		}

		// Insert or update the mapping in the database.
		err = dbExt.InsertOrUpdateChannelMappingTable(ctx, db.InsertOrUpdateChannelMappingTableParams{
			CmtsHostname: hostname,
			UsIfindex:    int64(usIfIndex),
			DsIfindex:    int64(dsIfIndex),
			MdIfindex:    int64(mdIfIndex),
		})
		if err != nil {
			logger.Warn("failed to store channel mapping", slog.Int("us_ifindex", usIfIndex), slog.Int("ds_ifindex", dsIfIndex), slog.Int("md_ifindex", mdIfIndex), slog.Any("err", err))
			cmtsCollectorDBErrors.WithLabelValues("channel_mapping").Inc()
		}
		if err == nil {
			processed++
		}
	}
	if processed > 0 {
		cmtsCollectorMappingsProcessed.WithLabelValues(hostname).Add(processed)
	}

	logger.Info("channel mapping stored", slog.Float64("processed", processed))
	return nil
}

// SaveOrUpdateModem stores or updates a modem entry in the database
func SaveOrUpdateModem(ctx context.Context, cmtsName string, modem CMTSModem) error {
	dbExt := db.GetDBExt()
	err := dbExt.InsertOrUpdateModem(ctx, db.InsertOrUpdateModemParams{
		CmtsHostname:  cmtsName,
		CmtsCmID:      int64(modem.CMTS_CMID), // #nosec G115 -- CM index is an SNMP Integer32 (< 2^31)
		CmMac:         modem.MacAddress,
		CmIp:          modem.IpAddress,
		CmtsMdIfIndex: int64(modem.CMTS_MdIfIndex), // #nosec G115 -- ifIndex is an SNMP Integer32 (< 2^31)
	})
	if err != nil {
		config.LogDebug("Failed to save modem (CMTS: %s, MAC: %s): %v", cmtsName, modem.MacAddress, err)
		cmtsCollectorDBErrors.WithLabelValues("modem").Inc()
	}
	return err
}

// GetAllModems retrieves all modems for a specific CMTS
func GetAllModems(ctx context.Context, cmtsName string) ([]CMTSModem, error) {
	q := db.GetDBExt().Queries
	rows, err := q.GetAllModemsByCMTS(ctx, cmtsName)
	if err != nil {
		return nil, err
	}

	var modems []CMTSModem
	for _, row := range rows {
		modems = append(modems, CMTSModem{
			CMTS_CMID:      uint64(row.CmtsCmID),      // #nosec G115 -- stored from a non-negative SNMP index
			CMTS_MdIfIndex: uint64(row.CmtsMdIfIndex), // #nosec G115 -- stored from a non-negative SNMP index
			MacAddress:     row.CmMac,
			IpAddress:      row.CmIp,
		})
	}

	return modems, nil
}

// CleanupStaleModems removes modems that haven't been updated recently.
func CleanupStaleModems(ctx context.Context) error {
	// Convert CMTSDiscoveryCleanup (hours) to seconds
	cleanupThresholdSec := int64(config.Config.DocsisToolkit.CMTSDiscoveryCleanup) * 3600

	// Calculate threshold timestamp for deletion
	staleThreshold := time.Now().Unix() - cleanupThresholdSec
	dbExt := db.GetDBExt()
	// Execute DELETE query
	deleted, err := dbExt.DeleteStaleModems(ctx, staleThreshold)
	if err != nil {
		return fmt.Errorf("error cleaning up stale modems: %w", err)
	}
	if deleted > 0 {
		cmtsCollectorCleanupDeleted.WithLabelValues("modems").Add(float64(deleted))
	}

	return nil
}

// CleanupStaleIfEntries removes old IfTable entries.
func CleanupStaleIfEntries(ctx context.Context) error {
	cleanupThresholdSec := int64(config.Config.DocsisToolkit.CMTSDiscoveryCleanup) * 3600
	staleThreshold := time.Now().Unix() - cleanupThresholdSec

	dbExt := db.GetDBExt()
	deleted, err := dbExt.DeleteStaleIfEntries(ctx, staleThreshold)
	if err != nil {
		return fmt.Errorf("error cleaning up stale interface entries: %w", err)
	}
	if deleted > 0 {
		cmtsCollectorCleanupDeleted.WithLabelValues("interfaces").Add(float64(deleted))
	}
	return nil
}

// CleanupOrphanedModemSysDescr removes sysDescr entries without corresponding modems.
func CleanupOrphanedModemSysDescr(ctx context.Context) error {
	dbExt := db.GetDBExt()
	deleted, err := dbExt.DeleteOrphanedModemSysDescr(ctx)
	if err != nil {
		return fmt.Errorf("error cleaning up orphaned modem sysdescr: %w", err)
	}
	if deleted > 0 {
		cmtsCollectorCleanupDeleted.WithLabelValues("sysdescr").Add(float64(deleted))
	}
	return nil
}
