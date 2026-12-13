package modem

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

type ComplexPoint struct {
	Real int16 `json:"real"`
	Imag int16 `json:"imag"`
}

type OfdmConstellationData struct {
	CaptureTime          uint32         `json:"capture_time"`
	DSChannelID          uint8          `json:"ds_channel_id"`
	CMMACAddress         string         `json:"cm_mac_address"`
	SubcarrierZeroFreqHz uint32         `json:"subcarrier_zero_frequency_hz"`
	ModulationOrder      uint16         `json:"modulation_order"`
	NumSampleSymbols     uint16         `json:"num_sample_symbols"`
	SubcarrierSpacingKHz uint8          `json:"subcarrier_spacing_khz"`
	ConstellationPoints  []ComplexPoint `json:"constellation_points"`
}
type ModemOfdmConstellationResponse struct {
	ModemID               string                  `json:"modem_id"`
	OfdmConstellationData []OfdmConstellationData `json:"OfdmConstellationData"`
}

// ModemOfdmConst
func ModemOfdmConstHandler(w http.ResponseWriter, r *http.Request, modemID string) {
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

	err = snmpClient.Walk(mib.DocsPnmCmDsConstDispTrigEnable, walkFunc)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to perform SNMP walk: %v", err), http.StatusInternalServerError)
		return
	}

	if len(ofdmChannelIDs) == 0 {
		http.Error(w, "No OFDM channels found", http.StatusInternalServerError)
		return
	}

	// Prepare to collect data for each OFDM channel
	var allMeasurements []OfdmConstellationData
	encodedIP, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error encoding IP address: %v", err), http.StatusInternalServerError)
		return
	}

	for _, ofdmChId := range ofdmChannelIDs {
		// Generate a timestamp in the desired format
		timestamp := time.Now().Format("060102_150405")
		// Genrerate Filename
		fileName := fmt.Sprintf("PNMDSConDisp_%s_of%d_%s", modemID, ofdmChId, timestamp)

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
			{mib.DocsPnmCmDsConstDispNumSampleSymb, uint32(8192), gosnmp.Gauge32},
			{mib.DocsPnmCmDsConstDispModOrderOffset, uint32(2), gosnmp.Gauge32},
			{fmt.Sprintf("%s.%d", mib.DocsPnmCmDsConstDispFileName, ofdmChId), fileName, gosnmp.OctetString},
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
		enableOid := fmt.Sprintf("%s.%d", mib.DocsPnmCmDsConstDispTrigEnable, ofdmChId)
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
		parsedOfdmDsConstellation, err := parseDSConstellation(fileData)
		if err != nil {
			http.Error(w, fmt.Sprintf("Error parsing data: %v", err), http.StatusInternalServerError)
			return
		}
		// fmt.Println(parsedOfdmDsConstellation) // Debug parsing
		allMeasurements = append(allMeasurements, parsedOfdmDsConstellation)
	}

	response := ModemOfdmConstellationResponse{
		ModemID:               modemID,
		OfdmConstellationData: allMeasurements,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, fmt.Sprintf("Failed to send response: %v", err), http.StatusInternalServerError)
	}
}

// Function to parse the DS Constellation data from raw byte input
func parseDSConstellation(data []byte) (OfdmConstellationData, error) {
	buffer := bytes.NewBuffer(data)
	var header struct {
		FileType               uint32
		MajorVersion           uint8
		MinorVersion           uint8
		CaptureTime            uint32
		DSChannelID            uint8
		CMMACAddress           [6]byte
		SubcarrierZeroFreqHz   uint32
		ModulationOrder        uint16
		NumSampleSymbols       uint16
		SubcarrierSpacingKHz   uint8
		DisplayDataLengthBytes uint32
	}

	if err := binary.Read(buffer, binary.BigEndian, &header.FileType); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read file type: %w", err)
	}
	if header.FileType != 0x504E4E03 {
		return OfdmConstellationData{}, fmt.Errorf("unexpected file type")
	}

	if err := binary.Read(buffer, binary.BigEndian, &header.MajorVersion); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read major version: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.MinorVersion); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read minor version: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.CaptureTime); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read capture time: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.DSChannelID); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read DS channel ID: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.CMMACAddress); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read CM MAC address: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.SubcarrierZeroFreqHz); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read subcarrier zero frequency: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.ModulationOrder); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read modulation order: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.NumSampleSymbols); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read number of sample symbols: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.SubcarrierSpacingKHz); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read subcarrier spacing: %w", err)
	}
	if err := binary.Read(buffer, binary.BigEndian, &header.DisplayDataLengthBytes); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("failed to read display data length: %w", err)
	}

	constellationPoints := make([]ComplexPoint, 0, header.NumSampleSymbols)
	for i := 0; i < int(header.DisplayDataLengthBytes)/4; i++ {
		var real, imag int16
		if err := binary.Read(buffer, binary.BigEndian, &real); err != nil {
			return OfdmConstellationData{}, fmt.Errorf("failed to read real part of point: %w", err)
		}
		if err := binary.Read(buffer, binary.BigEndian, &imag); err != nil {
			return OfdmConstellationData{}, fmt.Errorf("failed to read imaginary part of point: %w", err)
		}
		constellationPoints = append(constellationPoints, ComplexPoint{Real: real, Imag: imag})
	}

	return OfdmConstellationData{
		CaptureTime:          header.CaptureTime,
		DSChannelID:          header.DSChannelID,
		CMMACAddress:         hex.EncodeToString(header.CMMACAddress[:]),
		SubcarrierZeroFreqHz: header.SubcarrierZeroFreqHz,
		ModulationOrder:      header.ModulationOrder,
		NumSampleSymbols:     header.NumSampleSymbols,
		SubcarrierSpacingKHz: header.SubcarrierSpacingKHz,
		ConstellationPoints:  constellationPoints,
	}, nil
}
