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
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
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

// ModemSpectrumHandler handles requests to retrieve DS Spectrum data
func ModemSpectrumHandler(w http.ResponseWriter, r *http.Request, modemID string, forcetftp bool) {
	logger := logging.Logger().With(slog.String("modem_id", modemID))
	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		logger.Error("failed to connect to SNMP", slog.Any("err", err))
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()
	spectrumDisableConfig := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 2, gosnmp.Integer},
	}
	config.LogDebug("Disabling SA on %s", snmpClient.Target)
	for _, cfg := range spectrumDisableConfig {
		err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)
		if err != nil {
			logger.Error("failed to disable spectrum", slog.String("oid", cfg.oid), slog.Any("err", err))
			http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
		}
	}
	time.Sleep(1 * time.Second) //sleep after disabling SA
	// Determine if TFTP is supported
	// tftp for now disabled by default
	tftpSupported := forcetftp
	//tftpSupportResponse, err := snmpClient.Get([]string{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable})
	//if err == nil && len(tftpSupportResponse.Variables) > 0 {
	//	if _, ok := tftpSupportResponse.Variables[0].Value.(int); ok {
	//		tftpSupported = true
	//	}
	//}
	// Setup Values
	const (
		InactivityTimeout           = 60
		FirstSegmentCenterFrequency = uint32(112500000)
		LastSegmentCenterFrequency  = uint32(1212500000)
		SegmentFrequencySpan        = uint32(25000000)
		NumBinsPerSegment           = uint32(128)
		WindowFunction              = 1
		NumberOfAverages            = uint(4)
	)
	var spectrumAnalysisData SpectrumAnalysisData

	switch {
	case tftpSupported:
		// TFTP Method
		logger.Info("retrieving spectrum via tftp")

		// Generate file name and configure TFTP parameters
		timestamp := time.Now().Format("060102_150405")
		fileName := fmt.Sprintf("PNMSpecAn_%s_%s", modemID, timestamp)
		encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
		if err != nil {
			http.Error(w, fmt.Sprintf("Error encoding IP address: %v", err), http.StatusInternalServerError)
			return
		}

		tftpConfig := []struct {
			oid     string
			value   interface{}
			asnType gosnmp.Asn1BER
		}{
			{mib.DocsPnmBulkDestIpAddrType, 1, gosnmp.Integer},
			{mib.DocsPnmBulkDestIpAddr, encodedIP, gosnmp.OctetString},
			{mib.DocsPnmBulkDestPath, "", gosnmp.OctetString},
			{mib.DocsPnmBulkUploadControl, 3, gosnmp.Integer},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, InactivityTimeout, gosnmp.Integer},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, FirstSegmentCenterFrequency, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, LastSegmentCenterFrequency, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, SegmentFrequencySpan, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, NumBinsPerSegment, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, WindowFunction, gosnmp.Integer},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, NumberOfAverages, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileName, fileName, gosnmp.OctetString},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1, gosnmp.Integer},
		}

		for _, cfg := range tftpConfig {
			err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
				return
			}
		}
		time.Sleep(2 * time.Second)

		FileEnableConfig := []struct {
			oid     string
			value   interface{}
			asnType gosnmp.Asn1BER
		}{
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable, 1, gosnmp.Integer},
		}
		for _, cfg := range FileEnableConfig {
			err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
				return
			}
		}

		// Fetch the TFTP file
		byteData, err := tftp.FetchPNMFile(fileName)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to fetch spectrum file: %v", err), http.StatusInternalServerError)
			return
		}

		// Parse the TFTP file
		spectrumAnalysisData, err = ParseSpectrumAnalysisFile(byteData)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to parse spectrum analysis file: %v", err), http.StatusInternalServerError)
			return
		}

	default:
		// SNMP Method
		logger.Info("tftp not supported; falling back to snmp")
		// Setup Values
		snmpConfig := []struct {
			oid     string
			value   interface{}
			asnType gosnmp.Asn1BER
		}{
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, InactivityTimeout, gosnmp.Integer},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, FirstSegmentCenterFrequency, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, LastSegmentCenterFrequency, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, SegmentFrequencySpan, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, NumBinsPerSegment, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, WindowFunction, gosnmp.Integer},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, NumberOfAverages, gosnmp.Gauge32},
			{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1, gosnmp.Integer},
		}

		for _, cfg := range snmpConfig {
			err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
				return
			}
		}
		time.Sleep(2 * time.Second)
		// Perform SNMP walk to retrieve spectrum data
		walkResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmSpectrumAnalysisMeasTable)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to retrieve spectrum data via SNMP: %v", err), http.StatusInternalServerError)
			return
		}

		// Process and parse walk results
		var formattedResultsStringSlice []string
		formattedResultsStringSlice = append(formattedResultsStringSlice, FormatWalkResults(walkResults)...)
		formattedResultsString := strings.Join(formattedResultsStringSlice, " ")

		spectrumData, err := ParseSpectrumData(formattedResultsString)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to parse spectrum data: %v", err), http.StatusInternalServerError)
			return
		}

		// Construct SpectrumAnalysisData with BinAmplitudeData
		spectrumAnalysisData = SpectrumAnalysisData{
			FirstSegmentCenterFrequency: FirstSegmentCenterFrequency,
			LastSegmentCenterFrequency:  LastSegmentCenterFrequency,
			SegmentFrequencySpan:        SegmentFrequencySpan,
			NumBinsPerSegment:           uint16(NumBinsPerSegment),
			WindowFunction:              WindowFunction,
			BinAmplitudeData:            spectrumData,
		}
	}

	// Prepare response
	response := SpectrumResponse{
		ModemID:              modemID,
		SpectrumAnalysisData: []SpectrumAnalysisData{spectrumAnalysisData},
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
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

	// Helper functions
	parseHexToDec := func(hexStr string) int64 {
		val, err := strconv.ParseInt(hexStr, 16, 32)
		if err != nil {
			fmt.Println("Error parsing hex to decimal:", err)
			os.Exit(1)
		}
		return val
	}

	parseAmplitude := func(word1, word2 string) int {
		amplitude, _ := strconv.ParseInt(word1, 16, 32)
		amplitude = (amplitude << 8) + parseHexToDec(word2)
		if amplitude > 32768 {
			amplitude -= 65536
		}
		return int(amplitude)
	}

	linspace := func(start, end float64, num int) []float64 {
		step := (end - start) / float64(num-1)
		vec := make([]float64, num)
		for i := 0; i < num; i++ {
			vec[i] = start + float64(i)*step
		}
		return vec
	}

	convertAmplitudes := func(amplitudeVec []int) []float64 {
		var amplitudeVecdBmV []float64
		for _, amplitude := range amplitudeVec {
			amplitudeVecdBmV = append(amplitudeVecdBmV, float64(amplitude)/100)
		}
		return amplitudeVecdBmV
	}

	buildFrequencyVector := func(centerFreq []int, segmentSize int) []float64 {
		span := float64(centerFreq[1] - centerFreq[0])
		var freqVec []float64

		for _, freq := range centerFreq {
			startFreq := float64(freq) - span/2
			endFreq := float64(freq) + span/2
			freqVec = append(freqVec, linspace(startFreq, endFreq, segmentSize)...)
		}

		// Convert to MHz
		for i := range freqVec {
			freqVec[i] /= 1000000
		}
		return freqVec
	}

	// Parse data
	res := strings.Fields(strings.ReplaceAll(input, "\n", " "))
	var centerFreq, amplitudeVec []int
	segmentSize, segmentStart := 0, 0

	for i := 0; i < len(res); i++ {
		word := res[i]
		if strings.HasPrefix(word, s1) {
			// Parse center frequency
			centerFreqInt, _ := strconv.Atoi(word[len(s1):])
			centerFreq = append(centerFreq, centerFreqInt)
			segmentStart = i + 22
		} else if strings.HasPrefix(word, s2) {
			// Determine segment size
			segmentSize = (i - segmentStart) / 2
			break
		} else if i > segmentStart {
			// Parse amplitude data
			amplitude := parseAmplitude(word, res[i+1])
			amplitudeVec = append(amplitudeVec, amplitude)
			i++
		}
	}

	if len(centerFreq) < 2 || segmentSize == 0 {
		return nil, fmt.Errorf("insufficient data for frequency span calculation")
	}

	// Build frequency and amplitude vectors
	freqVec := buildFrequencyVector(centerFreq, segmentSize)
	amplitudeVecdBmV := convertAmplitudes(amplitudeVec)

	// Construct SpectrumData slice
	var spectrumData []SpectrumData
	for i := 0; i < len(freqVec); i++ {
		spectrumData = append(spectrumData, SpectrumData{
			FrequencyMHz:  freqVec[i],
			AmplitudeDBmV: amplitudeVecdBmV[i],
		})
	}
	return spectrumData, nil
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
	numBins := int(header.LengthOfSpectrumAnalysisData / 2) // 2 bytes per amplitude value
	binSpacing := float64(header.SegmentFrequencySpan) / float64(numBinsPerSegment-1)
	firstFrequencyHz := float64(int(header.FirstSegmentCenterFrequency) - int(header.SegmentFrequencySpan/2))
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
