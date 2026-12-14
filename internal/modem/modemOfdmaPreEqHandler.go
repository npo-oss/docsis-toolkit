package modem

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/cmplx"
	"net"
	"net/http"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/maddyblue/go-dsp/fft"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

type OfdmaPreEqData struct {
	ChannelID   int                `json:"channel_id"`
	CMMAC       string             `json:"cm_mac"`
	CMTSMAC     string             `json:"cmts_mac"`
	FirstSC     int                `json:"first_sc"`
	CPSamples   int                `json:"cp_samples,omitempty"`
	ZeroFreqHz  uint32             `json:"zero_freq_hz"`
	MTE         float64            `json:"mte,omitempty"`
	TTE         float64            `json:"tte,omitempty"`
	FDI         []float64          `json:"fd_i,omitempty"`
	FDQ         []float64          `json:"fd_q,omitempty"`
	PhaseRawRad []finiteFloat      `json:"phase_raw_rad"`
	Error       string             `json:"error,omitempty"`
	Analysis    PreEqAnalysis      `json:"analysis"`
	CmReported  *CmUsPreEqReported `json:"cm_reported,omitempty"`
}

type ModemOfdmaPreEqResponse struct {
	ModemID                   string           `json:"modem_id"`
	OfdmaPreEqMeasurementData []OfdmaPreEqData `json:"OfdmaPreEqData"`
	Unavailable               string           `json:"unavailable,omitempty"` // why there is nothing to capture (no PNM, no eligible channel); the list is then empty
}

// ModemOfdmaPreEqHandler handles requests to retrieve OFDMA Pre-Equalization data
func ModemOfdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	release, ok := acquirePnmCapture(modemID)
	if !ok {
		http.Error(w, errPnmCaptureBusy.Error(), http.StatusServiceUnavailable)
		return
	}
	defer release()

	snmpClient, err := snmp.NewSNMPWriteClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusBadGateway)
		return
	}
	defer snmpClient.Conn.Close()

	// Reads only, before any SET or TFTP wait: a modem without PNM or without an eligible OFDMA channel
	// is answered at once with an empty list and the reason; not ready and SNMP failures are errors.
	d, ready := pnmReady(snmpClient)
	if ready {
		d = discoverChannels(snmpClient, mib.DocsIf31CmUsOfdmaChanPreEqEnabled, 1, "OFDMA")
	}
	if d.code != http.StatusOK {
		http.Error(w, d.reason, d.code)
		return
	}
	if len(d.ifIndexes) == 0 {
		writeOfdmaResponse(w, ModemOfdmaPreEqResponse{ModemID: modemID, OfdmaPreEqMeasurementData: []OfdmaPreEqData{}, Unavailable: d.reason})
		return
	}

	var allMeasurements []OfdmaPreEqData
	encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error encoding IP address: %v", err), http.StatusInternalServerError)
		return
	}

	log := logging.Logger().With(slog.String("modem_id", modemID))
	prevFailed := false
	for _, ifIndex := range d.ifIndexes {
		if r.Context().Err() != nil {
			return
		}
		e := captureOfdmaChannel(snmpClient, modemID, ifIndex, encodedIP, prevFailed, log)
		prevFailed = e.Error != ""
		allMeasurements = append(allMeasurements, e)
	}
	writeOfdmaResponse(w, ModemOfdmaPreEqResponse{ModemID: modemID, OfdmaPreEqMeasurementData: allMeasurements})
}

func writeOfdmaResponse(w http.ResponseWriter, response ModemOfdmaPreEqResponse) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}

