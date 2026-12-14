package cmts

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ExtendedRFUpChannel contains extended upstream channel information.
type ExtendedRFUpChannel struct {
	CenterFreqMhz     float64  `json:"-"`
	CMTSUsID          int      `json:"cmts_ifindex"`
	RxPower           float64  `json:"rx_delta_db"`
	UsSNR             *float64 `json:"us_snr_db"`
	Unerroreds        *int     `json:"unerroreds"`
	Correcteds        *int     `json:"correcteds"`
	Uncorrectables    *int     `json:"uncorrectables"`
	ModulationProfile int64    `json:"modulation_profile"`
	Width             float64  `json:"width_mhz"`
}

// GetExtendedRFUpChannelsForModem retrieves extended upstream channel info for a given modem. ATDMA only for now
func GetExtendedRFUpChannelsForModem(modemId string) ([]ExtendedRFUpChannel, error) {
	// Open a read-only DB connection.
	database, err := db.OpenReadDB("docsis-toolkit.db")
	if err != nil {
		return nil, fmt.Errorf("DB connection error: %w", err)
	}
	defer database.Close()
	queries := db.New(database)

	// Use a background context for the DB query.
	ctx := context.Background()
	modemRow, err := queries.GetModemCmIdByCmIp(ctx, modemId)
	if err != nil {
		return nil, fmt.Errorf("failed to get modem cmid for %s: %w", modemId, err)
	}
	cmtsHostname := modemRow.CmtsHostname
	cmid := modemRow.CmtsCmID
	cmtsConfig, err := config.GetCMTSConfig(cmtsHostname)
	if err != nil {
		return nil, nil
	}
	// Create an SNMP client for the CMTS.
	snmpClient, err := snmp.NewSNMPClient(cmtsHostname, cmtsConfig, uint32(30))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to SNMP on %s: %w", cmtsHostname, err)
	}
	defer snmpClient.Conn.Close()

	// walkInt returns a map[ifIndex]int for a given base OID.
	// It appends the cmid to the base OID and converts the value regardless of type.
	walkInt := func(baseOid string) (map[int]int, error) {
		oid := fmt.Sprintf("%s.%d", baseOid, cmid)
		res, err := snmp.SNMPWalk(snmpClient, oid)
		if err != nil {
			return nil, err
		}
		m := make(map[int]int)
		prefix := oid + "."
		for _, pdu := range res {
			idxStr := strings.TrimPrefix(pdu.Name, prefix)
			usIfIndex, err := strconv.Atoi(idxStr)
			if err != nil {
				continue
			}
			switch v := pdu.Value.(type) {
			case int:
				m[usIfIndex] = v
			case uint:
				m[usIfIndex] = int(v)
			default:
				continue
			}
		}
		return m, nil
	}

	// Define the fields to retrieve.
	// These OIDs are from DOCS-IF3-MIB.
	fields := []struct {
		key string
		oid string
	}{
		{"rx", mib.DocsIf3CmtsCmUsStatusRxPower},            // RxPower
		{"snr", mib.DocsIf3CmtsCmUsStatusSignalNoise},       // Upstream SNR
		{"unerr", mib.DocsIf3CmtsCmUsStatusUnerroreds},      // Unerroreds
		{"corr", mib.DocsIf3CmtsCmUsStatusCorrecteds},       // Correcteds
		{"uncorr", mib.DocsIf3CmtsCmUsStatusUncorrectables}, // Uncorrectables
	}

	// Collect SNMP results for each field.
	results := make(map[string]map[int]int)
	for _, f := range fields {
		m, err := walkInt(f.oid)
		if err != nil {
			return nil, fmt.Errorf("failed to walk %s: %w", f.oid, err)
		}
		results[f.key] = m
	}

	// Build the extended channel slice.
	var channels []ExtendedRFUpChannel
	// Use the keys from the RxPower map as the base.
	for usIfIndex, rxVal := range results["rx"] {
		counter := func(key string) *int {
			v, ok := results[key][usIfIndex]
			if !ok {
				return nil
			}
			return &v
		}
		var snr *float64
		if v, ok := results["snr"][usIfIndex]; ok {
			snr = new(float64(v) / 10)
		}
		var Param = &db.GetUsDataByCmtsAndIfIndexParams{
			CmtsHostname: cmtsHostname,
			Ifindex:      int64(usIfIndex),
		}
		usData, err := queries.GetUsDataByCmtsAndIfIndex(ctx, *Param)
		if err != nil || usData.Freq == 0 {
			continue
		}
		channels = append(channels, ExtendedRFUpChannel{
			CMTSUsID:       usIfIndex,
			RxPower:        float64(rxVal-int(usData.RxPower)) / 10, // absolute RxPower is not desirable. Rather we return a delta from the configured RxPower target to real.
			UsSNR:          snr,
			Unerroreds:     counter("unerr"),
			Correcteds:     counter("corr"),
			Uncorrectables: counter("uncorr"),

			CenterFreqMhz:     float64(usData.Freq) / 1e6,
			ModulationProfile: usData.ModProf,
			Width:             float64(usData.Width) / 1e6,
		})
	}

	return channels, nil
}
