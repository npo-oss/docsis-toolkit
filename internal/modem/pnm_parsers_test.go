package modem

import (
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
	binary.BigEndian.PutUint32(data[:4], 1347308806)
	binary.BigEndian.PutUint32(data[30:], 4)
	for _, truncated := range [][]byte{data[:33], data} {
		if _, err := parseOfdmaPreEq(truncated, 0); err == nil {
			t.Fatal("truncated capture was accepted")
		}
	}
}
