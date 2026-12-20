package modem

import (
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

func TestEventTime(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		text  string // "" means null
		issue bool
	}{
		// RFC 2579 DateAndTime example: 1992-5-26,13:30:15.0,-4:0
		{"rfc example", []byte{0x07, 0xC8, 5, 26, 13, 30, 15, 0, '-', 4, 0}, "1992-05-26T13:30:15.0-04:00", true},
		{"with offset", []byte{0x07, 0xEA, 12, 15, 9, 5, 7, 3, '+', 1, 0}, "2026-12-15T09:05:07.3+01:00", false},
		{"local time", []byte{0x07, 0xEA, 12, 15, 9, 5, 7, 3}, "2026-12-15T09:05:07.3", false},
		{"startup date", []byte{0x07, 0xB2, 1, 1, 0, 0, 12, 0}, "1970-01-01T00:00:12.0", true},
		{"invalid month", []byte{0x07, 0xEA, 13, 15, 9, 5, 7, 3}, "2026-13-15T09:05:07.3", true},
		{"30 February", []byte{0x07, 0xEA, 2, 30, 9, 5, 7, 3}, "2026-02-30T09:05:07.3", true},
		{"leap day", []byte{0x07, 0xE8, 2, 29, 9, 5, 7, 3}, "2024-02-29T09:05:07.3", false},
		{"leap second", []byte{0x07, 0xE8, 12, 31, 23, 59, 60, 0}, "2024-12-31T23:59:60.0", false},
		{"invalid offset", []byte{0x07, 0xEA, 12, 15, 9, 5, 7, 3, 'x', 1, 0}, "2026-12-15T09:05:07.3", true},
		{"short", []byte{0x07, 0xEA, 12}, "", true},
		{"wrong type", 5, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := eventTime(&gosnmp.SnmpPDU{Value: tc.value})
			text := ""
			if got.Text != nil {
				text = *got.Text
			}
			if text != tc.text || (got.Issue != "") != tc.issue {
				t.Fatalf("got %q issue %q", text, got.Issue)
			}
		})
	}
	if eventTime(nil) != nil {
		t.Fatal("missing column must stay null")
	}
}

func TestBcmIndex(t *testing.T) {
	const reset = "1.3.6.1.4.1.4413.2.2.2.1.9.1.3.1.1.2"
	for _, tc := range []struct {
		index, eventType string
		occurrence       int
	}{
		{reset + ".7", reset, 7},
		{"17." + reset + ".7", reset, 7}, // SMIv2 length prefix
		{"17." + reset, "", 0},           // prefix does not match
		{"1.3", "", 0},
		{reset + ".0", "", 0},
		{reset + ".2147483647", reset, 2147483647},
		{reset + ".2147483648", "", 0}, // above Integer32
		{"1.3.x.4", "", 0},
	} {
		eventType, occurrence, ok := bcmIndex(tc.index)
		if eventType != tc.eventType || occurrence != tc.occurrence || ok != (tc.eventType != "") {
			t.Errorf("%s: got %q %d %v", tc.index, eventType, occurrence, ok)
		}
	}
}

// agent answers a GETBULK walk with rows, two per packet, then leaves the subtree. A GET gets the given
// type. Requests of the refused PDU type get genErr.
func agent(t *testing.T, rows []gosnmp.SnmpPDU, get gosnmp.Asn1BER, refuse gosnmp.PDUType) *gosnmp.GoSNMP {
	return snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		if req.PDUType == refuse {
			return &gosnmp.SnmpPacket{Error: gosnmp.GenErr}
		}
		name := req.Variables[0].Name
		if req.PDUType == gosnmp.GetRequest {
			return &gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{{Name: name, Type: get}}}
		}
		out := rows // the fixtures are in walk order: continue after the requested row
		for i, r := range rows {
			if r.Name == name {
				out = rows[i+1:]
			}
		}
		if len(out) > 2 {
			return &gosnmp.SnmpPacket{Variables: out[:2]}
		}
		return &gosnmp.SnmpPacket{Variables: append(append([]gosnmp.SnmpPDU{}, out...), gosnmp.SnmpPDU{Name: ".1.3.6.1.9", Type: gosnmp.Integer, Value: 0})}
	})
}

