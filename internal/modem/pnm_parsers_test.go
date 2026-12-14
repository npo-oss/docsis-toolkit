package modem

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
)

func TestSpectrumSNMPAmplitude(t *testing.T) {
	setup := SpectrumSetup{FirstSegmentCenterFrequency: 100e6, LastSegmentCenterFrequency: 100e6, SegmentFrequencySpan: 6e6, NumBinsPerSegment: 2}
	b := make([]byte, 24)
	binary.BigEndian.PutUint32(b, 100e6)
	binary.BigEndian.PutUint32(b[4:], 6e6)
	binary.BigEndian.PutUint32(b[8:], 2)
	binary.BigEndian.PutUint16(b[20:], 0xff6a)
	pdu := gosnmp.SnmpPDU{Name: mib.DocsIf3CmSpectrumAnalysisMeasAmplitudeData + ".100000000", Type: gosnmp.OctetString, Value: b}
	d, err := parseSpectrumRows([]gosnmp.SnmpPDU{pdu}, setup)
	if err != nil || len(d.BinAmplitudeData) != 2 || d.BinAmplitudeData[0] != (SpectrumData{97, -1.5}) || d.BinAmplitudeData[1] != (SpectrumData{103, 0}) {
		t.Fatal(d, err)
	}
	for _, value := range []any{b[:23], b[:19], 42} {
		pdu.Value = value
		if _, err := parseSpectrumRows([]gosnmp.SnmpPDU{pdu}, setup); err == nil {
			t.Fatal("accepted malformed amplitude")
		}
	}
}

func TestConstellationSamples(t *testing.T) {
	b := make([]byte, 34)
	binary.BigEndian.PutUint32(b, 0x504E4E03)
	b[4], b[10], b[22], b[24], b[25], b[29] = 1, 195, 5, 1, 50, 4
	b[30], b[31], b[33] = 255, 254, 3
	d, err := parseDSConstellation(b)
	if err != nil || d.ModulationOrder != 5 || len(d.ConstellationPoints) != 1 || d.ConstellationPoints[0] != (ComplexPoint{-2, 3}) {
		t.Fatal(d, err)
	}
	for _, v := range [][]byte{b[:29], b[:33], append(b, 0)} {
		if _, err := parseDSConstellation(v); err == nil {
			t.Fatal("accepted invalid payload")
		}
	}
	b[24] = 2
	if _, err := parseDSConstellation(b); err == nil {
		t.Fatal("sample count mismatch")
	}
	b[24], b[29] = 0, 0
	if _, err := parseDSConstellation(b[:30]); err == nil {
		t.Fatal("accepted empty capture")
	}
}

func TestSpectrumFileBounds(t *testing.T) {
	// Two bins per segment. A second segment starts at 106 MHz.
	for _, tc := range []struct {
		major   byte
		last    uint32
		length  uint32
		payload int
		wantOK  bool
	}{
		{1, 100e6, 4, 4, true},
		{2, 100e6, 4, 4, false},
		{1, 94e6, 4, 4, false},
		{1, 100e6, 4, 2, false},
		{1, 100e6, 3, 3, false},
		{1, 100e6, 6, 6, false},
		{1, 106e6, 6, 6, true},
	} {
		data := make([]byte, 39+tc.payload)
		binary.BigEndian.PutUint32(data, 0x504E4E09)
		data[4] = tc.major
		binary.BigEndian.PutUint32(data[17:], 100e6)
		binary.BigEndian.PutUint32(data[21:], tc.last)
		binary.BigEndian.PutUint32(data[25:], 6e6)
		binary.BigEndian.PutUint16(data[29:], 2)
		binary.BigEndian.PutUint32(data[35:], tc.length)
		got, err := ParseSpectrumAnalysisFile(data)
		if (err == nil) != tc.wantOK || err == nil && len(got.BinAmplitudeData) != tc.payload/2 {
			t.Errorf("%+v: %d bins, %v", tc, len(got.BinAmplitudeData), err)
		}
	}
}