func captureOfdmaChannel(snmpClient *gosnmp.GoSNMP, modemID string, ifIndex int, encodedIP []byte, recheck bool, log *slog.Logger) OfdmaPreEqData {
	log = log.With(slog.Int("ifIndex", ifIndex))

	d := OfdmaPreEqData{Analysis: emptyAnalysis("ofdma", 0)}
	cols := []string{mib.DocsIf31CmUsOfdmaChanChannelId, mib.DocsIf31CmUsOfdmaChanTxPower, mib.DocsIf31CmUsOfdmaChanCyclicPrefix}
	for i, col := range cols {
		cols[i] = fmt.Sprintf("%s.%d", col, ifIndex)
	}
	if vars, err := snmp.SNMPBulkGet(snmpClient, cols); err == nil {
		if id := snmpNumber(vars[0]); id >= 1 && id <= 255 {
			d.ChannelID = int(id)
			d.Analysis.ChannelID = int(id)
		}
		// DOCS-IF31-MIB reports quarter dBmV per 1.6 MHz.
		// Treat zero and values above 80 dBmV (>1 W into 75 Ω) as suspect.
		// This sanity limit is independent of the modem's configured power budget.
		if tx := snmpNumber(vars[1]); tx > 0 && tx <= 4*80 {
			d.Analysis.TxPer1p6 = finiteFloat(tx / 4)
		}
		switch cp := snmpNumber(vars[2]); cp {
		case 96, 128, 160, 192, 224, 256, 288, 320, 384, 512, 640:
			d.CPSamples = int(cp)
		}
	}
	if recheck {
		if status, ok := pnmReady(snmpClient); !ok {
			d.Error = status.reason
			return d
		}
	}
	data, err := uploadOfdma(snmpClient, modemID, ifIndex, encodedIP)
	if err != nil {
		log.Error("OFDMA capture failed", slog.Any("err", err))
		d.Error = "OFDMA capture failed before the file could be analysed"
		return d
	}
	capture, err := parseOfdmaPreEq(data, float64(d.Analysis.TxPer1p6))
	if err != nil {
		d.Error = err.Error()
		return d
	}
	if d.ChannelID != 0 && capture.ChannelID != 0 && d.ChannelID != capture.ChannelID {
		d.Error = fmt.Sprintf("capture channel ID %d differs from SNMP ID %d", capture.ChannelID, d.ChannelID)
		return d
	}
	if capture.ChannelID == 0 {
		capture.ChannelID = d.ChannelID
		capture.Analysis.ChannelID = d.ChannelID
	}
	capture.CPSamples = d.CPSamples
	capture.CmReported = fetchCmUsPreEqReported(snmpClient, ifIndex, log)
	return capture
}

func uploadOfdma(snmpClient *gosnmp.GoSNMP, modemID string, ifIndex int, encodedIP []byte) ([]byte, error) {
	fileName := fmt.Sprintf("PNMUsPreEq_%s_oa%d_%s", modemID, ifIndex, time.Now().Format("060102_150405"))
	settings := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsPnmBulkDestIpAddrType, 1, gosnmp.Integer},
		{mib.DocsPnmBulkDestIpAddr, encodedIP, gosnmp.OctetString},
		{mib.DocsPnmBulkDestPath, "", gosnmp.OctetString},
		{mib.DocsPnmBulkUploadControl, 3, gosnmp.Integer},
		{fmt.Sprintf("%s.%d", mib.DocsPnmCmUsPreEqFileName, ifIndex), fileName, gosnmp.OctetString},
	}
	for _, setting := range settings {
		if err := snmp.SNMPSet(snmpClient, setting.oid, setting.value, setting.asnType); err != nil {
			return nil, fmt.Errorf("could not prepare capture: %w", err)
		}
	}
	time.Sleep(1 * time.Second) // Wait for settings to take effect

	defer tftp.ExpectPNMFile(fileName)() // accept the upload even if it beats the SET reply
	if err := snmp.SNMPSet(snmpClient, fmt.Sprintf("%s.%d", mib.DocsPnmCmUsPreEqFileEnable, ifIndex), 1, gosnmp.Integer); err != nil {
		return nil, fmt.Errorf("could not start capture: %w", err)
	}
	return tftp.FetchPNMFile(fileName)
}

