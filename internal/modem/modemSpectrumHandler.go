package modem

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"docsis-toolkit/config"
	"docsis-toolkit/internal/logging"
	"docsis-toolkit/internal/mib"
	"docsis-toolkit/internal/snmp"
	"docsis-toolkit/internal/tftp"
	"github.com/gosnmp/gosnmp"
)

// SpectrumData represents a single data point with frequency and amplitude
type SpectrumData struct {
	FrequencyMHz  float64 `json:"f"`
	AmplitudeDBmV float64 `json:"a"`
}

// SpectrumResponse represents the JSON response for spectrum data
type SpectrumResponse struct {
	ModemID              string                 `json:"modem_id"`
	SpectrumAnalysisData []SpectrumAnalysisData `json:"spectrum_analysis_data"`
}

type SpectrumAnalysisData struct {
	FileType                     uint32         `json:"file_type"`
	MajorVersion                 uint8          `json:"major_version"`
	MinorVersion                 uint8          `json:"minor_version"`
	CaptureTime                  uint32         `json:"capture_time"`
	ChannelID                    uint8          `json:"channel_id"`
	MacAddress                   string         `json:"mac_address"`
	FirstSegmentCenterFrequency  uint32         `json:"first_segment_center_frequency_hz"`
	LastSegmentCenterFrequency   uint32         `json:"last_segment_center_frequency_hz"`
	SegmentFrequencySpan         uint32         `json:"segment_frequency_span_hz"`
	NumBinsPerSegment            uint16         `json:"num_bins_per_segment"`
	EquivalentNoiseBandWidth     uint16         `json:"equivalent_noise_bandwidth"`
	WindowFunction               uint16         `json:"window_function"`
	LengthOfSpectrumAnalysisData uint32         `json:"length_of_spectrum_analysis_data"`
	BinAmplitudeData             []SpectrumData `json:"spectrum_data"`
}

// SpectrumSetup holds tunable parameters for a capture
type SpectrumSetup struct {
	InactivityTimeout           int    `json:"inactivity_timeout"`
	FirstSegmentCenterFrequency uint32 `json:"first_segment_center_frequency_hz"`
	LastSegmentCenterFrequency  uint32 `json:"last_segment_center_frequency_hz"`
	SegmentFrequencySpan        uint32 `json:"segment_frequency_span_hz"`
	NumBinsPerSegment           uint32 `json:"num_bins_per_segment"`
	WindowFunction              int    `json:"window_function"`
	NumberOfAverages            uint   `json:"number_of_averages"`
}

// BulkRequest is the JSON structure expected from the client
type BulkRequest struct {
	Modems    []string      `json:"modems"`
	ForceTFTP bool          `json:"force_tftp"`
	Setup     SpectrumSetup `json:"setup"`
}

// BulkResult is a single modem success entry
type BulkResult struct {
	ModemID              string                 `json:"modem_id"`
	SpectrumAnalysisData []SpectrumAnalysisData `json:"spectrum_analysis_data"`
}

// BulkError describes a single modem failure
type BulkError struct {
	ModemID string `json:"modem_id"`
	Error   string `json:"error"`
}

// BulkResponse is the final JSON returned to the client
type BulkResponse struct {
	Results []BulkResult `json:"results"`
	Errors  []BulkError  `json:"errors"`
}