func TestOfdmaPreEqRejectsTruncatedCapture(t *testing.T) {
	data := make([]byte, 34)
	binary.BigEndian.PutUint32(data[:4], 0x504E4E06)
	data[4], data[29] = 1, 50
	binary.BigEndian.PutUint32(data[30:], 4)
	for _, truncated := range [][]byte{data[:33], data} {
		if _, err := parseOfdmaPreEq(truncated, 0); err == nil {
			t.Fatal("truncated capture was accepted")
		}
	}
}

func TestSpectrumParsesValidBinaryFile(t *testing.T) {
	// 2 segments of 4 bins, centred on 100 and 106 MHz with a 6 MHz span: each segment
	// starts at centre - 3 MHz and its bins are span/(bins-1) = 2 MHz apart.
	header := struct {
		FileType           uint32
		Major, Minor       uint8
		CaptureTime        uint32
		ChannelID          uint8
		MAC                [6]byte
		First, Last, Span  uint32
		NumBins, ENBW, Win uint16
		Length             uint32
	}{FileType: 0x504E4E09, Major: 1, ChannelID: 7, MAC: [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF},
		First: 100e6, Last: 106e6, Span: 6e6, NumBins: 4, Length: 8 * 2}
	amplitudes := []int16{-150, -100, -50, 0, 50, 100, 150, 3275}

	var file bytes.Buffer
	binary.Write(&file, binary.BigEndian, header)
	binary.Write(&file, binary.BigEndian, amplitudes)

	got, err := ParseSpectrumAnalysisFile(file.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if b, err := json.Marshal(got); err != nil || !bytes.Contains(b, []byte(`"minor_version":0`)) {
		t.Fatal(string(b), err)
	}
	wantFreq := []float64{97, 99, 101, 103, 103, 105, 107, 109} // MHz
	if len(got.BinAmplitudeData) != len(wantFreq) {
		t.Fatalf("got %d bins, want %d", len(got.BinAmplitudeData), len(wantFreq))
	}
	for i, bin := range got.BinAmplitudeData {
		if bin.FrequencyMHz != wantFreq[i] || bin.AmplitudeDBmV != float64(amplitudes[i])/100 {
			t.Errorf("bin %d: got %.3f MHz %.2f dBmV, want %.3f MHz %.2f dBmV",
				i, bin.FrequencyMHz, bin.AmplitudeDBmV, wantFreq[i], float64(amplitudes[i])/100)
		}
	}
	if got.MacAddress != "AA:BB:CC:DD:EE:FF" || got.ChannelID != 7 {
		t.Errorf("header: mac %q channel %d", got.MacAddress, got.ChannelID)
	}
}

func TestParseSysDescrDetails(t *testing.T) {
	hw, vendor, sw, model := parseSysDescrDetails("DOCSIS 3.1 Cable Modem <<HW_REV: 1.0; VENDOR: Example; BOOTR: 2.4; SW_REV: 7.1.2; MODEL: CM-1000>>")
	if hw != "1.0" || vendor != "Example" || sw != "7.1.2" || model != "CM-1000" {
		t.Fatalf("got hw=%q vendor=%q sw=%q model=%q", hw, vendor, sw, model)
	}
	if hw, _, sw, _ := parseSysDescrDetails("no details here"); hw != "" || sw != "" {
		t.Fatalf("sysDescr without <<...>> returned hw=%q sw=%q", hw, sw)
	}
}

func TestRxMERGaps(t *testing.T) {
	data := make([]byte, 28)
	copy(data, "PNN\x04\x01")
	binary.BigEndian.PutUint32(data[17:], 100000500)
	data[22], data[23], data[27] = 1, 50, 3
	data = append(data, 0, 255, 161)
	got, err := ParseRxMERFile(data)
	if err != nil || len(got.RxMERPoints) != 2 || got.RxMERPoints[0].RxMER != 0 || got.RxMERPoints[1] != (OfdmRxMERPoint{3, 100.1505, 40.25}) || got.RxMERMean != 20.125 {
		t.Fatal(got, err)
	}
	if _, err := ParseRxMERFile(data[:30]); err == nil {
		t.Fatal("accepted truncated RxMER data")
	}
}
