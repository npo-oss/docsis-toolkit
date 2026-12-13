package modem

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/cmplx"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/maddyblue/go-dsp/fft"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

type OfdmaPreEqData struct {
	ChannelID    int                         `json:"channel_id"`
	CM_MAC       string                      `json:"cm_mac"`
	CMTS_MAC     string                      `json:"cmts_mac"`
	FrequencyMHz float64                     `json:"firstScFrequency_mhz"`
	FirstSC      int                         `json:"first_sc"`
	Spacing      int                         `json:"spacing"`
	LengthOfEqu  int                         `json:"length_of_equ"`
	Measurements []OfdmaPreEqMeasurementData `json:"measurements"`
	// Optional channel metadata and derived analytics
	CPSamples    int       `json:"cp_samples,omitempty"`
	ZeroFreqHz   int       `json:"zero_freq_hz,omitempty"`
	ImpulseAbsDB []float64 `json:"impulse_abs_db,omitempty"`
	ImpulseLog10 []float64 `json:"impulse_log10,omitempty"`
	ImpulseI     []float64 `json:"impulse_i,omitempty"`
	ImpulseQ     []float64 `json:"impulse_q,omitempty"`
	GroupDelayUs []float64 `json:"group_delay_us,omitempty"`
	DtNs         float64   `json:"dt_ns,omitempty"`
	MTE          float64   `json:"mte,omitempty"`
	TTE          float64   `json:"tte,omitempty"`
	MTR          float64   `json:"mtr_db,omitempty"`
	NMTER        float64   `json:"nmter_db,omitempty"`
	FDI          []float64 `json:"fd_i,omitempty"`
	FDQ          []float64 `json:"fd_q,omitempty"`
	TDR          []TDR     `json:"tdr,omitempty"`
	// internal: raw FD complex for processing only (not exported)
	fdReal []float64 `json:"-"`
	fdImag []float64 `json:"-"`
}

type OfdmaPreEqMeasurementData struct {
	SubcarrierIndex int     `json:"i"`
	AmplitudeDBmV   float64 `json:"a"`
	Phase           float64 `json:"p"`
	PhaseRaw        float64 `json:"p_raw"`
	Frequency       float64 `json:"f"` // Frequency in kHz for each SubcarrierIndex
}

type ModemOfdmaPreEqResponse struct {
	ModemID                   string           `json:"modem_id"`
	OfdmaPreEqMeasurementData []OfdmaPreEqData `json:"OfdmaPreEqData"`
}

