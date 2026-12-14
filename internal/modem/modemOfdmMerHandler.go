package modem

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
	"sort"

	"github.com/npo-oss/docsis-toolkit/internal/mib"
)

type OfdmRxMERPoint struct {
	SubcarrierIndex uint16  `json:"index"`
	ScFreq          float32 `json:"mhz"`
	RxMER           float32 `json:"mer_db"`
}

type OfdmRxMERData struct {
	CaptureTime              uint32           `json:"capture_time_unix_s"`
	DSChannelID              uint8            `json:"channel_id"`
	CMMACAddress             string           `json:"cm_mac"`
	SubcarrierZeroFreqMHz    float64          `json:"subcarrier_zero_frequency_mhz"`
	FirstActiveSubcarrierIdx uint16           `json:"first_active_subcarrier_index"`
	SubcarrierSpacingKHz     uint8            `json:"subcarrier_spacing_khz"`
	RxMERDataLength          uint32           `json:"ofdm_rxmer_data_length"`
	RxMERPoints              []OfdmRxMERPoint `json:"ofdm_rxmer_points"`
	RxMERMean                float32          `json:"ofdm_rxmer_mean_db"`
	RxMERStdDev              float32          `json:"ofdm_rxmer_std_dev_db"`
	RxMERPercentile01        float32          `json:"ofdm_rxmer_percentile_0p1_db"`
	RxMERPercentile5         float32          `json:"ofdm_rxmer_percentile_5_db"`
}

func ModemOfdmMerHandler(w http.ResponseWriter, r *http.Request, id string) {
	downstreamCapture(w, r, id, mib.DocsPnmCmDsOfdmRxMerFileEnable, mib.DocsPnmCmDsOfdmRxMerFileName, "PNMDsMer_", nil, ParseRxMERFile)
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

	if header.FileType != 0x504E4E04 || header.MajorVersion != 1 {
		return OfdmRxMERData{}, fmt.Errorf("unexpected file type")
	}

	spacing := uint32(header.SubcarrierSpacingKHz)
	if (spacing != 25 && spacing != 50) || header.RxMERDataLength > 190000/spacing || uint32(header.FirstActiveSubcarrierIdx)+header.RxMERDataLength > 204800/spacing {
		return OfdmRxMERData{}, fmt.Errorf("invalid RxMER subcarrier range")
	}
	if int(header.RxMERDataLength) != reader.Len() {
		return OfdmRxMERData{}, fmt.Errorf("invalid RxMER payload length")
	}
	subcarriers := data[len(data)-reader.Len():]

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
		CMMACAddress:             parseMAC(header.MacAddressRaw[:]),
		SubcarrierZeroFreqMHz:    float64(header.SubcarrierZeroFreqHz) / 1e6,
		FirstActiveSubcarrierIdx: header.FirstActiveSubcarrierIdx,
		SubcarrierSpacingKHz:     header.SubcarrierSpacingKHz,
		RxMERDataLength:          header.RxMERDataLength,
		RxMERPoints:              rxmerPoints,
		RxMERMean:                rxmerMean,
		RxMERStdDev:              rxmerStdDev,
		RxMERPercentile01:        rxmerPercentile01,
		RxMERPercentile5:         rxmerPercentile5,
	}, nil
}
