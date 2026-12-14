package modem

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestSpectrumRejectsInvalidSNMPAmplitude(t *testing.T) {
	const centerFrequency = ".1.3.6.1.4.1.4491.2.1.20.1.35.1.2.100000000 "
	input := centerFrequency + strings.Repeat("00 ", 22) + "ZZ 00"
	if _, err := ParseSpectrumData(input); err == nil {
		t.Fatal("invalid amplitude was accepted")
	}
}

func TestSpectrumRejectsTruncatedBinaryPayload(t *testing.T) {
	data := make([]byte, 39)
	binary.BigEndian.PutUint32(data[:4], 0x504E4E09)
	binary.BigEndian.PutUint16(data[29:31], 2)
	binary.BigEndian.PutUint32(data[35:39], 4)
	if _, err := ParseSpectrumAnalysisFile(data); err == nil || !strings.Contains(err.Error(), "payload length") {
		t.Fatalf("unexpected error: %v", err)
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
	}{FileType: 0x504E4E09, ChannelID: 7, MAC: [6]byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF},
		First: 100e6, Last: 106e6, Span: 6e6, NumBins: 4, Length: 8 * 2}
	amplitudes := []int16{-150, -100, -50, 0, 50, 100, 150, 3275}

	var file bytes.Buffer
	binary.Write(&file, binary.BigEndian, header)
	binary.Write(&file, binary.BigEndian, amplitudes)

	got, err := ParseSpectrumAnalysisFile(file.Bytes())
	if err != nil {
		t.Fatal(err)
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
	if got.MacAddress != "aabbccddeeff" || got.ChannelID != 7 {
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
