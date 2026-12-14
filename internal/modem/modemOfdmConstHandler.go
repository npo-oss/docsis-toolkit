package modem

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/mib"
)

type ComplexPoint struct {
	Real int16 `json:"real"`
	Imag int16 `json:"imag"`
}

type OfdmConstellationData struct {
	CaptureTime          uint32         `json:"capture_time_unix_s"`
	DSChannelID          uint8          `json:"ds_channel_id"`
	CMMACAddress         string         `json:"cm_mac"`
	SubcarrierZeroFreqHz uint32         `json:"subcarrier_zero_frequency_hz"`
	ModulationOrder      uint16         `json:"modulation_order"`
	NumSampleSymbols     uint16         `json:"num_sample_symbols"`
	SubcarrierSpacingKHz uint8          `json:"subcarrier_spacing_khz"`
	ConstellationPoints  []ComplexPoint `json:"constellation_points"`
}

func ModemOfdmConstHandler(w http.ResponseWriter, r *http.Request, id string, offset int) {
	downstreamCapture(w, r, id, mib.DocsPnmCmDsConstDispTrigEnable, mib.DocsPnmCmDsConstDispFileName, "PNMDSConDisp_", &offset, parseDSConstellation)
}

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

	if err := binary.Read(buffer, binary.BigEndian, &header); err != nil {
		return OfdmConstellationData{}, fmt.Errorf("truncated constellation header")
	}
	if header.FileType != 0x504E4E03 || header.MajorVersion != 1 {
		return OfdmConstellationData{}, fmt.Errorf("unexpected constellation file type or version")
	}
	if header.NumSampleSymbols == 0 {
		return OfdmConstellationData{}, fmt.Errorf("no constellation samples for the selected order")
	}
	if header.DisplayDataLengthBytes != 4*uint32(header.NumSampleSymbols) || buffer.Len() != int(header.DisplayDataLengthBytes) {
		return OfdmConstellationData{}, fmt.Errorf("invalid constellation sample count or payload length")
	}
	points := make([]ComplexPoint, header.NumSampleSymbols)
	if err := binary.Read(buffer, binary.BigEndian, points); err != nil {
		return OfdmConstellationData{}, err
	}

	return OfdmConstellationData{
		CaptureTime:          header.CaptureTime,
		DSChannelID:          header.DSChannelID,
		CMMACAddress:         parseMAC(header.CMMACAddress[:]),
		SubcarrierZeroFreqHz: header.SubcarrierZeroFreqHz,
		ModulationOrder:      header.ModulationOrder,
		NumSampleSymbols:     header.NumSampleSymbols,
		SubcarrierSpacingKHz: header.SubcarrierSpacingKHz,
		ConstellationPoints:  points,
	}, nil
}
