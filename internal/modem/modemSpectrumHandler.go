package modem

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

// SpectrumData represents a single data point with frequency and amplitude
type SpectrumData struct {
	FrequencyMHz  float64 `json:"mhz"`
	AmplitudeDBmV float64 `json:"dbmv"`
}

// SpectrumResponse represents the JSON response for spectrum data
type SpectrumResponse struct {
	ModemID              string                 `json:"modem_id"`
	SpectrumAnalysisData []SpectrumAnalysisData `json:"spectrum_analysis_data"`
}

type SpectrumFileMetadata struct {
	FileType                     uint32 `json:"file_type"`
	MajorVersion                 uint8  `json:"major_version"`
	MinorVersion                 uint8  `json:"minor_version"`
	CaptureTime                  uint32 `json:"capture_time_unix_s"`
	ChannelID                    uint8  `json:"channel_id"`
	MacAddress                   string `json:"cm_mac"`
	EquivalentNoiseBandWidth     uint16 `json:"equivalent_noise_bandwidth"`
	LengthOfSpectrumAnalysisData uint32 `json:"length_of_spectrum_analysis_data"`
}

type SpectrumAnalysisData struct {
	*SpectrumFileMetadata
	FirstSegmentCenterFrequency uint32         `json:"first_segment_center_frequency_hz"`
	LastSegmentCenterFrequency  uint32         `json:"last_segment_center_frequency_hz"`
	SegmentFrequencySpan        uint32         `json:"segment_frequency_span_hz"`
	NumBinsPerSegment           uint16         `json:"num_bins_per_segment"`
	WindowFunction              uint16         `json:"window_function"`
	BinAmplitudeData            []SpectrumData `json:"spectrum_data"`
}

// SpectrumSetup holds tunable parameters for a capture
type SpectrumSetup struct {
	InactivityTimeout           int    `json:"inactivity_timeout_s"`
	FirstSegmentCenterFrequency uint32 `json:"first_segment_center_frequency_hz"`
	LastSegmentCenterFrequency  uint32 `json:"last_segment_center_frequency_hz"`
	SegmentFrequencySpan        uint32 `json:"segment_frequency_span_hz"`
	NumBinsPerSegment           uint32 `json:"num_bins_per_segment"`
	WindowFunction              int    `json:"window_function"`
	NumberOfAverages            uint   `json:"number_of_averages"`
}

// BulkRequest is the JSON structure expected from the client
type BulkRequest struct {
	SpectrumOptions
	Modems      []string `json:"modems"`
	Timeout     int      `json:"timeout_s"`
	Concurrency *int     `json:"concurrency"`
}
type SpectrumOptions struct {
	ForceTFTP bool          `json:"force_tftp"`
	Setup     SpectrumSetup `json:"setup"`
}

// BulkError describes a single modem failure.
// Reason is "offline", "unresolved", "timeout", "busy" (another PNM capture runs on the modem) or "failed".
type BulkError struct {
	ModemID string `json:"modem_id"`
	Reason  string `json:"reason"`
	Error   string `json:"error"`
}

// bulkSlots caps concurrent bulk captures across all requests; nil means unlimited.
var bulkSlots chan struct{}

// SetBulkConcurrency sets the server-wide bulk capture limit (docsis-toolkit.bulk-spectrum-concurrency).
// Call once at startup; n <= 0 means unlimited.
func SetBulkConcurrency(n int) {
	bulkSlots = nil
	if n > 0 {
		bulkSlots = make(chan struct{}, n)
	}
}

// BulkResponse is the final JSON returned to the client
type BulkResponse struct {
	Results []SpectrumResponse `json:"results"`
	Errors  []BulkError        `json:"errors"`
}