// ModemOfdmaPreEqHandler handles requests to retrieve OFDMA Pre-Equalization data
func ModemOfdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	release, ok := acquirePnmCapture(modemID)
	if !ok {
		http.Error(w, errPnmCaptureBusy.Error(), http.StatusServiceUnavailable)
		return
	}
	defer release()

	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPWriteClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Check PNM status
	statusResponse, err := snmpClient.Get([]string{mib.DocsPnmCmCtlStatus})
	if err != nil || len(statusResponse.Variables) == 0 {
		http.Error(w, "Failed to check PNM status", http.StatusInternalServerError)
		return
	}

	// Check if the modem is ready (status should be 2)
	// A modem without PNM support answers noSuchObject (nil), so check the type instead of panicking.
	if v, ok := statusResponse.Variables[0].Value.(int); !ok || v != 2 {
		http.Error(w, fmt.Sprintf("PNM not supported or not ready (docsPnmCmCtlStatus=%v)", statusResponse.Variables[0].Value), http.StatusInternalServerError)
		return
	}

	// Perform SNMP walk to get OFDMA channel IDs that are enabled
	var ofdmaChannelIDs []int
	walkFunc := func(pdu gosnmp.SnmpPDU) error {
		if value, ok := pdu.Value.(int); ok && value == 1 {
			// Extract the channel ID from the OID
			parts := strings.Split(pdu.Name, ".")
			channelID, err := strconv.Atoi(parts[len(parts)-1])
			if err == nil {
				ofdmaChannelIDs = append(ofdmaChannelIDs, channelID)
			}
		}
		return nil
	}

	err = snmpClient.Walk(mib.DocsIf31CmUsOfdmaChanPreEqEnabled, walkFunc)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to perform SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	if len(ofdmaChannelIDs) == 0 {
		http.Error(w, "No OFDMA channels found", http.StatusInternalServerError)
		return
	}

	// Prepare to collect data for each OFDMA channel
	var allMeasurements []OfdmaPreEqData
	encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error encoding IP address: %v", err), http.StatusInternalServerError)
		return
	}

	for _, ofdmaChId := range ofdmaChannelIDs {
		// Get OFDMA Tx Power for this channel
		txPowerOid := fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanTxPower, ofdmaChId)
		txPowerResponse, err := snmpClient.Get([]string{txPowerOid})
		if err != nil || len(txPowerResponse.Variables) == 0 {
			http.Error(w, fmt.Sprintf("Failed to retrieve Tx Power for channel %d", ofdmaChId), http.StatusInternalServerError)
			return
		}
		rawTxPower, _ := txPowerResponse.Variables[0].Value.(uint) // nil (missing instance) reads as 0 instead of panicking
		ofdmaTxPower := float64(rawTxPower) / 4                    // Divide by 4 as specified
		// Best-effort: fetch OFDMA channel metadata
		chProps := OfdmaChannelProps{}
		getInt := func(oid string) (int, error) {
			resp, e := snmpClient.Get([]string{oid})
			if e != nil || len(resp.Variables) == 0 {
				return 0, fmt.Errorf("snmp get failed")
			}
			switch v := resp.Variables[0].Value.(type) {
			case int:
				return v, nil
			case uint:
				return int(v), nil
			case int64:
				return int(v), nil
			case uint64:
				return int(v), nil // #nosec G115 -- SNMP Counter64 metadata (channel IDs, frequencies) is far below 2^63
			default:
				return 0, fmt.Errorf("unexpected type")
			}
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanCyclicPrefix, ofdmaChId)); e == nil {
			chProps.CPSamples = v
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanSubcarrierZeroFreq, ofdmaChId)); e == nil {
			chProps.ZeroFreqHz = v
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanFirstActiveSubcarrierNum, ofdmaChId)); e == nil {
			chProps.FirstActive = v
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanLastActiveSubcarrierNum, ofdmaChId)); e == nil {
			chProps.LastActive = v
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanNumActiveSubcarriers, ofdmaChId)); e == nil {
			chProps.NumActive = v
		}
		if v, e := getInt(fmt.Sprintf("%s.%d", mib.DocsIf31CmUsOfdmaChanSubcarrierSpacing, ofdmaChId)); e == nil {
			chProps.SubcarrierSpacingKHz = v
		}
		// Generate a timestamp in the desired format
		timestamp := time.Now().Format("060102_150405")
		// Genrerate Filename
		fileName := fmt.Sprintf("PNMUsPreEq_%s_oa%d_%s", modemID, ofdmaChId, timestamp)

		// Set parameters to instruct the modem
		settings := []struct {
			oid     string
			value   interface{}
			asnType gosnmp.Asn1BER
		}{
			{mib.DocsPnmBulkDestIpAddrType, 1, gosnmp.Integer},
			{mib.DocsPnmBulkDestIpAddr, encodedIP, gosnmp.OctetString},
			{mib.DocsPnmBulkDestPath, "", gosnmp.OctetString},
			{mib.DocsPnmBulkUploadControl, 3, gosnmp.Integer},
			{fmt.Sprintf("%s.%d", mib.DocsPnmCmUsPreEqFileName, ofdmaChId), fileName, gosnmp.OctetString},
		}

		for _, setting := range settings {
			err = snmp.SNMPSet(snmpClient, setting.oid, setting.value, setting.asnType)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", setting.oid, err), http.StatusInternalServerError)
				return
			}
		}

		time.Sleep(1 * time.Second) // Wait for settings to take effect

		// Enable file generation
		enableOid := fmt.Sprintf("%s.%d", mib.DocsPnmCmUsPreEqFileEnable, ofdmaChId)
		defer tftp.ExpectPNMFile(fileName)() // accept the upload even if it beats the SET reply
		err = snmp.SNMPSet(snmpClient, enableOid, 1, gosnmp.Integer)
		if err != nil {
			http.Error(w, "Failed to enable file generation", http.StatusInternalServerError)
			return
		}
		fileData, err := tftp.FetchPNMFile(fileName)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch file: %v", err), http.StatusInternalServerError)
			return
		}

		// Parse the file data, now including the Tx Power
		parsedOfdmaPreEq, err := parseOfdmaPreEq(fileData, ofdmaTxPower)
		if err != nil {
			http.Error(w, fmt.Sprintf("Error parsing data: %v", err), http.StatusInternalServerError)
			return
		}
		// Enrich with processing & metrics
		enhanceOfdmaPreEq(&parsedOfdmaPreEq, &chProps)

		allMeasurements = append(allMeasurements, parsedOfdmaPreEq)
	}

	response := ModemOfdmaPreEqResponse{
		ModemID:                   modemID,
		OfdmaPreEqMeasurementData: allMeasurements,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}