func parseOfdmaPreEq(byteData []byte, ofdmaTxPower float64) (OfdmaPreEqData, error) {
	const headerSize = 34
	if len(byteData) < headerSize {
		return OfdmaPreEqData{}, fmt.Errorf("truncated OFDMA pre-EQ header")
	}
	if fileType := binary.BigEndian.Uint32(byteData[0:4]); fileType != 0x504E4E06 {
		return OfdmaPreEqData{}, fmt.Errorf("not a PNN OFDMA pre-EQ file (type 0x%08X)", fileType)
	}
	if major := byteData[4]; major != 1 { // a new major version changes the header (OSSI I27 §D.2.2); minor versions are vendor-specific
		return OfdmaPreEqData{}, fmt.Errorf("PNN major version %d not supported (want 1)", major)
	}

	chID := int(byteData[10])

	zero := binary.BigEndian.Uint32(byteData[23:27])
	firstSC := int(binary.BigEndian.Uint16(byteData[27:29]))
	spacing := int(byteData[29])
	if spacing != 25 && spacing != 50 { // OSSI I27 §F.3.3.3.3.8: 25 or 50 kHz
		return OfdmaPreEqData{}, fmt.Errorf("subcarrier spacing %d kHz (want 25 or 50)", spacing)
	}

	payloadSize := binary.BigEndian.Uint32(byteData[30:headerSize])
	if payloadSize == 0 || payloadSize%4 != 0 || uint64(payloadSize) != uint64(len(byteData)-headerSize) { // #nosec G115 -- len(byteData) >= headerSize was checked above
		return OfdmaPreEqData{}, fmt.Errorf("invalid OFDMA pre-EQ payload length")
	}

	n := int(payloadSize / 4)
	// A 102.4 MS/s transform has 4096 bins at 25 kHz or 2048 at 50 kHz.
	if firstSC+n > 102400/spacing {
		return OfdmaPreEqData{}, fmt.Errorf("invalid OFDMA subcarrier range")
	}
	d := OfdmaPreEqData{ChannelID: chID, CMMAC: net.HardwareAddr(byteData[11:17]).String(), CMTSMAC: net.HardwareAddr(byteData[17:23]).String(),
		ZeroFreqHz: zero, FirstSC: firstSC, Analysis: emptyAnalysis("ofdma", chID)}
	a := &d.Analysis
	step := float64(spacing) / 1000
	first := float64(zero)/1e6 + float64(firstSC)*step
	a.SpacingKHz = &spacing
	a.StartMHz = finiteFloat(first - step/2)
	a.WidthMHz = finiteFloat(float64(n) * step)
	a.CenterMHz = a.StartMHz + a.WidthMHz/2
	a.TxPer1p6 = finiteFloat(ofdmaTxPower)
	h := make([]complex128, n)
	d.PhaseRawRad = make([]finiteFloat, n)
	active := 0
	// CM-OSSI D.2.13 signed s2.13 components.
	component := func(b []byte) float64 { return float64(int16(binary.BigEndian.Uint16(b))) / 8192 } // #nosec G115 -- two's complement
	for i := range h {
		b := byteData[headerSize+4*i:]
		h[i] = complex(component(b), component(b[2:]))
		if h[i] == 0 {
			d.PhaseRawRad[i] = finiteFloat(math.NaN())
			continue
		}
		active++
		d.PhaseRawRad[i] = finiteFloat(cmplx.Phase(h[i]))
	}
	if active == 0 {
		return OfdmaPreEqData{}, errors.New("no active equalizer coefficients")
	}
	a.response(h, first, step, ofdmaTxPower)
	slope := delaySlope(d.PhaseRawRad)
	if !isFinite(slope) { // no phase baseline to align the impulse
		return d, nil
	}
	phase := make([]finiteFloat, n)
	var sum complex128
	var magnitudeSum float64
	for i, z := range h {
		h[i] = z * cmplx.Rect(1, -slope*float64(i))
		sum += h[i]
		magnitudeSum += cmplx.Abs(h[i])
		phase[i] = finiteFloat(cmplx.Phase(h[i]))
		if z == 0 {
			phase[i] = finiteFloat(math.NaN())
		}
	}
	a.Phase = unwrapPhase(phase)
	// The first IFFT sample is the mean. A cancelling sum gives no phase
	// reference. Allow for roundoff from fitting and removing long ramps.
	// Even one s2.13 count spread over 4096 taps exceeds this floor.
	floor := 1e-10 * magnitudeSum / float64(n)
	if cmplx.Abs(sum)/float64(n) <= floor {
		return d, nil
	}
	rotation := cmplx.Rect(1, -cmplx.Phase(sum))
	d.FDI, d.FDQ = make([]float64, n), make([]float64, n)
	for i := range h {
		h[i] *= rotation
		d.FDI[i], d.FDQ[i] = real(h[i]), imag(h[i])
	}
	taps := fft.IFFT(h)
	for i, z := range taps {
		if cmplx.Abs(z) <= floor {
			taps[i] = 0
		}
	}
	_, rest := a.impulse(taps, 0, 1000/(float64(n)*step))
	d.MTE = energy(taps[0])
	d.TTE = d.MTE + rest
	return d, nil
}

func encodeIPv4Address(ipStr string) ([]byte, error) {
	ip := net.ParseIP(ipStr).To4()
	if ip == nil {
		return nil, fmt.Errorf("invalid IPv4 address")
	}
	return ip, nil
}

// delaySlope fits phase in radians per subcarrier. CM-GL-PNM-3.1 V05 §8.4.2
// recommends the middle of the band. We use the central 60%.
// Excluded tones (0+j0, PHYv3.1 §7.4.17) split the fit into runs with
// a common slope and independent offsets. A single tone contributes no slope.
func delaySlope(raw []finiteFloat) float64 {
	phase := unwrapPhase(raw)
	start, end := len(raw)/5, 4*len(raw)/5
	var xy, xx float64
	for i := start; i < end; {
		if math.IsNaN(float64(phase[i])) {
			i++
			continue
		}
		j := i + 1
		for j < end && !math.IsNaN(float64(phase[j])) {
			j++
		}
		// Centering the index within a run cancels its unknown phase offset.
		center := float64(i+j-1) / 2
		for ; i < j; i++ {
			dx := float64(i) - center
			xy += dx * float64(phase[i])
			xx += dx * dx
		}
	}
	return xy / xx // no adjacent valid tones gives NaN
}