// ModemSpectrumHandler handles requests to retrieve DS Spectrum data
func ModemSpectrumHandler(w http.ResponseWriter, r *http.Request, modemID string, forcetftp bool, setup SpectrumSetup) {
	logger := logging.Logger().With(slog.String("modem_id", modemID))

	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		logger.Error("SNMP connect failed", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("SNMP connect failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	data, err := GetSpectrumData(snmpClient, modemID, forcetftp, setup)
	if err != nil {
		logger.Error("spectrum retrieval failed", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("Spectrum retrieval failed: %v", err), http.StatusInternalServerError)
		return
	}

	resp := SpectrumResponse{
		ModemID:              modemID,
		SpectrumAnalysisData: []SpectrumAnalysisData{data},
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, fmt.Sprintf("Failed to encode response: %v", err), http.StatusInternalServerError)
	}
}

// ModemSpectrumBulkHandler handles POST /api/modem/bulk/spectrum requests.
// It accepts JSON of the form:
// { "modems": ["id1","id2",...], "force_tftp": false, "setup": {..}}
func ModemSpectrumBulkHandler(w http.ResponseWriter, r *http.Request) {
	logger := logging.Logger()
	timeoutSec := 30
	if t := r.URL.Query().Get("timeout"); t != "" {
		if val, err := strconv.Atoi(t); err == nil && val > 0 {
			timeoutSec = val
		}
	}
	total := time.Duration(timeoutSec) * time.Second
	// Safty margin
	margin := 1 * time.Second
	if total > margin {
		total -= margin
	}
	if total < 1*time.Second {
		total = 1 * time.Second
	}
	softTimeout := time.NewTimer(total)
	defer softTimeout.Stop()

	// --- Decode request body ---
	var req BulkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid request body: %v", err), http.StatusBadRequest)
		return
	}
	if len(req.Modems) == 0 {
		http.Error(w, "no modems provided", http.StatusBadRequest)
		return
	}

	resultsCh := make(chan BulkResult, len(req.Modems))
	errorsCh := make(chan BulkError, len(req.Modems))

	for _, modemID := range req.Modems {
		go func(id string) {
			snmpClient, err := snmp.NewSNMPClient(id, &config.Config.Default)
			if err != nil {
				select {
				case errorsCh <- BulkError{ModemID: id, Error: fmt.Sprintf("SNMP connect failed: %v", err)}:
				default: // do not block if buffer is full
				}
				return
			}
			snmpClient.Retries = 1
			snmpClient.Timeout = time.Duration(3) * time.Second
			snmpClient.ExponentialTimeout = false
			snmpClient.MaxRepetitions = 1
			defer snmpClient.Conn.Close()

			result, err := GetSpectrumData(snmpClient, id, req.ForceTFTP, req.Setup)
			if err != nil {
				select {
				case errorsCh <- BulkError{ModemID: id, Error: err.Error()}:
				default:
				}
				return
			}
			select {
			case resultsCh <- BulkResult{
				ModemID:              id,
				SpectrumAnalysisData: []SpectrumAnalysisData{result},
			}:
			default:
			}
		}(modemID)
	}

	// Wait for all workers OR until the global context times out
	var resp BulkResponse
	expected := len(req.Modems)
	collected := 0

CollectLoop:
	for {
		select {
		case r := <-resultsCh:
			resp.Results = append(resp.Results, r)
			collected++
			if collected == expected {
				break CollectLoop
			}
		case e := <-errorsCh:
			resp.Errors = append(resp.Errors, e)
			collected++
			if collected == expected {
				break CollectLoop
			}
		case <-softTimeout.C:
			logger.Warn("bulk spectrum request soft-timeout reached (responding early)",
				slog.Int("requested_modems", expected),
				slog.Int("completed", len(resp.Results)),
				slog.Int("errors", len(resp.Errors)),
				slog.Int("pending", expected-collected))
			break CollectLoop
		}
	}

	w.Header().Set("Content-Type", "application/json")
	// Optional: if some failed but some succeeded you might choose to return 206
	if len(resp.Results) > 0 && len(resp.Errors) > 0 {
		w.WriteHeader(http.StatusPartialContent) // 206
	}
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, fmt.Sprintf("failed to encode response: %v", err), http.StatusInternalServerError)
		logger.Error("failed to encode bulk spectrum response", slog.Any("err", err))
	}
}