func ModemSpectrumHandler(w http.ResponseWriter, r *http.Request, id string, opts SpectrumOptions) {
	data, err := captureSpectrum(r.Context(), id, opts, false)
	if err != nil {
		status := 502
		if errors.Is(err, errPnmCaptureBusy) {
			status = 503
		} else if errors.Is(err, tftp.ErrTimeout) {
			status = 504
		}
		httpjson.Error(w, status, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(SpectrumResponse{ModemID: id, SpectrumAnalysisData: []SpectrumAnalysisData{data}})
}

func CaptureBulkSpectrum(ctx context.Context, id, addr string, opts SpectrumOptions) (SpectrumResponse, *BulkError) {
	if bulkSlots != nil {
		select {
		case bulkSlots <- struct{}{}:
			defer func() { <-bulkSlots }()
		case <-ctx.Done():
			return SpectrumResponse{}, &BulkError{ModemID: id, Reason: "timeout", Error: "Capture deadline reached"}
		}
	}
	data, err := captureSpectrum(ctx, addr, opts, true)
	if err != nil {
		reason := "failed"
		if errors.Is(err, errPnmCaptureBusy) {
			reason = "busy"
		} else if errors.Is(err, tftp.ErrTimeout) || ctx.Err() != nil {
			reason = "timeout"
		}
		return SpectrumResponse{}, &BulkError{ModemID: id, Reason: reason, Error: err.Error()}
	}
	return SpectrumResponse{ModemID: id, SpectrumAnalysisData: []SpectrumAnalysisData{data}}, nil
}

func captureSpectrum(ctx context.Context, addr string, opts SpectrumOptions, bulk bool) (SpectrumAnalysisData, error) {
	if ctx.Err() != nil {
		return SpectrumAnalysisData{}, ctx.Err()
	}
	release, ok := acquirePnmCapture(addr)
	if !ok {
		return SpectrumAnalysisData{}, errPnmCaptureBusy
	}
	defer release()
	c, err := snmp.NewSNMPWriteClient(addr, &config.Config.Default)
	if err != nil {
		logging.Logger().Error("SNMP connection failed", slog.Any("err", err))
		return SpectrumAnalysisData{}, errors.New("SNMP connection failed")
	}
	defer c.Conn.Close()
	c.Context = ctx
	if bulk {
		c.Retries = 1
		c.Timeout = 3 * time.Second
		c.ExponentialTimeout = false
		c.MaxRepetitions = 1
	}
	return GetSpectrumData(c, opts.ForceTFTP, opts.Setup)
}

func GetSpectrumData(c *gosnmp.GoSNMP, viaFile bool, setup SpectrumSetup) (SpectrumAnalysisData, error) {
	var zero SpectrumAnalysisData
	if err := snmp.SetOnce(c, mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 2); err != nil {
		return zero, errors.New("could not disable spectrum analysis")
	}
	if err := waitForSettings(c.Context, time.Second); err != nil {
		return zero, err
	}
	var name string
	if viaFile {
		ip, err := encodeIPv4Address(config.Config.DocsisToolkit.TFTPServer)
		if err != nil {
			return zero, errors.New("invalid upload destination")
		}
		if err := configureUpload(c, ip); err != nil {
			return zero, err
		}
		name = "PNMSpecAn_" + rand.Text()
	}
	settings := []struct {
		oid     string
		value   any
		asnType gosnmp.Asn1BER
	}{
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdInactivityTimeout, setup.InactivityTimeout, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdFirstSegmentCenterFrequency, setup.FirstSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdLastSegmentCenterFrequency, setup.LastSegmentCenterFrequency, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdSegmentFrequencySpan, setup.SegmentFrequencySpan, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumBinsPerSegment, setup.NumBinsPerSegment, gosnmp.Gauge32},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdWindowFunction, setup.WindowFunction, gosnmp.Integer},
		{mib.DocsIf3CmSpectrumAnalysisCtrlCmdNumberOfAverages, setup.NumberOfAverages, gosnmp.Gauge32},
	}
	for _, setting := range settings {
		if err := snmp.SNMPSet(c, setting.oid, setting.value, setting.asnType); err != nil {
			return zero, fmt.Errorf("could not configure %s", mib.NameForOID(setting.oid))
		}
	}
	if viaFile {
		if err := snmp.SNMPSet(c, mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileName, name, gosnmp.OctetString); err != nil {
			return zero, errors.New("could not set spectrum filename")
		}
	}
	// FileEnable requires the spectrum analyzer to be enabled first.
	if err := snmp.SetOnce(c, mib.DocsIf3CmSpectrumAnalysisCtrlCmdEnable, 1); err != nil {
		return zero, errors.New("could not enable spectrum analysis")
	}
	if err := waitForSettings(c.Context, 2*time.Second); err != nil {
		return zero, err
	}
	if viaFile {
		data, err := captureFile(c, mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileEnable, mib.DocsIf3CmSpectrumAnalysisCtrlCmdFileName, name)
		if err != nil {
			return zero, err
		}
		return ParseSpectrumAnalysisFile(data)
	}
	rows, err := snmp.SNMPWalk(c, mib.DocsIf3CmSpectrumAnalysisMeasAmplitudeData)
	if err != nil {
		return zero, errors.New("could not read spectrum measurements")
	}
	return parseSpectrumRows(rows, setup)
}

