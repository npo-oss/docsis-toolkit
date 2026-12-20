package snmp

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	// The form of a gosnmp decode error for a truncated OctetString.
	inner := fmt.Errorf("bytes: % x err: truncated (data 21 length 40)", []byte("T3 time-out, CM MAC"))
	err := redact(fmt.Errorf("walk: %w", inner))
	if strings.Contains(err.Error(), "54 33") || !strings.Contains(err.Error(), "truncated (data 21 length 40)") {
		t.Fatalf("got %q", err)
	}
	if !errors.Is(err, inner) {
		t.Fatal("redaction must keep the error chain")
	}
	if got := redact(errors.New("binding 1 is .1.3.6.1.2.1.69.1.5.8.1.7.12")).Error(); got != "binding 1 is .1.3.6.1.2.1.69.1.5.8.1.7.12" {
		t.Fatalf("OIDs must stay readable, got %q", got)
	}
}