// GetSpectrumData runs the SNMP/TFTP process and returns spectrum data
func GetSpectrumData(snmpClient *gosnmp.GoSNMP, modemID string, forcetftp bool, setup SpectrumSetup) (SpectrumAnalysisData, error) {
	logger := logging.Logger().With(slog.String("modem_id", modemID))

	// Disable spectrum analysis first
	disableCfg := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 2, gosnmp.Integer},
	}
	for _, cfg := range disableCfg {
		if err := snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType); err != nil {
			return SpectrumAnalysisData{}, fmt.Errorf("failed to disable spectrum (%s): %w", cfg.oid, err)
		}
	}
	time.Sleep(1 * time.Second)
	tftpSupported := forcetftp

	if tftpSupported {
		logger.Info("retrieving spectrum via tftp")
		return getSpectrumViaTFTP(snmpClient, modemID, setup)
	}

	logger.Info("tftp not supported; falling back to SNMP walk")
	return getSpectrumViaSNMP(snmpClient, setup)
}

func getSpectrumViaTFTP(snmpClient *gosnmp.GoSNMP, modemID string, setup SpectrumSetup) (SpectrumAnalysisData, error) {
	timestamp := time.Now().Format("060102_150405")
	fileName := fmt.Sprintf("PNMSpecAn_%s_%s", modemID, timestamp)
	encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
	if err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("error encoding IP: %w", err)
	}

	tftpCfg := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsPnmBulkDestIpAddrType, 1, gosnmp.Integer},
		{mib.DocsPnmBulkDestIpAddr, encodedIP, gosnmp.OctetString},
		{mib.DocsPnmBulkDestPath, "", gosnmp.OctetString},
		{mib.DocsPnmBulkUploadControl, 3, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, setup.InactivityTimeout, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, setup.FirstSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, setup.LastSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, setup.SegmentFrequencySpan, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, setup.NumBinsPerSegment, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, setup.WindowFunction, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, setup.NumberOfAverages, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileName, fileName, gosnmp.OctetString},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1, gosnmp.Integer},
	}
	for _, cfg := range tftpCfg {
		if err := snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType); err != nil {
			return SpectrumAnalysisData{}, fmt.Errorf("tftp config failed (%s): %w", cfg.oid, err)
		}
	}
	time.Sleep(2 * time.Second)

	if err := snmp.SNMPSet(snmpClient, mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable, 1, gosnmp.Integer); err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("failed to enable file export: %w", err)
	}

	data, err := tftp.FetchPNMFile(fileName)
	if err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("failed to fetch TFTP file: %w", err)
	}

	return ParseSpectrumAnalysisFile(data)
}

func getSpectrumViaSNMP(snmpClient *gosnmp.GoSNMP, setup SpectrumSetup) (SpectrumAnalysisData, error) {
	snmpCfg := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, setup.InactivityTimeout, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, setup.FirstSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, setup.LastSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, setup.SegmentFrequencySpan, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, setup.NumBinsPerSegment, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, setup.WindowFunction, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, setup.NumberOfAverages, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1, gosnmp.Integer},
	}
	for _, cfg := range snmpCfg {
		if err := snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType); err != nil {
			return SpectrumAnalysisData{}, fmt.Errorf("snmp config failed (%s): %w", cfg.oid, err)
		}
	}
	time.Sleep(2 * time.Second)

	results, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmSpectrumAnalysisMeasTable)
	if err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("failed SNMP walk: %w", err)
	}

	formatted := FormatWalkResults(results)
	data, err := ParseSpectrumData(strings.Join(formatted, " "))
	if err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("parse error: %w", err)
	}

	return SpectrumAnalysisData{
		FirstSegmentCenterFrequency: setup.FirstSegmentCenterFrequency,
		LastSegmentCenterFrequency:  setup.LastSegmentCenterFrequency,
		SegmentFrequencySpan:        setup.SegmentFrequencySpan,
		NumBinsPerSegment:           uint16(setup.NumBinsPerSegment),
		WindowFunction:              uint16(setup.WindowFunction),
		BinAmplitudeData:            data,
	}, nil
}

