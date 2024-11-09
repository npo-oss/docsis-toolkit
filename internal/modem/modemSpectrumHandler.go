package modem

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// SpectrumData represents a single data point with frequency and amplitude
type SpectrumData struct {
	FrequencyMHz  float64 `json:"f"`
	AmplitudeDBmV float64 `json:"a"`
}

// SpectrumResponse represents the JSON response for spectrum data
type SpectrumResponse struct {
	ModemID      string         `json:"modem_id"`
	SpectrumData []SpectrumData `json:"spectrum_data"`
}

// ModemSpectrumHandler handles requests to retrieve DS Spectrum data
func ModemSpectrumHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// SNMP Configuration for spectrum analysis
	spectrumDisableConfig := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 2, gosnmp.Integer},
	}
	spectrumConfig := []struct {
		oid     string
		value   interface{}
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, 60, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, uint32(112500000), gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, uint32(1212500000), gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, uint32(25000000), gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, uint32(128), gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, 1, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, uint32(4), gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable, 2, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1, gosnmp.Integer},
	}
	config.LogDebug("Disabling SA on %s", snmpClient.Target)
	for _, cfg := range spectrumDisableConfig {
		err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)

		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
			return
		}
	}
	time.Sleep(1 * time.Second) //sleep after disabling SA

	for _, cfg := range spectrumConfig {
		err = snmp.SNMPSet(snmpClient, cfg.oid, cfg.value, cfg.asnType)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to set OID %s: %v", cfg.oid, err), http.StatusInternalServerError)
			return
		}
	}

	log.Println("Configuration successful. Starting spectrum measurement...")
	time.Sleep(2 * time.Second)

	// Retrieve spectrum data with SNMP walk
	walkResults, err := snmp.SNMPWalk(snmpClient, mib.DocsIf3CmSpectrumAnalysisMeasTable)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to retrieve spectrum data: %v", err), http.StatusInternalServerError)
		return
	}
	var formattedResultsStringSlice []string
	//var formattedResultsString string
	//formattedResults := FormatWalkResults(walkResults)
	formattedResultsStringSlice = append(formattedResultsStringSlice, FormatWalkResults(walkResults)...)

	formattedResultsString := strings.Join(formattedResultsStringSlice, " ")

	config.LogDebug("formatted spectrum walk:", formattedResultsString)
	// Parse spectrum data
	spectrumData, err := ParseSpectrumData(formattedResultsString)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to parse spectrum data: %v", err), http.StatusInternalServerError)
		return
	}

	// Prepare response
	response := SpectrumResponse{
		ModemID:      modemID,
		SpectrumData: spectrumData,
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

	// Parse data
	res := strings.Fields(strings.ReplaceAll(input, "\n", " "))
	centerFreq, amplitudeVec, segmentSize := parseData(res, s1, s2)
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

// parseData extracts center frequencies, amplitudes, and segment size
func parseData(res []string, s1, s2 string) ([]int, []int, int) {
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
	return centerFreq, amplitudeVec, segmentSize
}

// parseAmplitude converts two hex words into a signed amplitude integer
func parseAmplitude(word1, word2 string) int {
	amplitude, _ := strconv.ParseInt(word1, 16, 32)
	amplitude = (amplitude << 8) + parseHexToDec(word2)
	if amplitude > 32768 {
		amplitude -= 65536
	}
	return int(amplitude)
}

// buildFrequencyVector creates frequency values based on center frequencies and segment size
func buildFrequencyVector(centerFreq []int, segmentSize int) []float64 {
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

// linspace generates a linearly spaced float64 slice
func linspace(start, end float64, num int) []float64 {
	step := (end - start) / float64(num-1)
	vec := make([]float64, num)
	for i := 0; i < num; i++ {
		vec[i] = start + float64(i)*step
	}
	return vec
}

// convertAmplitudes changes amplitude values to dBmV format
func convertAmplitudes(amplitudeVec []int) []float64 {
	var amplitudeVecdBmV []float64
	for _, amplitude := range amplitudeVec {
		amplitudeVecdBmV = append(amplitudeVecdBmV, float64(amplitude)/100)
	}
	return amplitudeVecdBmV
}

// parseHexToDec converts a hex string to decimal integer
func parseHexToDec(hexStr string) int64 {
	val, err := strconv.ParseInt(hexStr, 16, 32)
	if err != nil {
		fmt.Println("Error parsing hex to decimal:", err)
		os.Exit(1)
	}
	return val
}
