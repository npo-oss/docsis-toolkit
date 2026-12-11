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
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// RFDownChannel represents a single downstream channel.
type RFDownChannel struct {
	ID               int      `json:"id"`
	Type             string   `json:"type"`
	CenterFreqMhz    float64  `json:"center_freq_in_mhz"`
	Width            *float64 `json:"width,omitempty"`
	Modulation       *int     `json:"modulation,omitempty"`
	Power            *float64 `json:"power,omitempty"`
	CWGood           *uint64  `json:"cw_good,omitempty"`
	CWCorrected      *uint64  `json:"cw_corrected,omitempty"`
	CWUncorrectable  *uint64  `json:"cw_uncorrectable,omitempty"`
	BERCorrected     *float64 `json:"ber_corrected,omitempty"`
	BERUncorrectable *float64 `json:"ber_uncorrectable,omitempty"`
	RxMER            *float64 `json:"mer,omitempty"`
}

// RFUpChannel represents a single upstream channel.
type RFUpChannel struct {
	ID              int      `json:"id"`
	Type            string   `json:"type"`
	CenterFreqMhz   float64  `json:"center_freq_in_mhz"`
	Width           *float64 `json:"width,omitempty"`
	Power           *float64 `json:"power,omitempty"`
	T3Timeout       *uint    `json:"t3_timeouts,omitempty"`
	T4Timeout       *uint    `json:"t4_timeouts,omitempty"`
	RangingAborteds *uint    `json:"ranging_aborteds,omitempty"`
	RangingStatus   *float64 `json:"ranging_status,omitempty"`
}

// MergedRFUpChannel is a superset of RFUpChannel and extended upstream data.
type MergedRFUpChannel struct {
	ID              int      `json:"id"`
	Type            string   `json:"type"`
	CenterFreqMhz   float64  `json:"center_freq_in_mhz"`
	Power           *float64 `json:"power,omitempty"`
	T3Timeout       *uint    `json:"t3_timeouts,omitempty"`
	T4Timeout       *uint    `json:"t4_timeouts,omitempty"`
	RangingAborteds *uint    `json:"ranging_aborteds,omitempty"`
	RangingStatus   *float64 `json:"ranging_status,omitempty"`

	// Extended fields.
	CMTSUsID          int     `json:"cmts_us_id"`
	RxPower           float64 `json:"rx_power"`
	UsSNR             float64 `json:"us_snr"`
	Unerroreds        int     `json:"unerroreds"`
	Correcteds        int     `json:"correcteds"`
	Uncorrectables    int     `json:"uncorrectables"`
	BER               float64 `json:"ber"`
	ModulationProfile float64 `json:"mod_prof"`
	Width             float64 `json:"width,omitempty"`
}

// RfChannelResponse represents the combined response.
type RfChannelResponse struct {
	ModemID         string                     `json:"modem_id"`
	DocsDownChannel []RFDownChannel            `json:"DocsDownChannel"`
	DocsUpChannel   []RFUpChannel              `json:"-"`
	Extended        []cmts.ExtendedRFUpChannel `json:"-"`
	MergedUpChannel []MergedRFUpChannel        `json:"DocsUpChannel,omitempty"`
}

// mergeUpChannels merges the base upstream channel slice with the extended data
// by matching on CenterFreqMhz. If an extended entry exists for a given channel,
// its extra fields are merged.
func mergeUpChannels(bases []RFUpChannel, exts []cmts.ExtendedRFUpChannel) []MergedRFUpChannel {
	// Build a map from center frequency to extended channel data.
	extMap := make(map[float64]cmts.ExtendedRFUpChannel)
	for _, e := range exts {
		extMap[e.CenterFreqMhz] = e
	}

	merged := make([]MergedRFUpChannel, 0, len(bases))
	for _, base := range bases {
		mergedCh := MergedRFUpChannel{
			ID:            base.ID,
			Type:          base.Type,
			CenterFreqMhz: base.CenterFreqMhz,
			//Width:           base.Width,
			Power:           base.Power,
			T3Timeout:       base.T3Timeout,
			T4Timeout:       base.T4Timeout,
			RangingAborteds: base.RangingAborteds,
			RangingStatus:   base.RangingStatus,
		}
		if ext, ok := extMap[base.CenterFreqMhz]; ok {
			mergedCh.CMTSUsID = ext.CMTSUsID
			mergedCh.RxPower = ext.RxPower
			mergedCh.UsSNR = ext.UsSNR
			mergedCh.Unerroreds = ext.Unerroreds
			mergedCh.Correcteds = ext.Correcteds
			mergedCh.Uncorrectables = ext.Uncorrectables
			mergedCh.BER = ext.BER
			mergedCh.ModulationProfile = ext.ModulationProfile
			mergedCh.Width = ext.Width
		}
		merged = append(merged, mergedCh)
	}
	return merged
}

