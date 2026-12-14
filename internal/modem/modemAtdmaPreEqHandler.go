package modem

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/cmplx"
	"net/http"

	"github.com/gosnmp/gosnmp"
	"github.com/maddyblue/go-dsp/fft"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

type AtdmaChannelData struct {
	ChannelID  int           `json:"channel_id"`
	TxPower    finiteFloat   `json:"tx_power_dbmv"`
	Error      string        `json:"error,omitempty"`
	Analysis   PreEqAnalysis `json:"analysis"`
	TapMetrics *TapMetrics   `json:"tap_metrics"`
}

type TapMetrics struct {
	MTE       float64     `json:"mte"`
	PreMTE    float64     `json:"pre_mte"`
	PostMTE   float64     `json:"post_mte"`
	TTE       float64     `json:"tte"`
	MTC       finiteFloat `json:"mtc_db"`
	PreMTTER  finiteFloat `json:"pre_mtter_db"`
	PostMTTER finiteFloat `json:"post_mtter_db"`
	PPESR     finiteFloat `json:"ppesr_db"`
	PPTSR     finiteFloat `json:"pptsr_db"`
	MRL       finiteFloat `json:"microreflection_level_dbc"`
}

// ModemAtdmaPreEqResponse represents the complete response structure for ATDMA pre-equalization data
type ModemAtdmaPreEqResponse struct {
	ModemID                   string             `json:"modem_id"`              // Modem ID
	AtdmaPreEqMeasurementData []AtdmaChannelData `json:"atdma_pre_eq_data"`     // List of ATDMA channel data
	Unavailable               string             `json:"unavailable,omitempty"` // why the list is empty (no ATDMA upstream channel)
}

func ModemAtdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	logger := logging.Logger().With(slog.String("modem_id", modemID))
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		logger.Error("failed to connect to SNMP", slog.Any("err", err))
		httpjson.Failure(w, 502, "Failed to connect to SNMP", err)
		return
	}
	defer snmpClient.Conn.Close()
	snmpClient.Context = r.Context()

	// Only dedicated ATDMA channels. Legacy tdmaAndAtdma(4) channels
	// require a separate check of the modem's active modulation mode.
	d := discoverChannels(snmpClient, mib.DocsIfUpChannelType, 2, "ATDMA")
	if d.code != http.StatusOK {
		logger.Error("atdma discovery failed", slog.String("reason", d.reason))
		httpjson.Error(w, d.code, d.reason)
		return
	}
	channels := d.ifIndexes

	// Fetch and process data for each ATDMA channel
	collectedData := make([]AtdmaChannelData, 0, len(channels)) // [] when there is no ATDMA channel
	for _, ifIndex := range channels {
		channelLogger := logger.With(slog.Int("ifIndex", ifIndex))
		// One GET for channel ID, Tx power, eq data, frequency, width and pre-EQ enable.
		oids := []string{
			fmt.Sprintf("%s.%d", mib.DocsIfUpChannelId, ifIndex),
			fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsTxPower, ifIndex),
			fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsEqData, ifIndex),
			fmt.Sprintf("%s.%d", mib.DocsIfUpChannelFrequency, ifIndex),
			fmt.Sprintf("%s.%d", mib.DocsIfUpChannelWidth, ifIndex),
			fmt.Sprintf("%s.%d", mib.DocsIfUpChannelPreEqEnable, ifIndex),
		}
		pdus, err := snmp.SNMPBulkGet(snmpClient, oids)
		channelData := atdmaChannelFromGet(pdus, err)
		if channelData.Error != "" {
			channelLogger.Warn(channelData.Error)
		}

		collectedData = append(collectedData, channelData)
	}

	response := ModemAtdmaPreEqResponse{
		ModemID:                   modemID,
		AtdmaPreEqMeasurementData: collectedData,
		Unavailable:               d.reason,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logger.Error("failed to encode atdma pre-eq response", slog.Any("err", err))
		httpjson.Failure(w, 500, "Failed to send response", err)
	}
}