func TestReadCmEventLog(t *testing.T) {
	e := mib.DocsDevEventEntry
	when := []byte{0x07, 0xEA, 12, 15, 9, 5, 7, 3, '+', 1, 0}
	rows := []gosnmp.SnmpPDU{
		{Name: e + ".2.1", Type: gosnmp.OctetString, Value: when},
		{Name: e + ".3.1", Type: gosnmp.OctetString, Value: when},
		{Name: e + ".4.1", Type: gosnmp.Counter32, Value: uint(3)},
		{Name: e + ".5.1", Type: gosnmp.Integer, Value: 3},
		{Name: e + ".6.1", Type: gosnmp.Gauge32, Value: uint(82000200)},
		{Name: e + ".7.1", Type: gosnmp.OctetString, Value: []byte("No Ranging Response received - T3 time-out")},
	}
	events, reason, err := readCmEventLog(agent(t, rows, gosnmp.NoSuchInstance, 0))
	if err != nil || reason != "" || len(events) != 1 {
		t.Fatalf("events %+v reason %q err %v", events, reason, err)
	}
	ev := events[0]
	if ev.Index != 1 || *ev.Count != 3 || *ev.Level != 3 || *ev.EventID != 82000200 || *ev.LastTime.Text != "2026-12-15T09:05:07.3+01:00" || !strings.Contains(*ev.Text, "T3") {
		t.Fatalf("row %+v", ev)
	}

	for _, tc := range []struct {
		get    gosnmp.Asn1BER
		reason string
	}{
		{gosnmp.NoSuchInstance, ""},
		{gosnmp.NoSuchObject, "Not supported by this modem"},
		{gosnmp.Null, "No entries available"},
	} {
		events, reason, err := readCmEventLog(agent(t, nil, tc.get, 0))
		if err != nil || reason != tc.reason || events == nil || len(events) != 0 {
			t.Errorf("%v: events %v reason %q err %v", tc.get, events, reason, err)
		}
	}
	if _, _, err := readCmEventLog(agent(t, nil, 0, gosnmp.GetBulkRequest)); err == nil {
		t.Error("a refused walk must fail")
	}
	if _, _, err := readCmEventLog(agent(t, nil, 0, gosnmp.GetRequest)); err == nil {
		t.Error("a refused check of an empty log must fail")
	}
	if _, _, err := readCmEventLog(agent(t, []gosnmp.SnmpPDU{{Name: e + ".7.0", Type: gosnmp.OctetString, Value: []byte("x")}}, 0, 0)); err == nil {
		t.Error("index 0 must fail")
	}
}

func TestReadBcmEventLog(t *testing.T) {
	e := mib.BfcEventLogEntry
	const system, reset = "1.3.6.1.4.1.4413.2.2.2.1.9.1.3.1.1.1", "1.3.6.1.4.1.4413.2.2.2.1.9.1.3.1.1.2"
	rows := []gosnmp.SnmpPDU{
		{Name: e + ".3." + reset + ".1", Type: gosnmp.OctetString, Value: []byte{0x07, 0xEA, 12, 15, 9, 5, 7, 3}},
		{Name: e + ".4." + system + ".1", Type: gosnmp.OctetString, Value: []byte("System start")}, // same occurrence, other type
		{Name: e + ".4." + reset + ".1", Type: gosnmp.OctetString, Value: []byte("Reset reason: power on")},
		{Name: e + ".4." + reset + ".2", Type: gosnmp.OctetString, Value: []byte("Reset reason: watchdog")},
	}
	events, _, err := readBcmEventLog(agent(t, rows, gosnmp.NoSuchInstance, 0))
	if err != nil || len(events) != 3 {
		t.Fatalf("events %+v err %v", events, err)
	}
	first, other := events[0], events[1]
	if first.EventType != reset || first.Occurrence != 1 || *first.Time.Text != "2026-12-15T09:05:07.3" || *first.Text != "Reset reason: power on" {
		t.Fatalf("row %+v", first)
	}
	if other.EventType != system || other.Occurrence != 1 || other.Time != nil || *other.Text != "System start" {
		t.Fatalf("row %+v", other)
	}
}
