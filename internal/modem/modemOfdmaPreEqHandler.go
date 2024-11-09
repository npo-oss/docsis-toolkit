package modem

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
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
}

type OfdmaPreEqMeasurementData struct {
	SubcarrierIndex int     `json:"i"`
	AmplitudeDBmV   float64 `json:"a"`
	Phase           float64 `json:"p"`
	Frequency       float64 `json:"f"` // Frequency in kHz for each SubcarrierIndex
}

type ModemOfdmaPreEqResponse struct {
	ModemID                   string           `json:"modem_id"`
	OfdmaPreEqMeasurementData []OfdmaPreEqData `json:"OfdmaPreEqData"`
}

// ModemOfdmaPreEqHandler handles requests to retrieve OFDMA Pre-Equalization data
func ModemOfdmaPreEqHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Initialize SNMP client
	snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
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
	if statusResponse.Variables[0].Value.(int) != 2 {
		http.Error(w, "Modem not ready", http.StatusInternalServerError)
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
		ofdmaTxPower := float64(txPowerResponse.Variables[0].Value.(uint)) / 4 // Divide by 4 as specified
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
			{mib.DocsPnmBulkDestPath, "/pnm/", gosnmp.OctetString},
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
		err = snmp.SNMPSet(snmpClient, enableOid, 1, gosnmp.Integer)
		if err != nil {
			http.Error(w, "Failed to enable file generation", http.StatusInternalServerError)
			return
		}

		//fileName := fmt.Sprintf("PNMUsPreEq_%s_oa%d", modemID, ofdmaChId) // old
		tftpServer := config.Config.DocsisToolkit.TFTPServer
		tftpMethod := config.Config.DocsisToolkit.TFTPMethod // New configuration option
		startTime := time.Now()
		var filePath string
		var fileData []byte

		switch tftpMethod {
		case "http":
			// HTTP Method: Try to download the file via HTTP
			for {
				filePath, err = downloadTftpFile(tftpServer, fileName)
				if err == nil {
					break // Exit the loop if download is successful
				}

				if time.Since(startTime) > 10*time.Second {
					http.Error(w, fmt.Sprintf("Error downloading file: %v", err), http.StatusInternalServerError)
					return
				}

				time.Sleep(100 * time.Millisecond)
			}

			// Read file data
			fileData, err = os.ReadFile(filePath)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to read file: %v", err), http.StatusInternalServerError)
				return
			}

		case "local":
			// Local Method: Check every 20ms if the file has been generated in the local directory
			localFilePath := fmt.Sprintf("./pnm/%s", fileName)
			for {
				if _, err := os.Stat(localFilePath); err == nil {
					filePath = localFilePath
					break
				}

				if time.Since(startTime) > 10*time.Second {
					http.Error(w, fmt.Sprintf("File not found in local directory after 10 seconds: %v", err), http.StatusInternalServerError)
					return
				}

				time.Sleep(20 * time.Millisecond)
			}

			// Read file data
			fileData, err = os.ReadFile(filePath)
			if err != nil {
				http.Error(w, fmt.Sprintf("Failed to read file: %v", err), http.StatusInternalServerError)
				return
			}

		case "internal":
			// Use the internal TFTP server to retrieve the file
			tftpTimeout := 100 * time.Second
			buffer, err := tftp.TFTPServerInstance.WaitForFile(fileName, tftpTimeout)
			if err != nil {
				http.Error(w, fmt.Sprintf("Error waiting for file on internal TFTP server: %v", err), http.StatusInternalServerError)
				return
			}
			fileData = buffer.Bytes() // Retrieve file data from buffer

		default:
			http.Error(w, "Invalid TFTPMethod configuration. Please use 'http', 'local', or 'internal'.", http.StatusInternalServerError)
			return
		}

		// Parse the file data, now including the Tx Power
		parsedOfdmaPreEq, err := parseOfdmaPreEq(fileData, ofdmaTxPower)
		if err != nil {
			http.Error(w, fmt.Sprintf("Error parsing data: %v", err), http.StatusInternalServerError)
			return
		}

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

	lenEqu := int(binary.BigEndian.Uint32(byteData[30:34])) / 4
	measurements := make([]OfdmaPreEqMeasurementData, lenEqu)

	for i := 0; i < lenEqu; i++ {
		tempX := int16(binary.BigEndian.Uint16(byteData[34+i*4 : 36+i*4]))
		x := float64(tempX) / math.Pow(2, 14)

		tempY := int16(binary.BigEndian.Uint16(byteData[36+i*4 : 38+i*4]))
		y := float64(tempY) / math.Pow(2, 14)

		// Adjust amplitude by adding ofdmaTxPower
		amplitude := (20 * math.Log10(math.Sqrt(x*x+y*y))) + ofdmaTxPower + 6 // + to align with expected amplitude
		phase := math.Atan2(y, x)

		subcarrierIndex := firstSC + i
		firstScFrequency := (float64(subcarrierIndex*spacing) + firstScFrequencyKHz) / 1000

		measurements[i] = OfdmaPreEqMeasurementData{
			SubcarrierIndex: subcarrierIndex,
			AmplitudeDBmV:   amplitude,
			Phase:           phase,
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

func downloadTftpFile(ipStr, fileName string) (string, error) {
	// Construct the URL to download the file
	url := fmt.Sprintf("http://%s/%s", ipStr, fileName)

	// Make the HTTP GET request
	response, err := http.Get(url)
	config.LogDebug("Get URL" + url)
	if err != nil {
		return "", fmt.Errorf("failed to download file from TFTP server: %v", err)
	}
	defer response.Body.Close()

	// Check if the HTTP status is OK
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected HTTP status: %s", response.Status)
	}

	// Create the destination directory if it doesn't exist
	destDir := "./pnm"
	if err := os.MkdirAll(destDir, os.ModePerm); err != nil {
		return "", fmt.Errorf("failed to create directory: %v", err)
	}

	// Construct the full path for the downloaded file
	fullPath := filepath.Join(destDir, fileName)

	// Create the file to save the downloaded content
	file, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %v", err)
	}
	defer file.Close()

	// Write the content to the file
	_, err = io.Copy(file, response.Body)
	if err != nil {
		return "", fmt.Errorf("failed to save file: %v", err)
	}

	// Return the full file path
	return fullPath, nil
}
