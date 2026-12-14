package modem

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/cmts"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// RFDownChannel represents a single downstream channel.
type RFDownChannel struct {
	ID               int      `json:"ifindex"`
	Type             string   `json:"type"`
	CenterFreqMhz    *float64 `json:"center_freq_in_mhz"`
	Power            *float64 `json:"power_dbmv"`
	CWGood           *uint64  `json:"cw_good"`
	CWCorrected      *uint64  `json:"cw_corrected"`
	CWUncorrectable  *uint64  `json:"cw_uncorrectable"`
	BERCorrected     *float64 `json:"corrected_ratio"`
	BERUncorrectable *float64 `json:"uncorrectable_ratio"`
	RxMER            *float64 `json:"mer_db"`
}

// RFUpChannel represents a single upstream channel.
type RFUpChannel struct {
	ID            int                       `json:"ifindex"`
	Type          string                    `json:"type"`
	CenterFreqMhz *float64                  `json:"center_freq_in_mhz"`
	Power         *float64                  `json:"power_dbmv"`
	T3Timeout     *uint                     `json:"t3_timeouts"`
	T4Timeout     *uint                     `json:"t4_timeouts"`
	CMTS          *cmts.ExtendedRFUpChannel `json:"cmts"`
	RangingStatus *float64                  `json:"ranging_status"`
}

type RfChannelResponse struct {
	ModemID         string          `json:"modem_id"`
	DocsDownChannel []RFDownChannel `json:"docs_down_channel"`
	DocsUpChannel   []RFUpChannel   `json:"docs_up_channel"`
	Warning         string          `json:"warning,omitempty"`
}

func ModemRfChannelHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Note: The third parameter is maxRepetitions (set to 10).
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default, uint32(10))
	if err != nil {
		httpjson.Failure(w, 502, "Failed to connect to SNMP", err)
		return
	}
	defer snmpClient.Conn.Close()

	// Fetch both upstream and downstream channels in one unified call.
	resp, err := FetchRfChannel(snmpClient)
	if err != nil {
		httpjson.Failure(w, 502, "Failed to fetch RF channel data", err)
		return
	}
	resp.ModemID = modemID

	// Retrieve the extended upstream channel data.
	ext, err := cmts.GetExtendedRFUpChannelsForModem(modemID)
	if err != nil {
		config.LogDebug("RF upstream enrichment failed: %v", err)
		resp.Warning = "CMTS upstream measurements unavailable"
	}
	for i, channel := range resp.DocsUpChannel {
		for _, e := range ext {
			if channel.CenterFreqMhz != nil && *channel.CenterFreqMhz == e.CenterFreqMhz {
				resp.DocsUpChannel[i].CMTS = &e
				break
			}
		}
	}
	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		httpjson.Failure(w, 500, "Failed to encode response", err)
	}
}

