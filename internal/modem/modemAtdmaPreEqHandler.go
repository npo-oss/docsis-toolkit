package modem

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/cmplx"
	"net/http"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/maddyblue/go-dsp/fft"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// TapData holds parsed tap values for each tap in the pre-equalization data
type TapData struct {
	TapIndex int `json:"tap_index"` // Index of the tap
	ValueR   int `json:"value_r"`   // Real part of the tap coefficient
	ValueI   int `json:"value_i"`   // Imaginary part of the tap coefficient
}

// AtdmaChannelData holds collected data for each ATDMA channel
type AtdmaChannelData struct {
	ChannelID         int                `json:"channel_id"`          // ID of the ATDMA channel
	TxPower           float64            `json:"tx_power_dBmV"`       // Transmit power in dBmV
	Frequency         int                `json:"frequency_hz"`        // Channel frequency in Hz
	Width             int                `json:"width_hz"`            // Channel width in Hz
	PreEqMeasurements []TapProcessedData `json:"pre_eq_measurements"` // Processed pre-equalization measurements
}

// ModemAtdmaPreEqResponse represents the complete response structure for ATDMA pre-equalization data
type ModemAtdmaPreEqResponse struct {
	ModemID                   string             `json:"modem_id"`       // Modem ID
	AtdmaPreEqMeasurementData []AtdmaChannelData `json:"AtdmaPreEqData"` // List of ATDMA channel data
}

// PreEqHeader carries the first 4 bytes of the equalizer structure (CM-GL-PNMP-V03 §6.2).
// Header layout: MainT (1-based main tap), T/Symb, #Taps, Rsvd.
type PreEqHeader struct {
	MainTapPos int // MainT, 1-based index of the main tap (typical = 8; not guaranteed) (§6.3.1 note)
	TapPerSym  int // T/Symb (usually 1 for T-spaced)
	NumTaps    int // #Taps
	Rsvd       int // Reserved
}

// FFTValues holds the frequency and corresponding amplitude data from the FFT
type FFTValues struct {
	Frequencies float64 `json:"freq_in_MHz"` // Frequency in MHz
	FFTAbsDB    float64 `json:"amplitude"`   // Amplitude in dB
	FFTPhase    float64 `json:"phase"`       // Phase in radians
}

// TDR represents a detected echo in the tap response
type TDR struct {
	EchoTapId         int     `json:"echo_tap_id"`     // Tap index of the detected echo. Indices start at zero!
	TapDistanceToMain float64 `json:"distance_taps"`   // Refined position using polynomial approximation
	TapDistanceInM    float64 `json:"distance_m"`      // rough Length of echo
	RefinedAmplitude  float64 `json:"amplitude_in_db"` // Amplitude of the echo
}