func FormatWalkResults(walkResults []gosnmp.SnmpPDU) []string {
	var formattedResults []string

	for _, pdu := range walkResults {
		// Determine type string based on specific mapping
		typeStr := ""
		switch pdu.Type {
		case gosnmp.OctetString:
			typeStr = "Hex-STRING"
		case gosnmp.Integer:
			typeStr = "INTEGER"
		default:
			typeStr = pdu.Type.String()
		}

		// Format value appropriately for Hex-STRING type
		valueStr := fmt.Sprintf("%v", pdu.Value)
		if typeStr == "Hex-STRING" {
			byteArray := pdu.Value.([]byte)
			hexArray := make([]string, len(byteArray))
			for i, b := range byteArray {
				hexArray[i] = fmt.Sprintf("%02X", b) // Convert each byte to a two-digit hex value
			}
			valueStr = strings.Join(hexArray, " ") // Join with space
		}

		// Format the line as "oid = pdutype: Value"
		formattedLine := fmt.Sprintf("%s = %s: %s", pdu.Name, typeStr, valueStr)
		formattedResults = append(formattedResults, formattedLine)
	}

	return formattedResults
}

// ParseSpectrumData parses spectrum analysis data from input and returns a slice of SpectrumData
func ParseSpectrumData(input string) ([]SpectrumData, error) {
	const (
		s1 = ".1.3.6.1.4.1.4491.2.1.20.1.35.1.2."
		s2 = ".1.3.6.1.4.1.4491.2.1.20.1.35.1.3."
	)

	linspace := func(start, end float64, num int) []float64 {
		step := (end - start) / float64(num-1)
		vec := make([]float64, num)
		for i := 0; i < num; i++ {
			vec[i] = start + float64(i)*step
		}
		return vec
	}
	convertAmplitudes := func(amplitudeVec []int) []float64 {
		var out []float64
		for _, a := range amplitudeVec {
			out = append(out, float64(a)/100)
		}
		return out
	}
	buildFrequencyVector := func(centerFreq []int, segmentSize int) []float64 {
		span := float64(centerFreq[1] - centerFreq[0])
		var freqVec []float64
		for _, freq := range centerFreq {
			start := float64(freq) - span/2
			end := float64(freq) + span/2
			freqVec = append(freqVec, linspace(start, end, segmentSize)...)
		}

		// Convert to MHz
		for i := range freqVec {
			freqVec[i] /= 1000000
		}
		return freqVec
	}

	// Parse data
	res := strings.Fields(input)
	var centerFreq, amplitudeVec []int
	segmentSize, segmentStart := 0, 0

	for i := 0; i < len(res); i++ {
		word := res[i]
		if strings.HasPrefix(word, s1) {
			cf, err := strconv.Atoi(word[len(s1):])
			if err != nil {
				return nil, fmt.Errorf("invalid center frequency: %w", err)
			}
			centerFreq = append(centerFreq, cf)
			segmentStart = i + 22
		} else if strings.HasPrefix(word, s2) {
			segmentSize = (i - segmentStart) / 2
			break
		} else if i > segmentStart {
			if i+1 == len(res) || len(word) != 2 || len(res[i+1]) != 2 {
				return nil, fmt.Errorf("invalid spectrum amplitude byte pair")
			}
			amplitude, err := strconv.ParseUint(word+res[i+1], 16, 16)
			if err != nil {
				return nil, fmt.Errorf("invalid spectrum amplitude: %w", err)
			}
			amplitudeVec = append(amplitudeVec, int(int16(amplitude)))
			i++
		}
	}

	if len(centerFreq) < 2 || segmentSize < 2 || len(amplitudeVec)/len(centerFreq) < segmentSize {
		return nil, fmt.Errorf("insufficient data for frequency span calculation")
	}

	freqVec := buildFrequencyVector(centerFreq, segmentSize)
	ampVec := convertAmplitudes(amplitudeVec)

	var out []SpectrumData
	for i := 0; i < len(freqVec); i++ {
		out = append(out, SpectrumData{
			FrequencyMHz:  freqVec[i],
			AmplitudeDBmV: ampVec[i],
		})
	}
	return out, nil
}

