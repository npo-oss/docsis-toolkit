package modem

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

type OfdmRxMERPoint struct {
	SubcarrierIndex uint16  `json:"i"`
	ScFreq          float32 `json:"f"`
	RxMER           float32 `json:"m"`
}

type OfdmRxMERData struct {
	CaptureTime              uint32           `json:"capture_time"`
	DSChannelID              uint8            `json:"channel_id"`
	CMMACAddress             string           `json:"mac_address"`
	SubcarrierZeroFreqMHz    uint32           `json:"subcarrier_zero_frequency_MHz"`
	FirstActiveSubcarrierIdx uint16           `json:"first_active_subcarrier_index"`
	SubcarrierSpacingKHz     uint8            `json:"subcarrier_spacing_khz"`
	RxMERDataLength          uint16           `json:"ofdm_rxmer_data_length"`
	RxMERPoints              []OfdmRxMERPoint `json:"ofdm_rxmer_points"`
	RxMERMean                float32          `json:"ofdm_rxmer_mean"`
	RxMERStdDev              float32          `json:"ofdm_rxmer_std_dev"`
	RxMERPercentile01        float32          `json:"ofdm_rxmer_percentile_0.1"`
	RxMERPercentile5         float32          `json:"ofdm_rxmer_percentile_5"`
}
type ModemOfdmMerResponse struct {
	ModemID     string          `json:"modem_id"`
	OfdmMerData []OfdmRxMERData `json:"OfdmMerData"`
}

// Modem OFDM Mer
func ModemOfdmMerHandler(w http.ResponseWriter, r *http.Request, modemID string) {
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

	// Perform SNMP walk to get OFDM channel IDs that are enabled
	var ofdmChannelIDs []int
	walkFunc := func(pdu gosnmp.SnmpPDU) error {
		if _, ok := pdu.Value.(int); ok {
			// Extract the channel ID from the OID
			parts := strings.Split(pdu.Name, ".")
			channelID, err := strconv.Atoi(parts[len(parts)-1])
			if err == nil {
				ofdmChannelIDs = append(ofdmChannelIDs, channelID)
			}
		}
		return nil
	}

	err = snmpClient.Walk(mib.DocsPnmCmDsOfdmRxMerFileEnable, walkFunc)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to perform SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	if len(ofdmChannelIDs) == 0 {
		http.Error(w, "No OFDM channels found", http.StatusInternalServerError)
		return
	}

	// Prepare to collect data for each OFDM channel
	var allMeasurements []OfdmRxMERData
	encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error encoding IP address: %v", err), http.StatusInternalServerError)
		return
	}

	for _, ofdmChId := range ofdmChannelIDs {
		// Generate a timestamp in the desired format
		timestamp := time.Now().Format("060102_150405")
		// Genrerate Filename
		fileName := fmt.Sprintf("PNMDsMer_%s_of%d_%s", modemID, ofdmChId, timestamp)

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
			{fmt.Sprintf("%s.%d", mib.DocsPnmCmDsOfdmRxMerFileName, ofdmChId), fileName, gosnmp.OctetString},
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
		enableOid := fmt.Sprintf("%s.%d", mib.DocsPnmCmDsOfdmRxMerFileEnable, ofdmChId)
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

		parsedOfdmDsMER, err := ParseRxMERFile(fileData)
		if err != nil {
			http.Error(w, fmt.Sprintf("Error parsing data: %v", err), http.StatusInternalServerError)
			return
		}
		allMeasurements = append(allMeasurements, parsedOfdmDsMER)
	}

	response := ModemOfdmMerResponse{
		ModemID:     modemID,
		OfdmMerData: allMeasurements,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}
