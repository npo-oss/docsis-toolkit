package modem

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/cmplx"
	"net/http"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/maddyblue/go-dsp/fft"
	"github.com/npo-oss/docsis-toolkit/config"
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

// FFTValues holds the frequency and corresponding amplitude data from the FFT
type FFTValues struct {
	Frequencies float64 `json:"freq_in_MHz"` // Frequency in MHz
	FFTAbsDB    float64 `json:"amplitude"`   // Amplitude in dB
}

// TapProcessedData holds processed tap data including FFT results
type TapProcessedData struct {
	AbsDB     []float64   `json:"abs_dB"`     // Absolute values in dB
	FFTValues []FFTValues `json:"fft_values"` // FFT values for frequency analysis
}

// ModemAtdmaPreEqHandler handles requests to retrieve ATDMA pre-equalization data
func ModemAtdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to connect to SNMP: %v", err), http.StatusInternalServerError)
		return
	}
	defer snmpClient.Conn.Close()

	// Perform SNMP walk to identify ATDMA channels using SNMPWalk function
	results, err := snmp.SNMPWalk(snmpClient, mib.DocsIfUpChannelType)
	if err != nil {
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
		http.Error(w, "No ATDMA channels found", http.StatusInternalServerError)
		return
	}

	// Fetch and process data for each ATDMA channel
	var collectedData []AtdmaChannelData
	for _, chId := range channels {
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
				log.Printf("Error fetching data for OID %s: %v", config.oid, err)
				continue
			}

			// Handle the SNMP response based on the OID
			switch config.oid {
			case fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsTxPower, chId):
				// Convert the transmit power value to dBmV and store it
				txPower = float64(result.Variables[0].Value.(int)) / 10
				channelData.TxPower = txPower
			case fmt.Sprintf("%s.%d", mib.DocsIf3CmStatusUsEqData, chId):
				// Store the equalization data as a byte slice
				eqData = result.Variables[0].Value.([]byte)
			case fmt.Sprintf("%s.%d", mib.DocsIfUpChannelFrequency, chId):
				// Store the channel frequency in Hz
				channelFrequency = result.Variables[0].Value.(int)
				channelData.Frequency = channelFrequency
			case fmt.Sprintf("%s.%d", mib.DocsIfUpChannelWidth, chId):
				// Store the channel width in Hz
				channelWidth = result.Variables[0].Value.(int)
				channelData.Width = channelWidth
			}
		}

		// Process the equalization data if it's available
		if len(eqData) > 0 {
			tapValues, parseErr := parseAtdmaPreEqData(eqData)
			if parseErr == nil {
				// Process the tap values and store the results
				channelData.PreEqMeasurements = append(channelData.PreEqMeasurements, processTapData(tapValues, channelWidth, txPower, channelFrequency))
			} else {
				log.Printf("Error parsing EQ data for channel %d: %v", chId, parseErr)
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
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}

// parseAtdmaPreEqData parses the equalization data from a byte slice into TapData
func parseAtdmaPreEqData(byteData []byte) ([]TapData, error) {
	if len(byteData) < 4 {
		return nil, fmt.Errorf("byteData too short to contain header")
	}
	numTaps := int(byteData[2])
	if len(byteData) < 4+numTaps*4 {
		return nil, fmt.Errorf("byteData too short to contain all tap values")
	}

	var tapValues []TapData
	for i := 0; i < numTaps; i++ {
		offset := 4 + i*4
		realPart := int(byteData[offset])<<8 | int(byteData[offset+1])
		imagPart := int(byteData[offset+2])<<8 | int(byteData[offset+3])
		tapValues = append(tapValues, TapData{
			TapIndex: i + 1,                       // Increment the tap index (1-based)
			ValueR:   decodeCoefficient(realPart), // Decode the real part
			ValueI:   decodeCoefficient(imagPart), // Decode the imaginary part
		})
	}
	return tapValues, nil
}

// decodeCoefficient decodes a 16-bit signed coefficient value
func decodeCoefficient(value int) int {
	cleanedValue := value & 0xFFFF // changed to 0xFFFF to invert full four-Nibbles instead of the previous 3
	//if cleanedValue&0x0800 != 0 {  // To be checked as CM-GL-PNMP-V03 s6.2 calls for check of fith bit only with the three-Nibble Decoder
	if cleanedValue&0x8000 != 0 { // should only check if fist(most left) bit is set
		// If the sign bit is set, compute the negative value using two's complement
		return -((^cleanedValue & 0xFFFF) + 1) // changed to 0xFFFF to invert full four Nibbles instead of the previous 3
	}
	return cleanedValue
}

// processTapData generates FFT results from tap values and performs normalization
func processTapData(tapValues []TapData, channelWidth int, txPower float64, channelFrequency int) TapProcessedData {
	n := 64 // Number of FFT sample points

	BinCount := len(tapValues) // Number of taps provided

	// Convert values to floats for calculations
	channelWidthFloat := float64(channelWidth)
	channelFrequencyFloat := float64(channelFrequency)
	nFloat := float64(n)
	halfChannelWidth := channelWidthFloat / 2
	deltaFrequency := channelWidthFloat / nFloat

	var abs []float64         // List of absolute values
	var compl []complex128    // List of complex numbers for FFT
	var absDB []float64       // Absolute values converted to dB
	var fftValues []FFTValues // FFT values for frequency analysis

	// Calculate absolute values and construct complex numbers
	for _, tap := range tapValues {
		value := cmplx.Abs(complex(float64(tap.ValueR), float64(tap.ValueI)))
		abs = append(abs, value)
		compl = append(compl, complex(float64(tap.ValueR), float64(tap.ValueI)))
	}

	// Normalize the absolute values and convert them to dB
	absMax := maxFloat64(abs)
	for _, value := range abs {
		if value == 0 {
			value = 1 // Prevent division by zero
		}
		dbValue := 20 * math.Log10(value/absMax)
		absDB = append(absDB, dbValue)
	}

	// Mirror the values to make them all positive
	absDBMin := minFloat64(absDB[2:]) // Skip the first two taps for normalization
	for i := range absDB {
		absDB[i] -= absDBMin
	}

	// Pad the complex numbers to the FFT size
	compl = append(compl, make([]complex128, n-BinCount)...)

	// Perform the FFT using the go-dsp library
	fftResult := fft.FFT(compl)

	// Roll the FFT result to center the zero frequency component
	roller := n / 2
	fftResult = rollComplex128(fftResult, roller)

	// Calculate the mean power of the FFT results
	fftPowerMean := meanFFT(fftResult)

	// Generate FFT values for each frequency bin
	for k := 0; k < n; k++ {
		frequency := ((float64(k)/nFloat*channelWidthFloat + 0.5*deltaFrequency) + (channelFrequencyFloat - halfChannelWidth)) / 1e6
		fftDBValue := roundFloat((20*math.Log10(cmplx.Abs(fftResult[k])/fftPowerMean) + txPower), 4)

		// Append the calculated values to the fftValues slice
		fftValues = append(fftValues, FFTValues{
			Frequencies: frequency,
			FFTAbsDB:    fftDBValue,
		})
	}

	return TapProcessedData{
		AbsDB:     absDB,     // Normalized absolute values in dB
		FFTValues: fftValues, // FFT results with frequencies and amplitudes
	}
}

// Helper function to find the maximum value in a float64 slice
func maxFloat64(slice []float64) float64 {
	max := slice[0]
	for _, value := range slice {
		if value > max {
			max = value
		}
	}
	return max
}

// Helper function to find the minimum value in a float64 slice
func minFloat64(slice []float64) float64 {
	min := slice[0]
	for _, value := range slice {
		if value < min {
			min = value
		}
	}
	return min
}

// Helper function to calculate the mean power of an FFT result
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