// FetchRfChannel retrieves both downstream and upstream channel data.
// It walks all relevant OIDs sequentially (logging the duration) and then merges
// the results into channel structs. All OIDs are indexed by the same SNMP ifIndex.
func FetchRfChannel(snmpClient *gosnmp.GoSNMP) (RfChannelResponse, error) {
	// Prepare maps for downstream parameters.
	downFreqMap := make(map[int]float64)
	downPowerMap := make(map[int]float64)
	downCWGoodMap := make(map[int]uint64)
	downCWCorrectedMap := make(map[int]uint64)
	downCWUncorrectableMap := make(map[int]uint64)
	downRxMerMap := make(map[int]float64)

	// Prepare maps for upstream parameters.
	upFreqMap := make(map[int]float64)
	upPowerMap := make(map[int]float64)
	upT3TimeoutMap := make(map[int]uint)
	upT4TimeoutMap := make(map[int]uint)
	upRangingStatusMap := make(map[int]float64)

	// Unified walk configuration.
	type walkConfig struct {
		oid       string
		targetMap interface{}
		scale     float64
	}
	walks := []walkConfig{
		//
		// Upstream channels.
		//
		{oid: mib.DocsIfUpChannelFrequency, targetMap: upFreqMap, scale: 1e6},
		{oid: mib.DocsIf3CmStatusUsTxPower, targetMap: upPowerMap, scale: 10},
		{oid: mib.DocsIf3CmStatusUsT3Timeouts, targetMap: upT3TimeoutMap, scale: 1},
		{oid: mib.DocsIf3CmStatusUsT4Timeouts, targetMap: upT4TimeoutMap, scale: 1},
		{oid: mib.DocsIf3CmStatusUsRangingStatus, targetMap: upRangingStatusMap, scale: 1},
		//
		// Downstream channels.
		//
		{oid: mib.DocsIfDownChannelFrequency, targetMap: downFreqMap, scale: 1e6}, // Convert Hz to MHz.
		{oid: mib.DocsIfDownChannelPower, targetMap: downPowerMap, scale: 10},
		{oid: mib.DocsIfSigQExtUnerroreds, targetMap: downCWGoodMap, scale: 1},
		{oid: mib.DocsIfSigQExtCorrecteds, targetMap: downCWCorrectedMap, scale: 1},
		{oid: mib.DocsIfSigQExtUncorrectables, targetMap: downCWUncorrectableMap, scale: 1},
		{oid: mib.DocsIf3SignalQualityExtRxMER, targetMap: downRxMerMap, scale: 10},
	}

	// Start the timer for the walking step.
	start := time.Now()

	// Walk each OID sequentially and process the results immediately.
	for _, w := range walks {
		results, err := snmp.SNMPWalk(snmpClient, w.oid)
		if err != nil {
			return RfChannelResponse{}, fmt.Errorf("failed to walk OID %s: %v", w.oid, err)
		}
		for _, pdu := range results {
			parseSnmpValueToMap(pdu, w.targetMap, w.scale)
		}
	}

	// Log the duration of the walking step.
	duration := time.Since(start)
	config.LogDebug("RfChannel SNMP walking took: %v", duration)

	// Build downstream channels.
	downChannels := []RFDownChannel{}
	for index, freq := range downFreqMap {
		channelType := "sc-qam"
		if freq == 0 {
			channelType = "ofdm"
		}
		ch := RFDownChannel{
			ID:   index,
			Type: channelType,

			Power: ptrIfExists(downPowerMap, index),
			RxMER: ptrIfExists(downRxMerMap, index),
		}
		// Calculate BER if all counter values are available.
		if freq > 0 {
			ch.CenterFreqMhz = &freq
		}
		ch.CWGood = ptrIfExists(downCWGoodMap, index)
		ch.CWCorrected = ptrIfExists(downCWCorrectedMap, index)
		ch.CWUncorrectable = ptrIfExists(downCWUncorrectableMap, index)
		if good, ok1 := downCWGoodMap[index]; ok1 {
			if corrected, ok2 := downCWCorrectedMap[index]; ok2 {
				if uncorrectable, ok3 := downCWUncorrectableMap[index]; ok3 {
					total := good + corrected + uncorrectable
					if total > 0 {
						berCorrected := float64(corrected) / float64(total)
						berUncorrectable := float64(uncorrectable) / float64(total)
						ch.BERCorrected = &berCorrected
						ch.BERUncorrectable = &berUncorrectable
					}
				}
			}
		}
		downChannels = append(downChannels, ch)
	}

	// Build upstream channels.
	upChannels := []RFUpChannel{}
	for index, freq := range upFreqMap {
		channelType := "atdma"
		if freq == 0 {
			channelType = "ofdma"
		}
		ch := RFUpChannel{
			ID:   index,
			Type: channelType,

			Power:         ptrIfExists(upPowerMap, index),
			T3Timeout:     ptrIfExists(upT3TimeoutMap, index),
			T4Timeout:     ptrIfExists(upT4TimeoutMap, index),
			RangingStatus: ptrIfExists(upRangingStatusMap, index),
		}
		if freq > 0 {
			ch.CenterFreqMhz = &freq
		}
		upChannels = append(upChannels, ch)
	}

	return RfChannelResponse{
		DocsDownChannel: downChannels,
		DocsUpChannel:   upChannels,
	}, nil
}

// parseSnmpValueToMap processes an SNMP PDU and stores the scaled value into the provided map.
func parseSnmpValueToMap(pdu gosnmp.SnmpPDU, targetMap interface{}, scale float64) {
	parts := strings.Split(pdu.Name, ".")
	channelID, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		config.LogDebug("Error parsing channel ID from OID: %v", err)
		return
	}

	switch v := pdu.Value.(type) {
	case int:
		if m, ok := targetMap.(map[int]int); ok {
			m[channelID] = v
		} else if m, ok := targetMap.(map[int]float64); ok {
			m[channelID] = float64(v) / scale
		}
	case uint64:
		if m, ok := targetMap.(map[int]uint64); ok {
			m[channelID] = v
		} else if m, ok := targetMap.(map[int]float64); ok {
			m[channelID] = float64(v) / scale
		}
	case uint:
		if m, ok := targetMap.(map[int]uint); ok {
			m[channelID] = v
		} else if m, ok := targetMap.(map[int]float64); ok {
			m[channelID] = float64(v) / scale
		}
	case float64:
		if m, ok := targetMap.(map[int]float64); ok {
			m[channelID] = v / scale
		}
	default:
		config.LogDebug("Unexpected SNMP value type for channel ID %d: %T", channelID, pdu.Value)
	}
}

// ptrIfExists is a generic helper that returns a pointer to the value for the given key if it exists.
func ptrIfExists[T any](m map[int]T, key int) *T {
	if v, ok := m[key]; ok {
		return &v
	}
	return nil
}