// TapProcessedData holds processed tap data including metrics and frequency response
type TapProcessedData struct {
	AbsDB     []float64   `json:"tap_abs_db"`                // Tap-domain magnitude (dB), normalized to 0 dB peak (for plotting)
	FFTValues []FFTValues `json:"fft_values"`                // Frequency response derived from taps (see §6.4)
	TDR       []TDR       `json:"tdr"`                       // Echo list from tap-domain analysis (TDR-like)
	MTE       float64     `json:"mte"`                       // Main Tap Energy (R^2+I^2 of main tap) (§6.3.1)
	MTNA      float64     `json:"mtna"`                      // Nominal main-tap amplitude (device nominal, e.g., 2047/1023/511) (§6.3.2)
	MTNE      float64     `json:"mtne"`                      // Nominal main-tap energy = MTNA^2 (§6.3.2)
	PreMTE    float64     `json:"pre_mte"`                   // Pre-Main Tap Energy (§6.3.3)
	PostMTE   float64     `json:"post_mte"`                  // Post-Main Tap Energy (§6.3.4)
	TTE       float64     `json:"tte"`                       // Total Tap Energy = Pre+Main+Post (§6.3.5)
	MTC       float64     `json:"mtc_db"`                    // Main Tap Compression (dB) (§6.3.6)
	MRL       float64     `json:"microreflection_level_dbc"` // Micro-reflection level (dBc), via ripple→VSWR→|Γ| (Appendix IV)
	MTR       float64     `json:"mtr_db"`                    // Main Tap Ratio (dB) (§6.3.7)
	NMTER     float64     `json:"nmter_db"`                  // Non-Main-Tap to Total Energy Ratio (dB) (§6.3.8)
	PreMTTER  float64     `json:"pre_mtter_db"`              // Pre-Main-Tap to Total Energy Ratio (dB) (§6.3.9)
	PostMTTER float64     `json:"post_mtter_db"`             // Post-Main-Tap to Total Energy Ratio (dB) (§6.3.10)
	PPESR     float64     `json:"ppesr_db"`                  // Pre-Post Energy Symmetry Ratio (dB) (§6.3.11)
	PPTSR     float64     `json:"pptsr_db"`                  // Pre-Post Tap Symmetry Ratio using main±1 taps (dB) (§6.3.11)
	// Amplitude slope and ripple (after detrend) CM-GL-PNM-HFC-V01 §6.2.5.3.3 & §6.2.5.3.6
	AmpSlope_dB_per_MHz float64 `json:"amp_slope_db_per_mhz"` // linear least-squares slope of FR amplitude vs freq
	AmpRipplePP_dB      float64 `json:"amp_ripple_pp_db"`     // peak-to-peak ripple after slope removal
	AmpRippleRMS_dB     float64 `json:"amp_ripple_rms_db"`    // RMS ripple after slope removal
	// Group delay stats from FR phase CM-GL-PNM-HFC-V01 §6.2.5.3.4–.5 (ripple) & §6.2.5.3.7–.8 (slope/mean)
	GDMean_ns               float64   `json:"gd_mean_ns"`              // mean(τ) in ns
	GDSlope_ns_per_MHz      float64   `json:"gd_slope_ns_per_mhz"`     // least-squares slope of τ vs freq
	GDRipplePP_ns           float64   `json:"gd_ripple_pp_ns"`         // peak-to-peak ripple after slope removal
	GDRippleRMS_ns          float64   `json:"gd_ripple_rms_ns"`        // RMS ripple after slope removal
	RippleFreqMHz           []float64 `json:"ripple_freq_mhz"`         // x-axis for both plots
	AmpRippleDetrended_dB   []float64 `json:"amp_ripple_detrended_db"` // y (after removing a·x+b)
	GDRippleDetrended_ns    []float64 `json:"gd_ripple_detrended_ns"`  // y (after removing a·x+b)
	GDExpectedMain_ns       float64   `json:"gd_expected_main_ns"`     // (MainTapPos-1)/symbolRate (debug/QA)
	GDIntercept_ns_for_plot float64   `json:"-"`                       // internal (not serialized)

}

