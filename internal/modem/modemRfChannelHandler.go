package modem

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// RFDownChannel represents a single downstream channel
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

// RFUpChannel represents a single upstream channel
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

// RfChannelResponse represents the response for the RF Channel handler
type RfChannelResponse struct {
	ModemID         string          `json:"modem_id"`
	DocsDownChannel []RFDownChannel `json:"DocsDownChannel"`
	DocsUpChannel   []RFUpChannel   `json:"DocsUpChannel,omitempty"` // Placeholder for upstream channels
}

// ModemRfChannelHandler handles requests for RF channels
func ModemRfChannelHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Retrieve downstream channel frequency data
	var downstreamChannels []RFDownChannel
	dsResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIfDownChannelFrequency)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to perform SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	for _, pdu := range dsResults {
		if value, ok := pdu.Value.(int); ok {
			parts := strings.Split(pdu.Name, ".")
			channelID, err := strconv.Atoi(parts[len(parts)-1])
			if err != nil {
				config.LogDebug("Failed to parse channel ID from OID %s: %v", pdu.Name, err)
				continue
			}

			channelType := "sc-qam"
			if value == 0 {
				channelType = "ofdm"
			}

			downstreamChannels = append(downstreamChannels, RFDownChannel{
				ID:            channelID,
				Type:          channelType,
				CenterFreqMhz: float64(value) / 1e6,
			})
		}
	}

	// Fetch additional data if downstream channels exist
	if len(downstreamChannels) > 0 {
		err = fetchDownstreamData(snmpClient, downstreamChannels)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch downstream data: %v", err), http.StatusInternalServerError)
			return
		}
	}
	// Retrieve upstream channel frequency data
	var upstreamChannels []RFUpChannel
	usResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIfUpChannelFrequency)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to perform SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	for _, pdu := range usResults {
		if value, ok := pdu.Value.(int); ok {
			parts := strings.Split(pdu.Name, ".")
			channelID, err := strconv.Atoi(parts[len(parts)-1])
			if err != nil {
				config.LogDebug("Failed to parse channel ID from OID %s: %v", pdu.Name, err)
				continue
			}

			channelType := "atdma"
			if value == 0 {
				channelType = "ofdma"
			}

			upstreamChannels = append(upstreamChannels, RFUpChannel{
				ID:            channelID,
				Type:          channelType,
				CenterFreqMhz: float64(value) / 1e6,
			})
		}
	}

	// Fetch additional data if downstream channels exist
	if len(upstreamChannels) > 0 {
		err = fetchUptreamData(snmpClient, upstreamChannels)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch downstream data: %v", err), http.StatusInternalServerError)
			return
		}
	}

	// Prepare response
	response := RfChannelResponse{
		ModemID:         modemID,
		DocsDownChannel: downstreamChannels,
		DocsUpChannel:   upstreamChannels, // Placeholder for upstream channels
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to encode response: %v", err), http.StatusInternalServerError)
	}
}