func atdmaChannelFromGet(pdus []gosnmp.SnmpPDU, err error) AtdmaChannelData {
	d := AtdmaChannelData{TxPower: finiteFloat(math.NaN()), Analysis: emptyAnalysis("atdma", 0)}
	if err != nil {
		d.Error = "SNMP request failed"
		return d
	}
	a := &d.Analysis
	if id, ok := pdus[0].Value.(int); ok && id > 0 && id <= 255 {
		d.ChannelID = id
		a.ChannelID = id
	}
	d.TxPower = finiteFloat(snmpNumber(pdus[1]) / 10)
	data, _ := pdus[2].Value.([]byte)
	freq, _ := pdus[3].Value.(int)
	width, _ := pdus[4].Value.(int)
	enabled, _ := pdus[5].Value.(int)
	if freq > 0 {
		a.CenterMHz = finiteFloat(freq) / 1e6
	}
	switch width {
	case 200000, 400000, 800000, 1600000, 3200000, 6400000:
		a.WidthMHz = finiteFloat(width) / 1e6
		a.StartMHz = a.CenterMHz - a.WidthMHz/2
		a.TxPer1p6 = d.TxPower - finiteFloat(10*math.Log10(float64(width)/1.6e6))
	}
	switch {
	case enabled == 2:
		d.Error = "pre-EQ disabled on this channel"
	case enabled != 1:
		d.Error = "pre-EQ state unknown"
	case math.IsNaN(float64(a.WidthMHz)):
		d.Error = "unknown or unsupported channel width"
	default:
		taps, main, err := parseAtdmaPreEqData(data)
		if err != nil {
			d.Error = err.Error()
			return d
		}
		d.TapMetrics = analyseTaps(a, taps, main, float64(width)*0.8)
	}
	return d
}

const atdmaFFTLen = 64

// DocsEqualizerData has a one-based main tap. Only forward, T-spaced taps
// fit the symbol-rate axis and timing used below.
func parseAtdmaPreEqData(data []byte) ([]complex128, int, error) {
	if len(data) < 4 {
		return nil, 0, fmt.Errorf("missing equalizer header")
	}
	main, n := int(data[0])-1, int(data[2])
	if data[1] != 1 || data[3] != 0 || main < 0 || main >= n || n > atdmaFFTLen || len(data) != 4+4*n {
		return nil, 0, fmt.Errorf("unsupported or incomplete equalizer layout (header %x, %d bytes)", data[:4], len(data))
	}
	data = data[4:]
	// Three-nibble modems zero-fill the upper nibble of every component.
	// An all-positive 16-bit sequence below 4096 can be ambiguous.
	short := true
	for i := 0; i < len(data); i += 2 {
		if data[i]&0xf0 != 0 {
			short = false
			break
		}
	}
	decode := func(b []byte) float64 {
		v := binary.BigEndian.Uint16(b)
		if short && v&0x800 != 0 {
			return float64(v) - 4096
		}
		return float64(int16(v)) // #nosec G115 -- signed two's complement
	}
	taps := make([]complex128, n)
	for i := range taps {
		taps[i] = complex(decode(data[4*i:]), decode(data[4*i+2:]))
	}
	if taps[main] == 0 {
		return nil, 0, fmt.Errorf("zero main tap")
	}
	return taps, main, nil
}

func analyseTaps(a *PreEqAnalysis, taps []complex128, main int, rate float64) *TapMetrics {
	pre, post := a.impulse(taps, main, 1e9/rate)
	m := energy(taps[main])
	total := pre + m + post
	metrics := &TapMetrics{MTE: m, PreMTE: pre, PostMTE: post, TTE: total,
		MTC: ratio(total, m), PreMTTER: ratio(pre, total), PostMTTER: ratio(post, total),
		PPESR: ratio(pre, post), PPTSR: finiteFloat(math.NaN()), MRL: finiteFloat(math.NaN())}
	if main > 0 && main+1 < len(taps) {
		metrics.PPTSR = ratio(energy(taps[main-1]), energy(taps[main+1]))
	}

	padded := make([]complex128, atdmaFFTLen)
	copy(padded, taps)
	h := fft.FFT(padded)
	lo, hi := math.Inf(1), 0.0
	for _, z := range h {
		mag := cmplx.Abs(z)
		lo, hi = math.Min(lo, mag), math.Max(hi, mag)
	}
	h = append(h[atdmaFFTLen/2:], h[:atdmaFFTLen/2]...)
	if lo > 0 && hi-lo > 1e-12*hi { // ignore floating-point noise on a flat response
		metrics.MRL = finiteFloat(20 * math.Log10((hi-lo)/(hi+lo)))
	}
	// Parseval: mean FFT power equals total tap energy. The tap scale
	// cancels out when referencing the response to channel power.
	center := float64(a.CenterMHz)
	if math.IsNaN(center) {
		center = 0
	}
	a.response(h, center-rate/2e6, rate/atdmaFFTLen/1e6, float64(a.TxPer1p6)-10*math.Log10(total))
	a.Amplitude.MeanDB = finiteFloat(math.NaN())
	if math.IsNaN(float64(a.CenterMHz)) {
		// The fit is translation invariant, but absolute frequencies are unknown.
		a.FreqMHz = nil
		a.Level = nil
		a.ICFR = nil
		a.Amplitude.RippleDB = nil
		a.GroupDelay.FreqMHz = nil
		a.GroupDelay.Ns = nil
		a.GroupDelay.RippleNs = nil
	}
	return metrics
}
