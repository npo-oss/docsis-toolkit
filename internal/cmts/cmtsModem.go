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
	CMTSUsID          int     `json:"cmts_us_id"`
	CenterFreqMhz     float64 `json:"center_freq_in_mhz"`
	RxPower           float64 `json:"rx_power"`
	UsSNR             float64 `json:"us_snr"`
	Unerroreds        int     `json:"unerroreds"`
	Correcteds        int     `json:"correcteds"`
	Uncorrectables    int     `json:"uncorrectables"`
	BER               float64 `json:"ber"`
	ModulationProfile float64 `json:"mod_prof"`
	Width             float64 `json:"width"`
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
		snrVal := results["snr"][usIfIndex]
		unerr := results["unerr"][usIfIndex]
		corr := results["corr"][usIfIndex]
		uncorr := results["uncorr"][usIfIndex]
		total := unerr + corr + uncorr
		var ber float64
		if total > 0 {
			ber = float64(corr+uncorr) / float64(total)
		}
		var Param = &db.GetUsDataByCmtsAndIfIndexParams{
			CmtsHostname: cmtsHostname,
			Ifindex:      int64(usIfIndex),
		}
		usData, _ := queries.GetUsDataByCmtsAndIfIndex(ctx, *Param)
		channels = append(channels, ExtendedRFUpChannel{
			CMTSUsID:          usIfIndex,
			RxPower:           float64(int(rxVal-int(usData.RxPower))) / 10, // absolute RxPower is not desirable. Rather we return a delta from the configured RxPower target to real.
			UsSNR:             float64(snrVal) / 10,
			Unerroreds:        unerr,
			Correcteds:        corr,
			Uncorrectables:    uncorr,
			BER:               ber,
			CenterFreqMhz:     float64(usData.Freq) / 1e6,
			ModulationProfile: float64(usData.ModProf),
			Width:             float64(usData.Width) / 1e6,
		})
	}

	return channels, nil
}