func ParseSpectrumAnalysisFile(data []byte) (SpectrumAnalysisData, error) {
	// Step 2: Create a buffer for binary reading
	buffer := bytes.NewBuffer(data)

	// Step 3: Parse the header
	var header struct {
		FileType                     uint32
		MajorVersion                 uint8
		MinorVersion                 uint8
		CaptureTime                  uint32
		ChannelID                    uint8
		MacAddressRaw                [6]byte
		FirstSegmentCenterFrequency  uint32
		LastSegmentCenterFrequency   uint32
		SegmentFrequencySpan         uint32
		NumBinsPerSegment            uint16
		EquivalentNoiseBandWidth     uint16
		WindowFunction               uint16
		LengthOfSpectrumAnalysisData uint32
	}

	if err := binary.Read(buffer, binary.BigEndian, &header); err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("failed to parse header: %w", err)
	}

	// Validate file type
	if header.FileType != 0x504E4E09 {
		return SpectrumAnalysisData{}, fmt.Errorf("unexpected file type: %x", header.FileType)
	}

	// Step 4: Calculate precomputed values
	numBinsPerSegment := int(header.NumBinsPerSegment)
	if numBinsPerSegment < 2 || header.LengthOfSpectrumAnalysisData%2 != 0 ||
		uint64(header.LengthOfSpectrumAnalysisData) > uint64(buffer.Len()) {
		return SpectrumAnalysisData{}, fmt.Errorf("invalid spectrum bins or payload length")
	}
	numBins := int(header.LengthOfSpectrumAnalysisData / 2) // 2 bytes per amplitude value
	binSpacing := float64(header.SegmentFrequencySpan) / float64(numBinsPerSegment-1)
	firstFrequencyHz := float64(header.FirstSegmentCenterFrequency) - float64(header.SegmentFrequencySpan/2)
	segmentSpanHz := float64(header.SegmentFrequencySpan)

	// Step 5: Read all bin amplitude data in one go
	rawBinData := make([]int16, numBins)
	if err := binary.Read(buffer, binary.BigEndian, rawBinData); err != nil {
		return SpectrumAnalysisData{}, fmt.Errorf("failed to read bin amplitude data: %w", err)
	}

	// Step 6: Preallocate output data
	binAmplitudeData := make([]SpectrumData, numBins)

	// Step 7: Calculate frequencies and populate spectrum data
	for i := 0; i < numBins; i++ {
		// Calculate the segment and bin offset
		segmentIndex := i / numBinsPerSegment
		binIndex := i % numBinsPerSegment

		// Precompute frequency and round
		frequencyMHz := math.Round((firstFrequencyHz+float64(segmentIndex)*segmentSpanHz+float64(binIndex)*binSpacing)/1e3) / 1000

		// Populate the data directly into the preallocated slice
		binAmplitudeData[i] = SpectrumData{
			FrequencyMHz:  frequencyMHz,
			AmplitudeDBmV: float64(rawBinData[i]) / 100.0, // Convert hundredths of dB to dB
		}
	}

	// Step 8: Construct and return SpectrumAnalysisData
	return SpectrumAnalysisData{
		FileType:                     header.FileType,
		MajorVersion:                 header.MajorVersion,
		MinorVersion:                 header.MinorVersion,
		CaptureTime:                  header.CaptureTime,
		ChannelID:                    header.ChannelID,
		MacAddress:                   hex.EncodeToString(header.MacAddressRaw[:]),
		FirstSegmentCenterFrequency:  header.FirstSegmentCenterFrequency,
		LastSegmentCenterFrequency:   header.LastSegmentCenterFrequency,
		SegmentFrequencySpan:         header.SegmentFrequencySpan,
		NumBinsPerSegment:            header.NumBinsPerSegment,
		EquivalentNoiseBandWidth:     header.EquivalentNoiseBandWidth,
		WindowFunction:               header.WindowFunction,
		LengthOfSpectrumAnalysisData: header.LengthOfSpectrumAnalysisData,
		BinAmplitudeData:             binAmplitudeData,
	}, nil
}