// Each DOCS-IF3-MIB AmplitudeData row describes its own segment. Missing rows must
// never widen neighbouring segments or make a single measured segment unusable.
func parseSpectrumRows(rows []gosnmp.SnmpPDU, setup SpectrumSetup) (SpectrumAnalysisData, error) {
	var result SpectrumAnalysisData
	for _, row := range rows {
		b, ok := row.Value.([]byte)
		if !ok || row.Type != gosnmp.OctetString || len(b) < 20 {
			return SpectrumAnalysisData{}, errors.New("missing spectrum header")
		}
		center := binary.BigEndian.Uint32(b)
		span := binary.BigEndian.Uint32(b[4:])
		bins := binary.BigEndian.Uint32(b[8:])
		suffix := strings.TrimPrefix(row.Name, mib.DocsIf3CmSpectrumAnalysisMeasAmplitudeData+".")
		index, err := strconv.ParseUint(suffix, 10, 32)
		if err != nil || index != uint64(center) || center <= result.LastSegmentCenterFrequency ||
			center < setup.FirstSegmentCenterFrequency || center > setup.LastSegmentCenterFrequency ||
			span != setup.SegmentFrequencySpan || bins != setup.NumBinsPerSegment ||
			bins < 2 || bins > 2048 || len(b) != 20+2*int(bins) {
			return SpectrumAnalysisData{}, errors.New("inconsistent spectrum segment or payload length")
		}
		if result.FirstSegmentCenterFrequency == 0 {
			result.FirstSegmentCenterFrequency = center
		}
		result.LastSegmentCenterFrequency = center
		result.SegmentFrequencySpan = span
		result.NumBinsPerSegment = uint16(bins)
		result.WindowFunction = uint16(setup.WindowFunction) // #nosec G115 -- validated 0..7
		start := float64(center) - float64(span)/2
		step := float64(span) / float64(bins-1)
		for i := range int(bins) {
			v := int16(binary.BigEndian.Uint16(b[20+2*i:])) // #nosec G115 -- signed two's complement
			result.BinAmplitudeData = append(result.BinAmplitudeData, SpectrumData{FrequencyMHz: (start + float64(i)*step) / 1e6, AmplitudeDBmV: float64(v) / 100})
		}
	}
	if len(rows) == 0 {
		return result, errors.New("no spectrum segments returned")
	}
	return result, nil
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
	if numBinsPerSegment < 2 || numBinsPerSegment > 2048 || header.SegmentFrequencySpan == 0 || header.LengthOfSpectrumAnalysisData == 0 || header.LengthOfSpectrumAnalysisData%(2*uint32(header.NumBinsPerSegment)) != 0 ||
		uint64(header.LengthOfSpectrumAnalysisData) != uint64(buffer.Len()) { // #nosec G115 -- Len() is never negative
		return SpectrumAnalysisData{}, fmt.Errorf("invalid spectrum bins or payload length")
	}
	numBins := int(header.LengthOfSpectrumAnalysisData / 2) // 2 bytes per amplitude value
	binSpacing := float64(header.SegmentFrequencySpan) / float64(numBinsPerSegment-1)
	firstFrequencyHz := float64(header.FirstSegmentCenterFrequency) - float64(header.SegmentFrequencySpan)/2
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
		SpectrumFileMetadata: &SpectrumFileMetadata{
			FileType:                     header.FileType,
			MajorVersion:                 header.MajorVersion,
			MinorVersion:                 header.MinorVersion,
			CaptureTime:                  header.CaptureTime,
			ChannelID:                    header.ChannelID,
			MacAddress:                   parseMAC(header.MacAddressRaw[:]),
			EquivalentNoiseBandWidth:     header.EquivalentNoiseBandWidth,
			LengthOfSpectrumAnalysisData: header.LengthOfSpectrumAnalysisData,
		},
		FirstSegmentCenterFrequency: header.FirstSegmentCenterFrequency,
		LastSegmentCenterFrequency:  header.LastSegmentCenterFrequency,
		SegmentFrequencySpan:        header.SegmentFrequencySpan,
		NumBinsPerSegment:           header.NumBinsPerSegment,
		WindowFunction:              header.WindowFunction,
		BinAmplitudeData:            binAmplitudeData,
	}, nil
}