func ParseRxMERFile(data []byte) (OfdmRxMERData, error) {
	reader := bytes.NewReader(data)

	var header struct {
		FileType                 uint32
		MajorVersion             uint8
		MinorVersion             uint8
		CaptureTime              uint32
		DSChannelID              uint8
		MacAddressRaw            [6]byte
		SubcarrierZeroFreqHz     uint32
		FirstActiveSubcarrierIdx uint16
		SubcarrierSpacingKHz     uint8
		RxMERDataLength          uint32
	}

	// Parse the header
	if err := binary.Read(reader, binary.BigEndian, &header); err != nil {
		return OfdmRxMERData{}, fmt.Errorf("failed to parse header: %w", err)
	}

	if header.FileType != 0x504E4E04 {
		return OfdmRxMERData{}, fmt.Errorf("unexpected file type")
	}

	// Validate RxMER data length
	const MaxSubcarriers = 7600 // (192MHz-2x1MHz) / 0.025MHz ) = 7600
	if header.RxMERDataLength > MaxSubcarriers {
		return OfdmRxMERData{}, fmt.Errorf("subcarrier count (%d) exceeds maximum allowed (%d)", header.RxMERDataLength, MaxSubcarriers)
	}

	// Read RxMER values
	subcarriers := make([]byte, header.RxMERDataLength)
	readBytes, err := reader.Read(subcarriers)
	if err != nil || readBytes < int(header.RxMERDataLength) {
		return OfdmRxMERData{}, fmt.Errorf("unexpected EOF: read %d bytes, expected %d", readBytes, header.RxMERDataLength)
	}

	// Process RxMER values (skip 0xFF = not measurable, per CM-OSSIv3.1 s7.3.2.5)
	rxmerPoints := make([]OfdmRxMERPoint, 0, header.RxMERDataLength)
	rxmerValues := make([]float64, 0, header.RxMERDataLength)
	sc0freqinkhz := float64(header.SubcarrierZeroFreqHz) / 1e3 // convert Subcarrier zero Frequency to kHz
	var sumRxMER float64
	for i, value := range subcarriers {
		if value == 0xFF {
			continue
		}
		rxmer := float32(value) / 4.0 // quarter-dB steps
		if rxmer < 0 {
			rxmer = 0
		} else if rxmer > 63.5 {
			rxmer = 63.5
		}
		subcarrierId := uint16(header.FirstActiveSubcarrierIdx) + uint16(i)
		scFreq := float32(float64(subcarrierId)*float64(header.SubcarrierSpacingKHz)+sc0freqinkhz) / 1e3 // convert to MHz

		rxmerPoints = append(rxmerPoints, OfdmRxMERPoint{
			SubcarrierIndex: subcarrierId,
			ScFreq:          scFreq,
			RxMER:           rxmer,
		})
		rxmerValues = append(rxmerValues, float64(rxmer))
		sumRxMER += float64(rxmer)
	}

	if len(rxmerValues) == 0 {
		return OfdmRxMERData{}, fmt.Errorf("no measurable RxMER values")
	}

	rxmerMean := float32(sumRxMER / float64(len(rxmerValues)))
	var varianceSum float64
	for _, rxmer := range rxmerValues {
		varianceSum += (rxmer - float64(rxmerMean)) * (rxmer - float64(rxmerMean))
	}
	rxmerStdDev := float32(math.Sqrt(varianceSum / float64(len(rxmerValues))))
	sort.Float64s(rxmerValues)
	rxmerPercentile01 := float32(rxmerValues[int(float64(len(rxmerValues))*0.001)])
	rxmerPercentile5 := float32(rxmerValues[int(float64(len(rxmerValues))*0.05)])

	// Construct and return the result
	return OfdmRxMERData{
		CaptureTime:              header.CaptureTime,
		DSChannelID:              header.DSChannelID,
		CMMACAddress:             net.HardwareAddr(header.MacAddressRaw[:]).String(),
		SubcarrierZeroFreqMHz:    (header.SubcarrierZeroFreqHz) / 1e6,
		FirstActiveSubcarrierIdx: header.FirstActiveSubcarrierIdx,
		SubcarrierSpacingKHz:     header.SubcarrierSpacingKHz,
		RxMERPoints:              rxmerPoints,
		RxMERMean:                rxmerMean,
		RxMERStdDev:              rxmerStdDev,
		RxMERPercentile01:        rxmerPercentile01,
		RxMERPercentile5:         rxmerPercentile5,
	}, nil
}