// unwrapPhase performs simple phase unwrapping across [-pi, pi]. NaN (no phase) is kept and ends a
// run: the next run starts at its wrapped value, as the phase change across the gap is unknown.
func unwrapPhase(ph []finiteFloat) []finiteFloat {
	// Accumulate the correction from consecutive raw steps; correcting each sample by a single
	// ±2π against the already unwrapped neighbour loses the offset after the second wrap.
	out := make([]finiteFloat, len(ph))
	out[0] = ph[0]
	var wraps int
	for i := 1; i < len(ph); i++ {
		if math.IsNaN(float64(ph[i-1])) {
			wraps = 0
		}
		delta := ph[i] - ph[i-1]
		if delta >= math.Pi { // same half-open interval as group delay
			wraps--
		} else if delta < -math.Pi {
			wraps++
		}
		out[i] = ph[i] + finiteFloat(wraps)*(2*math.Pi)
	}
	return out
}

// CmUsPreEqReported holds what the CM itself reports in docsPnmCmUsPreEqTable for the capture,
// scaled once to the units of our own fields. NaN (JSON null) / "" = not reported by this CM.
type CmUsPreEqReported struct {
	AmpMeanDB        finiteFloat `json:"amp_mean_db"`
	AmpSlopeDBPerMHz finiteFloat `json:"amp_slope_db_per_mhz"`
	AmpRipplePPDB    finiteFloat `json:"amp_ripple_pp_db"`
	AmpRippleRMSDB   finiteFloat `json:"amp_ripple_rms_db"`
	GDMeanNs         finiteFloat `json:"gd_mean_ns"`
	GDSlopeNsPerMHz  finiteFloat `json:"gd_slope_ns_per_mhz"`
	GDRipplePPNs     finiteFloat `json:"gd_ripple_pp_ns"`
	GDRippleRMSNs    finiteFloat `json:"gd_ripple_rms_ns"`
	CoAdjStatus      string      `json:"coadj_status"` // whether the last pre-EQ adjustment was applied: success, clipped, rejected, other
	MeasStatus       string      `json:"meas_status"`
}

// cmUsPreEqColumns lists the docsPnmCmUsPreEqTable columns read after a capture.
var cmUsPreEqColumns = []string{
	mib.DocsPnmCmUsPreEqAmpRipplePkToPk, mib.DocsPnmCmUsPreEqAmpRippleRms, mib.DocsPnmCmUsPreEqAmpSlope,
	mib.DocsPnmCmUsPreEqGrpDelayRipplePkToPk, mib.DocsPnmCmUsPreEqGrpDelayRippleRms,
	mib.DocsPnmCmUsPreEqPreEqCoAdjStatus, mib.DocsPnmCmUsPreEqMeasStatus,
	mib.DocsPnmCmUsPreEqAmpMean, mib.DocsPnmCmUsPreEqGrpDelaySlope, mib.DocsPnmCmUsPreEqGrpDelayMean,
}

// fetchCmUsPreEqReported reads the CM-reported summary for one OFDMA upstream (ifIndex) after its
// capture. Best effort: a failed request leaves the field out; the capture itself still counts.
func fetchCmUsPreEqReported(c *gosnmp.GoSNMP, ifIndex int, log *slog.Logger) *CmUsPreEqReported {
	oids := make([]string, len(cmUsPreEqColumns))
	for i, col := range cmUsPreEqColumns {
		oids[i] = fmt.Sprintf("%s.%d", col, ifIndex)
	}
	resp, err := snmp.SNMPBulkGet(c, oids)
	if err != nil {
		log.Warn("CM-reported pre-EQ summary not available", slog.Int("ifIndex", ifIndex), slog.Any("err", err))
		return nil
	}

	// Numeric columns use thousandths of dB, ns, or their slopes per MHz.
	milli := func(i int) finiteFloat { return finiteFloat(snmpNumber(resp[i]) / 1000) }
	adj, _ := resp[5].Value.(int)
	status, _ := resp[6].Value.(int)
	return &CmUsPreEqReported{
		AmpRipplePPDB: milli(0), AmpRippleRMSDB: milli(1), AmpSlopeDBPerMHz: milli(2),
		GDRipplePPNs: milli(3), GDRippleRMSNs: milli(4), AmpMeanDB: milli(7), GDSlopeNsPerMHz: milli(8), GDMeanNs: milli(9),
		CoAdjStatus: map[int]string{1: "other", 2: "success", 3: "clipped", 4: "rejected"}[adj],
		MeasStatus:  map[int]string{1: "other", 2: "inactive", 3: "busy", 4: "sampleReady", 5: "error", 6: "resourceUnavailable", 7: "sampleTruncated", 8: "interfaceModification"}[status],
	}
}