// parseOfdmaPreEq parses the OFDMA PreEq data from byteData and returns an OfdmaPreEqData struct and returns a json response
func parseOfdmaPreEq(byteData []byte, ofdmaTxPower float64) (OfdmaPreEqData, error) {
	const headerSize = 34
	if len(byteData) < headerSize {
		return OfdmaPreEqData{}, fmt.Errorf("truncated OFDMA pre-EQ header")
	}
	// Check file validity
	test := binary.BigEndian.Uint32(byteData[0:4])
	if test != 1347308806 && test != 1347309062 {
		return OfdmaPreEqData{}, fmt.Errorf("file not valid")
	}

	chID := int(byteData[8])

	cmMac := fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", byteData[11], byteData[12], byteData[13], byteData[14], byteData[15], byteData[16])
	cmtsMac := fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", byteData[17], byteData[18], byteData[19], byteData[20], byteData[21], byteData[22])

	firstScFreq := binary.BigEndian.Uint32(byteData[23:27])
	firstScFrequencyMHz := float64(firstScFreq) / 1000000
	firstScFrequencyKHz := float64(firstScFreq) / 1000

	firstSC := int(binary.BigEndian.Uint16(byteData[27:29]))
	spacing := int(byteData[29])

	payloadSize := binary.BigEndian.Uint32(byteData[30:headerSize])
	if payloadSize%4 != 0 || uint64(payloadSize) > uint64(len(byteData)-headerSize) { // #nosec G115 -- len(byteData) >= headerSize was checked above
		return OfdmaPreEqData{}, fmt.Errorf("invalid OFDMA pre-EQ payload length")
	}
	lenEqu := int(payloadSize / 4)
	measurements := make([]OfdmaPreEqMeasurementData, lenEqu)
	fdReal := make([]float64, lenEqu)
	fdImag := make([]float64, lenEqu)

	for i := 0; i < lenEqu; i++ {
		tempX := int16(binary.BigEndian.Uint16(byteData[34+i*4 : 36+i*4])) // #nosec G115 -- intended: coefficients are signed 16-bit two's complement
		x := float64(tempX) / math.Pow(2, 14)

		tempY := int16(binary.BigEndian.Uint16(byteData[36+i*4 : 38+i*4])) // #nosec G115 -- intended: coefficients are signed 16-bit two's complement
		y := float64(tempY) / math.Pow(2, 14)

		// Preserve original normalized coefficients for processing
		fdReal[i] = x
		fdImag[i] = y

		// Adjust amplitude by adding ofdmaTxPower for UI amplitude reference
		amplitude := (20 * math.Log10(math.Sqrt(x*x+y*y))) + ofdmaTxPower + 6 // + to align with expected amplitude
		phase := math.Atan2(y, x)

		subcarrierIndex := firstSC + i
		firstScFrequency := (float64(subcarrierIndex*spacing) + firstScFrequencyKHz) / 1000

		measurements[i] = OfdmaPreEqMeasurementData{
			SubcarrierIndex: subcarrierIndex,
			AmplitudeDBmV:   amplitude,
			Phase:           phase,
			PhaseRaw:        phase,
			Frequency:       firstScFrequency,
		}
	}

	// Create and return OfdmaPreEqData struct
	return OfdmaPreEqData{
		ChannelID:    chID,
		CM_MAC:       cmMac,
		CMTS_MAC:     cmtsMac,
		FrequencyMHz: firstScFrequencyMHz,
		FirstSC:      firstSC,
		Spacing:      spacing,
		LengthOfEqu:  lenEqu,
		Measurements: measurements,
		fdReal:       fdReal,
		fdImag:       fdImag,
	}, nil
}