// ModemAtdmaPreEqHandler handles requests to retrieve ATDMA pre-equalization data
func ModemAtdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Initialize SNMP client
	logger := logging.Logger().With(slog.String("modem_id", modemID))
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		logger.Error("failed to connect to SNMP", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Perform SNMP walk to identify ATDMA channels using SNMPWalk function
	results, err := snmp.SNMPWalk(snmpClient, mib.DocsIfUpChannelType)
	if err != nil {
		logger.Error("snmp walk failed", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("Error during SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	var channels []int
	for _, pdu := range results {
		if value, ok := pdu.Value.(int); ok && value == 2 {
			// Extract the channel ID from the OID
			parts := strings.Split(pdu.Name, ".")
			chId, err := strconv.Atoi(parts[len(parts)-1])
			if err == nil {
				channels = append(channels, chId)
			}
		}
	}

	// Check if no channels were found
	if len(channels) == 0 {
		logger.Warn("no atdma channels found")
		http.Error(w, "No ATDMA channels found", http.StatusInternalServerError)
		return
	}

	// Fetch and process data for each ATDMA channel
	var collectedData []AtdmaChannelData
	for _, chId := range channels {
		channelLogger := logger.With(slog.Int("channel", chId))
		// Define the SNMP GET configuration for the current channel
		snmpConfig := []struct {
			oid     string
			value   interface{}
			asnType gosnmp.Asn1BER
		}{
			{fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsTxPower, chId), nil, gosnmp.Integer},    // Transmit power
			{fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsEqData, chId), nil, gosnmp.OctetString}, // Equalization data
			{fmt.Sprintf("%s.%d", mib.DocsIfUpChannelFrequency, chId), nil, gosnmp.Integer},    // Channel frequency
			{fmt.Sprintf("%s.%d", mib.DocsIfUpChannelWidth, chId), nil, gosnmp.Integer},        // Channel width
		}

		// Initialize AtdmaChannelData for this channel
		channelData := AtdmaChannelData{ChannelID: chId}
		var channelWidth, channelFrequency int
		var txPower float64
		var eqData []byte

		// Iterate over the SNMP config to perform SNMP GET requests
		for _, config := range snmpConfig {
			result, err := snmp.SNMPGet(snmpClient, config.oid)
			if err != nil {
				channelLogger.Error("failed to fetch snmp data", slog.String("oid", config.oid), slog.Any("err", err))
				continue
			}

			// Handle the SNMP response based on the OID. Missing instances come back as nil;
			// the checked assertions below leave the zero value instead of panicking.
			switch config.oid {
			case fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsTxPower, chId):
				// Convert the transmit power value to dBmV and store it
				raw, _ := result.Variables[0].Value.(int)
				txPower = float64(raw) / 10
				channelData.TxPower = txPower
			case fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsEqData, chId):
				// Store the equalization data as a byte slice
				eqData, _ = result.Variables[0].Value.([]byte)
			case fmt.Sprintf("%s.%d", mib.DocsIfUpChannelFrequency, chId):
				// Store the channel frequency in Hz
				channelFrequency, _ = result.Variables[0].Value.(int)
				channelData.Frequency = channelFrequency
			case fmt.Sprintf("%s.%d", mib.DocsIfUpChannelWidth, chId):
				// Store the channel width in Hz
				channelWidth, _ = result.Variables[0].Value.(int)
				channelData.Width = channelWidth
			}
		}

		// Process the equalization data if it's available
		if len(eqData) > 0 {
			preEqHeader, tapValues, parseErr := parseAtdmaPreEqData(eqData)
			if parseErr == nil {
				// Process the tap values and store the results
				channelData.PreEqMeasurements = append(
					channelData.PreEqMeasurements,
					processTapData(tapValues, preEqHeader, channelWidth, txPower, channelFrequency),
				)
			} else {
				channelLogger.Error("failed to parse eq data", slog.Any("err", parseErr))
			}
		}

		collectedData = append(collectedData, channelData)
	}

	// Construct and send the response as JSON
	response := ModemAtdmaPreEqResponse{
		ModemID:                   modemID,
		AtdmaPreEqMeasurementData: collectedData,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		logger.Error("failed to encode atdma pre-eq response", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}

// parseAtdmaPreEqData parses the CM equalization data into header + taps.
// Header layout (first 4 bytes): MainT, T/Symb, #Taps, Rsvd (§6.2). Coeffs follow as (F1r,F1i), (F2r,F2i), …
// Encoding is auto-detected per burst: supports both 4-nibble (16-bit) and 3-nibble (12-bit) interpretations (§§6.2.1–6.2.3).
func parseAtdmaPreEqData(byteData []byte) (PreEqHeader, []TapData, error) {
	if len(byteData) < 4 {
		return PreEqHeader{}, nil, fmt.Errorf("byteData too short to contain header")
	}
	header := PreEqHeader{
		MainTapPos: int(byteData[0]),
		TapPerSym:  int(byteData[1]),
		NumTaps:    int(byteData[2]),
		Rsvd:       int(byteData[3]),
	}
	if header.NumTaps <= 0 {
		return header, nil, fmt.Errorf("invalid #Taps=%d", header.NumTaps)
	}
	need := 4 + header.NumTaps*4
	if len(byteData) < need {
		return header, nil, fmt.Errorf("byteData too short: have=%d need>=%d", len(byteData), need)
	}

	use12 := detectCoeffEncoding(byteData, header.NumTaps)

	taps := make([]TapData, 0, header.NumTaps)
	for i := 0; i < header.NumTaps; i++ {
		o := 4 + i*4
		r := int(byteData[o])<<8 | int(byteData[o+1])    // big-endian real
		mi := int(byteData[o+2])<<8 | int(byteData[o+3]) // big-endian imag

		var R, I int
		if use12 {
			R = decodeCoeff12(r) // 12-bit path (§6.2.2–§6.2.3)
			I = decodeCoeff12(mi)
		} else {
			R = decodeCoeff16(r) // 16-bit path (§6.2.1)
			I = decodeCoeff16(mi)
		}

		taps = append(taps, TapData{
			TapIndex: i + 1,
			ValueR:   R,
			ValueI:   I,
		})
	}
	return header, taps, nil
}

// decodeCoeff12 implements the 12-bit path (mask top nibble, 2's complement over 12 bits) (§6.2.2–§6.2.3).
func decodeCoeff12(value int) int {
	v := value & 0x0FFF // keep 12 bits
	if v&0x0800 != 0 {  // 12-bit sign bit
		return v - 0x1000
	}
	return v
}

// decodeCoeff16 implements the 16-bit path (full 4 nibbles, 2's complement) (§6.2.1).
func decodeCoeff16(value int) int {
	v := value & 0xFFFF
	if v&0x8000 != 0 {
		return v - 0x10000
	}
	return v
}

// detectCoeffEncoding inspects the MSB high-nibble distribution to choose 12-bit vs 16-bit (§§6.2.1–6.2.3).
// Heuristic: if the MSB's high nibble is 0x0 for a large majority and 0xF is rare, use 12-bit; else use 16-bit.
func detectCoeffEncoding(byteData []byte, numTaps int) (use12bit bool) {
	const start = 4
	total := 0
	zeros := 0
	ffs := 0
	for i := 0; i < numTaps; i++ {
		o := start + i*4
		for _, msb := range []byte{byteData[o], byteData[o+2]} { // real MSB, imag MSB
			hi := (msb >> 4) & 0x0F
			if hi == 0x0 {
				zeros++
			}
			if hi == 0xF {
				ffs++
			}
			total++
		}
	}
	if total == 0 {
		return false
	}
	zr := float64(zeros) / float64(total)
	fr := float64(ffs) / float64(total)
	// If ≥80% have 0x0 high-nibble and <15% have 0xF, assume 12-bit; else 16-bit.
	return zr >= 0.80 && fr <= 0.15
}

// processTapData computes pre/post energies and key ratios per §6.3, builds FR via FFT (§6.4), and estimates MRL (Appendix IV).
// Inputs:
//   - tapValues: decoded coefficients (R/I) as TapData.
//   - header: PreEqHeader with MainT (1-based), T/Symb, #Taps (§6.2).
//   - channelWidth/channelFrequency: required for FR placement (§6.4.1; coeffs + center freq + RF BW).
//   - txPower: added to FR for multi-channel overlay visualization only; ratio metrics remain relative.
func processTapData(tapValues []TapData, header PreEqHeader, channelWidth int, txPower float64, channelFrequency int) TapProcessedData {
	n := 64 // FFT length (zero-padded) for smoother FR visualization; transform is of the tap impulse response.

	binCount := len(tapValues)
	mainIdx := header.MainTapPos - 1 // 0-based

	channelWidthFloat := float64(channelWidth)
	channelFrequencyFloat := float64(channelFrequency)
	nFloat := float64(n)
	halfChannelWidth := channelWidthFloat / 2
	deltaFrequency := channelWidthFloat / nFloat

	abs := make([]float64, 0, binCount)
	compl := make([]complex128, 0, n)
	absDB := make([]float64, 0, binCount)
	var fftValues []FFTValues

	// Energy partitions (§§6.3.3–6.3.5)
	var preMTE, postMTE, mte float64

	for i, tap := range tapValues {
		TE := tapEnergy(tap) // R^2 + I^2

		if i < mainIdx {
			preMTE += TE // §6.3.3
		} else if i == mainIdx {
			mte = TE // §6.3.1
		} else {
			postMTE += TE // §6.3.4
		}

		abs = append(abs, math.Sqrt(TE))
		compl = append(compl, complex(float64(tap.ValueR), float64(tap.ValueI)))
	}

	// Normalize tap-domain magnitude for plotting (not a spec metric).
	absMax := abs[0]
	for _, v := range abs {
		if v > absMax {
			absMax = v
		}
	}
	const eps = 1e-12
	if absMax < eps {
		absMax = eps
	}
	for _, v := range abs {
		db := 20 * math.Log10((v+eps)/absMax)
		absDB = append(absDB, db)
	}

	// Frequency response via FFT (§6.4). Absolute calibration is separate; this is a relative FR.
	if pad := n - binCount; pad > 0 {
		compl = append(compl, make([]complex128, pad)...)
	}

	fftResult := fft.FFT(compl)
	fftResult = rollComplex128(fftResult, n/2) // center zero-frequency for display

	// Relative FR referenced to mean magnitude; +TxPower is for visualization across channels only.
	fftPowerMean := meanFFT(fftResult)
	for k := 0; k < n; k++ {
		frequency := ((float64(k)/nFloat*channelWidthFloat + 0.5*deltaFrequency) + (channelFrequencyFloat - halfChannelWidth)) / 1e6
		fftDBValue := roundFloat((20*math.Log10(cmplx.Abs(fftResult[k])/(fftPowerMean+eps)) + txPower), 4)
		fftPhase := roundFloat(cmplx.Phase(fftResult[k]), 4)
		fftValues = append(fftValues, FFTValues{
			Frequencies: frequency,
			FFTAbsDB:    fftDBValue,
			FFTPhase:    fftPhase,
		})
	}

	// Totals & ratios (§6.3.5–6.3.10)
	tte := preMTE + mte + postMTE                            // §6.3.5
	mtr := 10 * math.Log10(mte/(preMTE+postMTE+eps))         // §6.3.7
	nmter := 10 * math.Log10((preMTE+postMTE+eps)/(tte+eps)) // §6.3.8
	preMTTER := 10 * math.Log10(preMTE/(tte+eps))            // §6.3.9
	postMTTER := 10 * math.Log10(postMTE/(tte+eps))          // §6.3.10
	mtc := 10 * math.Log10((tte+eps)/(mte+eps))              // §6.3.6

	// MTNA/MTNE (§6.3.2): nominal amplitude bucket {2047, 1023, 511}; MTNE = MTNA^2.
	mtna, mtne := inferMTNA(tapValues)

	// MRL from amplitude ripple via VSWR→|Γ| (Appendix IV). Returns dBc.
	maxPeak, minPeak := findPeaksFFT(fftResult)
	mrl := calculateMRL(maxPeak, minPeak)

	// Group delay indicators (§6.3.11)
	ppesrVal := ppesr(preMTE, postMTE)
	pptsrVal := pptsrAdjacent(tapValues, mainIdx) // uses mainMinusOne / mainPlusOne

	// ---------- Amplitude slope/ripple (detrend on RF MHz axis) ----------
	freqMHz := make([]float64, 0, len(fftValues))
	ampdB := make([]float64, 0, len(fftValues))
	phase := make([]float64, 0, len(fftValues))
	for _, v := range fftValues {
		freqMHz = append(freqMHz, v.Frequencies)
		ampdB = append(ampdB, v.FFTAbsDB)
		phase = append(phase, v.FFTPhase)
	}
	aAmp, bAmp := linearFit(freqMHz, ampdB)
	ampRes := make([]float64, len(freqMHz))
	var ampMin, ampMax, ampSum2 float64 = math.Inf(1), math.Inf(-1), 0
	for i := range freqMHz {
		r := ampdB[i] - (aAmp*freqMHz[i] + bAmp)
		ampRes[i] = r
		if r < ampMin {
			ampMin = r
		}
		if r > ampMax {
			ampMax = r
		}
		ampSum2 += r * r
	}
	ampPP := ampMax - ampMin
	ampRMS := math.Sqrt(ampSum2 / float64(len(ampRes)))

	// ---------- Group delay from unwrapped phase ----------
	unw := unwrapPhase(phase)

	// Use symbol-rate axis for derivative scale (fs = ATDMA symbol rate)
	fs := symbolRateFromWidthHz(channelWidth) // Hz
	// digital frequency (Hz) aligned with roll ([-fs/2, +fs/2))
	fHz := make([]float64, len(freqMHz))
	for k := range fHz {
		fHz[k] = (float64(k)/nFloat - 0.5) * fs
	}
	dph_df := deriv(fHz, unw)

	tau_ns := make([]float64, len(dph_df))
	const twoPi = 2 * math.Pi
	for i := range dph_df {
		tau_ns[i] = -(1.0 / twoPi) * dph_df[i] * 1e9
	}

	// detrend τ on the **symbol-rate** MHz axis for correct ns/MHz units
	fMHzDigital := make([]float64, len(fHz))
	for i := range fHz {
		fMHzDigital[i] = fHz[i] / 1e6
	}
	aGD, bGD := linearFit(fMHzDigital, tau_ns)
	gdRes := make([]float64, len(tau_ns))
	var gdMin, gdMax, gdSum2, gdSum float64 = math.Inf(1), math.Inf(-1), 0, 0
	for i := range tau_ns {
		r := tau_ns[i] - (aGD*fMHzDigital[i] + bGD)
		gdRes[i] = r
		if r < gdMin {
			gdMin = r
		}
		if r > gdMax {
			gdMax = r
		}
		gdSum2 += r * r
		gdSum += tau_ns[i]
	}
	gdPP := gdMax - gdMin
	gdRMS := math.Sqrt(gdSum2 / float64(len(gdRes)))
	gdMean := gdSum / float64(len(tau_ns))

	// expected GD from main tap (debug/QA)
	gdExpected := (float64(header.MainTapPos-1) / fs) * 1e9
	// Echo/TDR view. Search start at tap 10 is a product choice; distance uses assumed NVP.
	echos := FindEchos(absDB, mainIdx, channelWidthFloat)

	return TapProcessedData{
		AbsDB:     absDB,
		FFTValues: fftValues,
		TDR:       echos,

		MTE:       mte,       // §6.3.1
		MTNA:      mtna,      // §6.3.2
		MTNE:      mtne,      // §6.3.2
		PreMTE:    preMTE,    // §6.3.3
		PostMTE:   postMTE,   // §6.3.4
		TTE:       tte,       // §6.3.5
		MTC:       mtc,       // §6.3.6
		MTR:       mtr,       // §6.3.7
		NMTER:     nmter,     // §6.3.8
		PreMTTER:  preMTTER,  // §6.3.9
		PostMTTER: postMTTER, // §6.3.10
		PPESR:     ppesrVal,  // §6.3.11
		PPTSR:     pptsrVal,  // §6.3.11
		MRL:       mrl,       // Appendix IV

		AmpSlope_dB_per_MHz: aAmp,
		AmpRipplePP_dB:      ampPP,
		AmpRippleRMS_dB:     ampRMS,

		GDMean_ns:          gdMean,
		GDSlope_ns_per_MHz: aGD,
		GDRipplePP_ns:      gdPP,
		GDRippleRMS_ns:     gdRMS,

		// Detrended series for charts (x on RF MHz to match UI)
		RippleFreqMHz:         freqMHz,
		AmpRippleDetrended_dB: ampRes,
		GDRippleDetrended_ns:  gdRes,

		GDExpectedMain_ns: gdExpected,
	}
}

// tapEnergy returns R^2 + I^2 (squared magnitude) for a tap; used by §6.3 metrics.
func tapEnergy(t TapData) float64 {
	return float64(t.ValueR*t.ValueR + t.ValueI*t.ValueI)
}

// inferMTNA (and MTNE) scans all taps to determine the nominal amplitude bucket (2047/1023/511) (§6.3.2).
func inferMTNA(all []TapData) (float64, float64) {
	maxAbs := 0
	for _, t := range all {
		if a := int(math.Abs(float64(t.ValueR))); a > maxAbs {
			maxAbs = a
		}
		if a := int(math.Abs(float64(t.ValueI))); a > maxAbs {
			maxAbs = a
		}
	}
	var mtna float64
	switch {
	case maxAbs > 1023:
		mtna = 2047
	case maxAbs > 511:
		mtna = 1023
	default:
		mtna = 511
	}
	return mtna, mtna * mtna
}

// PPESR (Pre-Post Energy Symmetry Ratio), in dB (§6.3.11).
func ppesr(preMTE, postMTE float64) float64 {
	if preMTE <= 0 || postMTE <= 0 {
		return math.NaN()
	}
	return 10 * math.Log10(postMTE/preMTE)
}

// PPTSR (Pre-Post Tap Symmetry Ratio) using taps adjacent to main (main−1 and main+1), in dB (§6.3.11).
func pptsrAdjacent(taps []TapData, mainIdx int) float64 {
	mainMinusOne := mainIdx - 1
	mainPlusOne := mainIdx + 1
	if mainMinusOne < 0 || mainPlusOne >= len(taps) {
		return math.NaN()
	}
	e7 := tapEnergy(taps[mainMinusOne])
	e9 := tapEnergy(taps[mainPlusOne])
	if e7 <= 0 || e9 <= 0 {
		return math.NaN()
	}
	return 10 * math.Log10(e9/e7)
}

// calculateMRL estimates micro-reflection level (dBc) from peak-to-valley *amplitude* ripple (Appendix IV).
// Steps: VSWR = 10^(ΔdB/20); |Γ| = (VSWR−1)/(VSWR+1); MRL(dBc) = 20·log10(|Γ|) = 10·log10(|Γ|^2).
func calculateMRL(maxPeak, minPeak float64) float64 {
	vswr := math.Pow(10, (maxPeak-minPeak)/20.0) // amplitude ripple → linear
	gamma := (vswr - 1.0) / (vswr + 1.0)
	if gamma <= 0 {
		return math.NaN()
	}
	return 20 * math.Log10(gamma) // dBc
}

// meanFFT returns the mean magnitude of the FFT bins (used for relative FR normalization).
func meanFFT(slice []complex128) float64 {
	var sum float64
	for _, value := range slice {
		sum += cmplx.Abs(value)
	}
	return sum / float64(len(slice))
}

// rollComplex128 shifts the elements in a complex128 slice by a specified number of positions
func rollComplex128(slice []complex128, shift int) []complex128 {
	n := len(slice)
	shift = ((shift % n) + n) % n // Ensure shift is within bounds
	return append(slice[shift:], slice[:shift]...)
}

// roundFloat rounds a float64 to the specified number of decimal places
func roundFloat(val float64, precision uint) float64 {
	ratio := math.Pow(10, float64(precision))
	return math.Round(val*ratio) / ratio
}

// Helper to find max and min peaks from FFT results
func findPeaksFFT(fftResult []complex128) (float64, float64) {
	var maxPeak, minPeak float64
	for _, v := range fftResult {
		mag := 20 * math.Log10(cmplx.Abs(v))
		if mag > maxPeak {
			maxPeak = mag
		}
		if mag < minPeak || minPeak == 0 {
			minPeak = mag
		}
	}
	return maxPeak, minPeak
}

// Map DOCSIS ATDMA width → symbol rate (Hz)
func symbolRateFromWidthHz(width int) float64 {
	switch width {
	case 6400000:
		return 5.12e6
	case 3200000:
		return 2.56e6
	case 1600000:
		return 1.28e6
	default:
		return 0.8 * float64(width)
	}
}

// FindEchos analyzes the normalized tap-domain magnitude (dB) to identify echoes/reflections.
// ATDMA symbol rate is inferred from RF bandwidth: 6.4/3.2/1.6 MHz → 5.12/2.56/1.28 Msym/s.
// Search starts at tap 10 by design (short in-home echoes are de-emphasized; NVP varies by cable).
func FindEchos(tapValues []float64, mainTapId int, channelWidthFloat float64) []TDR {
	var echos []TDR
	var symrate float64
	switch {
	case channelWidthFloat == 6400000.0:
		symrate = 5.12
	case channelWidthFloat == 3200000.0:
		symrate = 2.56
	case channelWidthFloat == 1600000.0:
		symrate = 1.28
	}

	// Local maxima scan from tap 10 (index 9). Parabolic interpolation refines sub-tap timing.
	for i := 9; i < len(tapValues)-1; i++ {
		if tapValues[i] > tapValues[i-1] && tapValues[i] > tapValues[i+1] {
			refinedIndex, amplitude := refineEchoPosition(i, tapValues[i-1], tapValues[i], tapValues[i+1])
			distanceToMainTap := refinedIndex - float64(mainTapId) // taps
			// One-way distance estimate with assumed NVP ≈ 0.83·c; symbol period = 1/symrate (µs).
			distanceInM := (299792458.0 * 0.83 / symrate / 1e6 / 2.0) * distanceToMainTap

			echos = append(echos, TDR{
				EchoTapId:         i,
				TapDistanceToMain: distanceToMainTap,
				TapDistanceInM:    distanceInM,
				RefinedAmplitude:  amplitude,
			})
		}
	}

	return echos
}

// refineEchoPosition refines the echo position using polynomial approximation (inverse parabola)
func refineEchoPosition(index int, left, center, right float64) (float64, float64) {
	// Fit a parabola: y = ax^2 + bx + c
	// Vertex formula for x: x_vertex = -b / (2a)
	a := (left + right - 2*center) / 2.0
	b := (right - left) / 2.0

	if a == 0 {
		// Avoid division by zero; fallback to original index
		return float64(index), center
	}

	// Calculate the refined position and amplitude at the vertex
	refinedIndex := float64(index) - b/(2*a)
	amplitude := center - (b*b)/(4*a)

	return refinedIndex, amplitude
}

// deriv: central-difference derivative dy/dx, same length as input (endpoints via forward/backward diff).
func deriv(x, y []float64) []float64 {
	n := len(x)
	if n != len(y) || n < 2 {
		return nil
	}
	d := make([]float64, n)
	d[0] = (y[1] - y[0]) / (x[1] - x[0])
	for i := 1; i < n-1; i++ {
		d[i] = (y[i+1] - y[i-1]) / (x[i+1] - x[i-1])
	}
	d[n-1] = (y[n-1] - y[n-2]) / (x[n-1] - x[n-2])
	return d
}

// detrend: y - (a*x + b); ripple metrics on residuals. CM-GL-PNM-HFC-V01 §6.2.5.3.3–.5
func detrendAndRipple(x, y []float64) (slope, pp, rms float64) {
	a, b := linearFit(x, y) // slope a (units: dB/MHz or ns/MHz)
	if len(x) == 0 || len(x) != len(y) {
		return math.NaN(), math.NaN(), math.NaN()
	}
	minv, maxv := math.Inf(1), math.Inf(-1)
	var sum2 float64
	for i := range x {
		r := y[i] - (a*x[i] + b)
		if r < minv {
			minv = r
		}
		if r > maxv {
			maxv = r
		}
		sum2 += r * r
	}
	pp = maxv - minv
	rms = math.Sqrt(sum2 / float64(len(x)))
	return a, pp, rms
}