// ModemRfChannelHandler is the entrypoint for handling RF channel requests.
func ModemRfChannelHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Note: The third parameter is maxRepetitions (set to 10).
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default, uint32(10))
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Fetch both upstream and downstream channels in one unified call.
	resp, err := FetchRfChannel(snmpClient)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch RF channel data: %v", err), http.StatusInternalServerError)
		return
	}
	resp.ModemID = modemID

	// Retrieve the extended upstream channel data.
	ext, err := cmts.GetExtendedRFUpChannelsForModem(modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fetch extended upstream channel data: %v", err), http.StatusInternalServerError)
		return
	}

	// Merge upstream channel data based on CenterFreqMhz.
	merged := mergeUpChannels(resp.DocsUpChannel, ext)
	resp.MergedUpChannel = merged

	// Optionally, clear original DocsUpChannel if only merged data is desired.
	// resp.DocsUpChannel = nil

	// Send JSON response.
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, fmt.Sprintf("Failed to encode response: %v", err), http.StatusInternalServerError)
	}
}

// FetchRfChannel retrieves both downstream and upstream channel data.
// It walks all relevant OIDs sequentially (logging the duration) and then merges
// the results into channel structs. All OIDs are indexed by the same SNMP ifIndex.
func FetchRfChannel(snmpClient *gosnmp.GoSNMP) (RfChannelResponse, error) {
	// Prepare maps for downstream parameters.
	downFreqMap := make(map[int]float64)
	downWidthMap := make(map[int]float64)
	downPowerMap := make(map[int]float64)
	downCWGoodMap := make(map[int]uint64)
	downCWCorrectedMap := make(map[int]uint64)
	downCWUncorrectableMap := make(map[int]uint64)
	downRxMerMap := make(map[int]float64)

	// Prepare maps for upstream parameters.
	upFreqMap := make(map[int]float64)
	upWidthMap := make(map[int]float64)
	upPowerMap := make(map[int]float64)
	upT3TimeoutMap := make(map[int]uint)
	upT4TimeoutMap := make(map[int]uint)
	upAbortedsMap := make(map[int]uint)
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
		//{oid: mib.DocsIfUpChannelWidth, targetMap: upWidthMap, scale: 1e6},
		{oid: mib.DocsIf3CmStatusUsTxPower, targetMap: upPowerMap, scale: 10},
		{oid: mib.DocsIf3CmStatusUsT3Timeouts, targetMap: upT3TimeoutMap, scale: 1},
		{oid: mib.DocsIf3CmStatusUsT4Timeouts, targetMap: upT4TimeoutMap, scale: 1},
		// Uncomment the next line if ranging aborteds are required.
		// {oid: mib.DocsIf3CmStatusUsRangingAborteds, targetMap: upAbortedsMap, scale: 1},
		{oid: mib.DocsIf3CmStatusUsRangingStatus, targetMap: upRangingStatusMap, scale: 1},
		//
		// Downstream channels.
		//
		{oid: mib.DocsIfDownChannelFrequency, targetMap: downFreqMap, scale: 1e6}, // Convert Hz to MHz.
		// Uncomment the next line if width data is required.
		// {oid: mib.DocsIfDownChannelWidth, targetMap: downWidthMap, scale: 1e6},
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
	var downChannels []RFDownChannel
	for index, freq := range downFreqMap {
		channelType := "sc-qam"
		if freq == 0 {
			channelType = "ofdm"
		}
		ch := RFDownChannel{
			ID:            index,
			Type:          channelType,
			CenterFreqMhz: freq,
			Width:         ptrIfExists(downWidthMap, index),
			Power:         ptrIfExists(downPowerMap, index),
			RxMER:         ptrIfExists(downRxMerMap, index),
		}
		// Calculate BER if all counter values are available.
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
	var upChannels []RFUpChannel
	for index, freq := range upFreqMap {
		channelType := "atdma"
		if freq == 0 {
			channelType = "ofdma"
		}
		ch := RFUpChannel{
			ID:              index,
			Type:            channelType,
			CenterFreqMhz:   freq,
			Width:           ptrIfExists(upWidthMap, index),
			Power:           ptrIfExists(upPowerMap, index),
			T3Timeout:       ptrIfExists(upT3TimeoutMap, index),
			T4Timeout:       ptrIfExists(upT4TimeoutMap, index),
			RangingAborteds: ptrIfExists(upAbortedsMap, index),
			RangingStatus:   ptrIfExists(upRangingStatusMap, index),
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