func encodeIPv4Address(ipStr string) ([]byte, error) {
	ipParts := strings.Split(ipStr, ".")
	if len(ipParts) != 4 {
		return nil, fmt.Errorf("invalid IPv4 address format")
	}

	ipBytes := make([]byte, 4)
	for i, part := range ipParts {
		num, err := strconv.Atoi(part)
		if err != nil || num < 0 || num > 255 {
			return nil, fmt.Errorf("invalid value in IPv4 address: %v", err)
		}
		ipBytes[i] = byte(num)
	}

	return ipBytes, nil
}

// OfdmaChannelProps holds optional OFDMA channel metadata from DOCS-IF31-MIB
type OfdmaChannelProps struct {
	CPSamples            int
	ZeroFreqHz           int
	FirstActive          int
	LastActive           int
	NumActive            int
	SubcarrierSpacingKHz int // if 0, fallback to file-derived spacing
}

// enhanceOfdmaPreEq performs delay removal, IFFT to impulse, and metrics per CableLabs guidance.
func enhanceOfdmaPreEq(d *OfdmaPreEqData, props *OfdmaChannelProps) {
	n := len(d.Measurements)
	if n == 0 {
		return
	}

	// Build complex FD vector from original coefficients
	H := make([]complex128, n)
	phases := make([]float64, n)
	for i := 0; i < n; i++ {
		H[i] = complex(d.fdReal[i], d.fdImag[i])
		phases[i] = cmplx.Phase(H[i])
	}

	// Unwrap phase
	unwrapped := unwrapPhase(phases)

	// Determine spacing in Hz
	spacingKHz := d.Spacing
	if props != nil && props.SubcarrierSpacingKHz > 0 {
		spacingKHz = props.SubcarrierSpacingKHz
	}
	dfHz := float64(spacingKHz) * 1000.0

	// Fit linear trend on middle 60% to estimate delay slope
	start := int(0.2 * float64(n))
	end := int(0.8 * float64(n))
	if end <= start {
		start = 0
		end = n
	}
	xs := make([]float64, end-start)
	ys := make([]float64, end-start)
	for i := start; i < end; i++ {
		xs[i-start] = float64(i)
		ys[i-start] = unwrapped[i]
	}
	a, _ := linearFit(xs, ys) // phase ≈ a*i + b

	// Remove linear phase ramp: rotate by -a*i
	H1 := make([]complex128, n)
	for i := 0; i < n; i++ {
		H1[i] = H[i] * cmplx.Rect(1.0, -(a*float64(i)))
	}

	// IFFT to time domain
	h := fft.IFFT(H1)

	// Rotate so DC is purely real and positive
	theta := cmplx.Phase(h[0])
	if theta != 0 {
		rot := cmplx.Rect(1.0, -theta)
		for i := 0; i < n; i++ {
			h[i] *= rot
		}
	}
	if real(h[0]) < 0 {
		for i := 0; i < n; i++ {
			h[i] = -h[i]
		}
	}

	// Impulse abs dB normalized and Impulse I/Q
	absLin := make([]float64, n)
	maxAbs := 0.0
	for i := 0; i < n; i++ {
		v := cmplx.Abs(h[i])
		absLin[i] = v
		if v > maxAbs {
			maxAbs = v
		}
	}
	if maxAbs <= 0 {
		maxAbs = 1
	}
	absDB := make([]float64, n)
	for i := 0; i < n; i++ {
		absDB[i] = 20 * math.Log10(absLin[i]/maxAbs)
	}
	impI := make([]float64, n)
	impQ := make([]float64, n)
	for i := 0; i < n; i++ {
		impI[i] = real(h[i])
		impQ[i] = imag(h[i])
	}

	// Time resolution
	dtNs := 0.0
	if dfHz > 0 {
		dtNs = 1e9 / (float64(n) * dfHz)
	}

	// Energies
	mte := real(h[0])*real(h[0]) + imag(h[0])*imag(h[0])
	var postMTE float64
	for i := 1; i < n; i++ {
		postMTE += real(h[i])*real(h[i]) + imag(h[i])*imag(h[i])
	}
	tte := mte + postMTE
	mtr := 0.0
	if postMTE > 0 {
		mtr = 10 * math.Log10(mte/postMTE)
	}
	nmter := 0.0
	if tte > 0 {
		nmter = 10 * math.Log10((tte-mte)/tte)
	}

	// Group delay from de-rotated FD phase
	ph1 := make([]float64, n)
	for i := 0; i < n; i++ {
		ph1[i] = cmplx.Phase(H1[i])
	}
	ph1 = unwrapPhase(ph1)
	gdUs := make([]float64, n)
	for i := 1; i < n-1; i++ {
		dphi := ph1[i+1] - ph1[i-1]
		gdUs[i] = -(dphi) / (2 * 2 * math.Pi * dfHz) * 1e6 // seconds -> us
	}
	if n >= 2 {
		gdUs[0] = -(ph1[1] - ph1[0]) / (2 * math.Pi * dfHz) * 1e6
		gdUs[n-1] = -(ph1[n-1] - ph1[n-2]) / (2 * math.Pi * dfHz) * 1e6
	}

	// Compute FD I/Q after TD rotation (H2 = FFT(h)) for I/Q vs Freq plots
	H2 := fft.FFT(h)
	fdI := make([]float64, n)
	fdQ := make([]float64, n)
	for i := 0; i < n; i++ {
		fdI[i] = real(H2[i])
		fdQ[i] = imag(H2[i])
	}

	// Optional echo detection (simple local maxima on impulse dB)
	tdr := make([]TDR, 0)
	const nvp = 0.83
	const c = 299792458.0
	for i := 1; i < n-1; i++ {
		if absDB[i] > absDB[i-1] && absDB[i] > absDB[i+1] {
			refined, amp := refineEchoPosition(i, absDB[i-1], absDB[i], absDB[i+1])
			distanceM := (c * nvp * (refined) * (dtNs * 1e-9)) / 2.0
			tdr = append(tdr, TDR{EchoTapId: i, TapDistanceToMain: refined, TapDistanceInM: distanceM, RefinedAmplitude: amp})
		}
	}

	// Also provide "Impulse Log10" view; align with normalized dB already computed (absDB)
	// Many references label the left plot as "Impulse Log10" but use a dB scale; reuse absDB for that panel.
	impLog10 := make([]float64, n)
	copy(impLog10, absDB)

	// Update d
	d.ImpulseAbsDB = absDB
	d.ImpulseLog10 = impLog10
	d.ImpulseI = impI
	d.ImpulseQ = impQ
	d.GroupDelayUs = gdUs
	d.DtNs = dtNs
	d.MTE = mte
	d.TTE = tte
	d.MTR = mtr
	d.NMTER = nmter
	d.FDI = fdI
	d.FDQ = fdQ
	d.TDR = tdr
	if props != nil {
		if props.CPSamples > 0 {
			d.CPSamples = props.CPSamples
		}
		if props.ZeroFreqHz > 0 {
			d.ZeroFreqHz = props.ZeroFreqHz
		}
	}

	// Replace phases in measurement with de-rotated phases
	for i := 0; i < n; i++ {
		d.Measurements[i].Phase = ph1[i]
	}
}

// unwrapPhase performs simple phase unwrapping across [-pi, pi]
func unwrapPhase(ph []float64) []float64 {
	if len(ph) == 0 {
		return ph
	}
	out := make([]float64, len(ph))
	copy(out, ph)
	for i := 1; i < len(out); i++ {
		delta := out[i] - out[i-1]
		if delta > math.Pi {
			out[i] -= 2 * math.Pi
		} else if delta < -math.Pi {
			out[i] += 2 * math.Pi
		}
	}
	return out
}

// linearFit returns slope and intercept for y = a*x + b
func linearFit(x, y []float64) (a, b float64) {
	n := float64(len(x))
	if len(x) != len(y) || n == 0 {
		return 0, 0
	}
	var sx, sy, sxx, sxy float64
	for i := 0; i < len(x); i++ {
		sx += x[i]
		sy += y[i]
		sxx += x[i] * x[i]
		sxy += x[i] * y[i]
	}
	denom := (n*sxx - sx*sx)
	if denom == 0 {
		return 0, sy / n
	}
	a = (n*sxy - sx*sy) / denom
	b = (sy - a*sx) / n
	return a, b
}