// fetchDownstreamData fetches additional details for downstream channels
func fetchDownstreamData(snmpClient *gosnmp.GoSNMP, downstreamChannels []RFDownChannel) error {
	// Define maps for storing SNMP data
	channelWidths := make(map[int]float64)
	channelModulations := make(map[int]int)
	channelPowers := make(map[int]float64)
	cwGood := make(map[int]uint64)
	cwCorrected := make(map[int]uint64)
	cwUncorrectable := make(map[int]uint64)
	sigQRxMer := make(map[int]float64)

	// Define SNMP walks for each parameter
	walks := []struct {
		oid       string
		targetMap interface{}
		scale     float64
	}{
		{mib.DocsIfDownChannelWidth, channelWidths, 1e6}, // Convert Hz to MHz
		//{mib.DocsIfDownChannelModulation, channelModulations, 1}, // uncomment if needed
		{mib.DocsIfDownChannelPower, channelPowers, 10}, // Scale by 10
		{mib.DocsIfSigQExtUnerroreds, cwGood, 1},
		{mib.DocsIfSigQExtCorrecteds, cwCorrected, 1},
		{mib.DocsIfSigQExtUncorrectables, cwUncorrectable, 1},
		{mib.DocsIf3SignalQualityExtRxMER, sigQRxMer, 10}, // Scale by 10
	}

	// Perform all SNMP walks
	for _, walk := range walks {
		results, err := snmp.SNMPWalk(snmpClient, walk.oid)
		if err != nil {
			return fmt.Errorf("failed to walk OID %s: %v", walk.oid, err)
		}
		for _, pdu := range results {
			parseSnmpValueToMap(pdu, walk.targetMap, walk.scale)
		}
	}

	// Process the gathered data into downstreamChannels
	for i, channel := range downstreamChannels {
		if channel.Type == "sc-qam" {
			if width, ok := channelWidths[channel.ID]; ok {
				downstreamChannels[i].Width = &width
			}
			if modulation, ok := channelModulations[channel.ID]; ok {
				downstreamChannels[i].Modulation = &modulation
			}
			if power, ok := channelPowers[channel.ID]; ok {
				downstreamChannels[i].Power = &power
			}
			if rxMER, ok := sigQRxMer[channel.ID]; ok {
				downstreamChannels[i].RxMER = &rxMER
			}

			good, goodOk := cwGood[channel.ID]
			corrected, correctedOk := cwCorrected[channel.ID]
			uncorrectable, uncorrectableOk := cwUncorrectable[channel.ID]

			if goodOk && correctedOk && uncorrectableOk {
				total := good + corrected + uncorrectable
				if total > 0 {
					berCorrected := float64(corrected) / float64(total)
					berUncorrectable := float64(uncorrectable) / float64(total)
					downstreamChannels[i].BERCorrected = &berCorrected
					downstreamChannels[i].BERUncorrectable = &berUncorrectable
					// not needed for output
					//downstreamChannels[i].CWGood = &good
					//downstreamChannels[i].CWCorrected = &corrected
					//downstreamChannels[i].CWUncorrectable = &uncorrectable
				}
			}
		}
	}

	return nil
}

// fetchUpstreamData fetches additional details for upstream channels
func fetchUptreamData(snmpClient *gosnmp.GoSNMP, upstreamChannels []RFUpChannel) error {
	// Define maps for storing SNMP data
	channelWidths := make(map[int]float64)
	channelPowers := make(map[int]float64)
	channelT3Timeout := make(map[int]uint)
	channelT4Timeout := make(map[int]uint)
	channelRangingAborteds := make(map[int]uint)
	channelRangingStatus := make(map[int]float64)

	// Define SNMP walks for each parameter
	walks := []struct {
		oid       string
		targetMap interface{}
		scale     float64
	}{
		{mib.DocsIfUpChannelWidth, channelWidths, 1e6},    // Convert Hz to MHz
		{mib.DocsIf3CmStatusUsTxPower, channelPowers, 10}, // Scale by 10
		{mib.DocsIf3CmStatusUsT3Timeouts, channelT3Timeout, 1},
		{mib.DocsIf3CmStatusUsT4Timeouts, channelT4Timeout, 1},
		{mib.DocsIf3CmStatusUsRangingAborteds, channelRangingAborteds, 1},
		{mib.DocsIf3CmStatusUsRangingStatus, channelRangingStatus, 1},
	}

	// Perform all SNMP walks
	for _, walk := range walks {
		results, err := snmp.SNMPWalk(snmpClient, walk.oid)
		if err != nil {
			return fmt.Errorf("failed to walk OID %s: %v", walk.oid, err)
		}
		for _, pdu := range results {
			parseSnmpValueToMap(pdu, walk.targetMap, walk.scale)
		}
	}

	// Process the gathered data into upstreamChannels
	for i, channel := range upstreamChannels {
		if channel.Type == "atdma" {
			if width, ok := channelWidths[channel.ID]; ok {
				upstreamChannels[i].Width = &width
			}
			if power, ok := channelPowers[channel.ID]; ok {
				upstreamChannels[i].Power = &power
			}
			if t3timeout, ok := channelT3Timeout[channel.ID]; ok {
				upstreamChannels[i].T3Timeout = &t3timeout
			}
			if t4timeout, ok := channelT4Timeout[channel.ID]; ok {
				upstreamChannels[i].T4Timeout = &t4timeout
			}
			if rangingaborts, ok := channelRangingAborteds[channel.ID]; ok {
				upstreamChannels[i].RangingAborteds = &rangingaborts
			}
			if rangingstatus, ok := channelRangingStatus[channel.ID]; ok {
				upstreamChannels[i].RangingStatus = &rangingstatus
			}
		}
	}

	return nil
}

// parseSnmpValueToMap processes SNMP values into a map with appropriate scaling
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
