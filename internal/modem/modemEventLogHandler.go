package modem

import (
	"encoding/json"
	"fmt"
	"log/slog"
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
)

// EventTime is an SNMP DateAndTime as the modem reported it. Text is null when the value cannot be
// decoded; Issue explains a value that is undecodable, invalid or implausible.
type EventTime struct {
	Text  *string `json:"text"`
	Issue string  `json:"issue,omitempty"`
}

// CmEvent is one docsDevEventEntry row (RFC 4639). Missing columns are null.
type CmEvent struct {
	Index     int        `json:"index"`
	FirstTime *EventTime `json:"first_time"`
	LastTime  *EventTime `json:"last_time"`
	Count     *uint      `json:"count"`
	Level     *int       `json:"level"`
	EventID   *uint      `json:"event_id"`
	Text      *string    `json:"text"`
}

// BcmEvent is one bfcEventLogEntry row (BRCM-BFC-MGMT-MIB). The full index identifies the row:
// different event types can share an occurrence number.
type BcmEvent struct {
	Index      string     `json:"index"`
	EventType  string     `json:"event_type"`
	Occurrence int        `json:"occurrence"`
	Time       *EventTime `json:"time"`
	Text       *string    `json:"text"`
}

type EventLogResponse[T any] struct {
	ModemID     string `json:"modem_id"`
	Events      []T    `json:"events"`
	Unavailable string `json:"unavailable,omitempty"` // why the list is empty, unless the log is confirmed empty
}

// Event text is long: ten repetitions keep a GETBULK response within what modems answer.
const eventLogRepetitions = 10

func ModemCmEventLogHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	serveEventLog(w, r, modemID, "CM event log", readCmEventLog)
}

func ModemBcmEventLogHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	serveEventLog(w, r, modemID, "Broadcom event log", readBcmEventLog)
}

func serveEventLog[T any](w http.ResponseWriter, r *http.Request, modemID, name string, read func(*gosnmp.GoSNMP) ([]T, string, error)) {
	client, err := snmp.NewSNMPClient(modemID, &config.Config.Default, eventLogRepetitions)
	if err != nil {
		httpjson.Failure(w, 502, "Failed to connect to SNMP", err)
		return
	}
	defer client.Conn.Close()
	client.Context = r.Context()
	events, unavailable, err := read(client)
	if err != nil {
		// err names OIDs and statuses only; event text stays out of the log.
		httpjson.Failure(w, 502, name+" not readable", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(EventLogResponse[T]{ModemID: modemID, Events: events, Unavailable: unavailable}); err != nil {
		logging.Logger().Error("failed to encode event log response", slog.Any("err", err))
	}
}

func readCmEventLog(c *gosnmp.GoSNMP) ([]CmEvent, string, error) {
	order, rows, reason, err := walkLog(c, mib.DocsDevEventEntry, 2, 7)
	if err != nil || len(order) == 0 {
		return []CmEvent{}, reason, err
	}
	events := make([]CmEvent, 0, len(order))
	for _, index := range order {
		n, err := strconv.Atoi(index)
		if err != nil || n <= 0 {
			return nil, "", fmt.Errorf("invalid docsDevEventEntry index %q", index)
		}
		row := rows[index]
		events = append(events, CmEvent{Index: n, FirstTime: eventTime(row[2]), LastTime: eventTime(row[3]),
			Count: cell[uint](row[4]), Level: levelValue(row[5]), EventID: cell[uint](row[6]), Text: textValue(row[7])})
	}
	return events, "", nil
}

func readBcmEventLog(c *gosnmp.GoSNMP) ([]BcmEvent, string, error) {
	order, rows, reason, err := walkLog(c, mib.BfcEventLogEntry, 3, 4)
	if err != nil || len(order) == 0 {
		return []BcmEvent{}, reason, err
	}
	events := make([]BcmEvent, 0, len(order))
	for _, index := range order {
		eventType, occurrence, ok := bcmIndex(index)
		if !ok {
			return nil, "", fmt.Errorf("invalid bfcEventLogEntry index %q", index)
		}
		row := rows[index]
		events = append(events, BcmEvent{Index: index, EventType: eventType, Occurrence: occurrence,
			Time: eventTime(row[3]), Text: textValue(row[4])})
	}
	return events, "", nil
}

// walkLog reads columns first..last of a table entry and groups the cells by row index, in walk order.
// A refused, timed-out or non-advancing walk fails; a row missing a column keeps a gap. For an empty
// table it returns why the table is empty.
func walkLog(c *gosnmp.GoSNMP, entry string, first, last int) ([]string, map[string]map[int]*gosnmp.SnmpPDU, string, error) {
	pdus, err := snmp.SNMPWalkChecked(c, entry)
	if err != nil {
		return nil, nil, "", err
	}
	prefix := strings.TrimPrefix(entry, ".") + "."
	var order []string
	rows := map[string]map[int]*gosnmp.SnmpPDU{}
	for i := range pdus {
		col, index, ok := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(pdus[i].Name, "."), prefix), ".")
		n, err := strconv.Atoi(col)
		if !ok || err != nil || index == "" {
			return nil, nil, "", fmt.Errorf("invalid row OID %s", pdus[i].Name)
		}
		if n < first || n > last {
			continue
		}
		if rows[index] == nil {
			rows[index] = map[int]*gosnmp.SnmpPDU{}
			order = append(order, index)
		}
		rows[index][n] = &pdus[i]
	}
	if len(order) == 0 {
		reason, err := emptyReason(c, entry+".3.0") // column 3 is a DateAndTime in both tables
		return nil, nil, reason, err
	}
	return order, rows, "", nil
}

// emptyReason tells an empty log from an unsupported one: a GET of an instance that cannot exist returns
// noSuchInstance when the agent implements the table and noSuchObject when it does not (RFC 3416 §4.2.1).
// A failed GET is a failed read; any other answer leaves the reason unclear.
func emptyReason(c *gosnmp.GoSNMP, probe string) (string, error) {
	resp, err := snmp.SNMPGet(c, probe)
	if err != nil {
		return "", err
	}
	switch resp.Variables[0].Type {
	case gosnmp.NoSuchInstance:
		return "", nil
	case gosnmp.NoSuchObject:
		return "Not supported by this modem", nil
	}
	return "No entries available", nil
}

// bcmIndex splits a bfcEventLogEntry index {bfcEventId, bfcEventIndex}. Modems send the event type OID
// without the length prefix that SMIv2 requires for a non-IMPLIED OID index; both forms are accepted.
func bcmIndex(index string) (string, int, bool) {
	arcs := strings.Split(index, ".")
	for _, a := range arcs {
		if _, err := strconv.ParseUint(a, 10, 32); err != nil {
			return "", 0, false
		}
	}
	n := len(arcs)
	occurrence, err := strconv.ParseInt(arcs[n-1], 10, 32) // bfcEventIndex is Integer32 (1..2147483647)
	if n < 3 || err != nil || occurrence <= 0 {
		return "", 0, false
	}
	start := 0
	if lead, _ := strconv.Atoi(arcs[0]); lead > 2 { // an OID starts with 0, 1 or 2, so a larger first arc is a length
		if lead != n-2 {
			return "", 0, false
		}
		start = 1
	}
	return strings.Join(arcs[start:n-1], "."), int(occurrence), true
}

// eventTime decodes a DateAndTime (RFC 2579): 8 bytes local time, or 11 bytes with the UTC offset.
// Readable values stay visible with an issue; the text keeps the reported precision of 0.1 s.
func eventTime(pdu *gosnmp.SnmpPDU) *EventTime {
	if pdu == nil {
		return nil
	}
	b, ok := pdu.Value.([]byte)
	if !ok || (len(b) != 8 && len(b) != 11) {
		return &EventTime{Issue: "Undecodable DateAndTime"}
	}
	year := int(b[0])<<8 | int(b[1])
	text := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d.%d", year, b[2], b[3], b[4], b[5], b[6], b[7])
	t := &EventTime{Text: &text}
	switch {
	case b[2] < 1 || b[2] > 12 || b[4] > 23 || b[5] > 59 || b[6] > 60 || b[7] > 9 ||
		time.Date(year, time.Month(b[2]), int(b[3]), 0, 0, 0, 0, time.UTC).Day() != int(b[3]): // day 0, 32 or 30 February
		t.Issue = "Invalid date or time"
	case year < 2000:
		t.Issue = "Before 2000, the modem clock was probably not set"
	}
	if len(b) == 11 {
		if (b[8] != '+' && b[8] != '-') || b[9] > 14 || b[10] > 59 {
			if t.Issue == "" {
				t.Issue = "Invalid UTC offset, shown as modem local time"
			}
		} else {
			text += fmt.Sprintf("%c%02d:%02d", b[8], b[9], b[10])
		}
	}
	return t
}

// cell returns a column value of the expected type, or nil when it is missing or has another type.
func cell[T any](pdu *gosnmp.SnmpPDU) *T {
	if pdu == nil {
		return nil
	}
	v, ok := pdu.Value.(T)
	if !ok {
		return nil
	}
	return &v
}

// levelValue keeps the RFC 4639 priorities emergency(1) to debug(8).
func levelValue(pdu *gosnmp.SnmpPDU) *int {
	if v := cell[int](pdu); v != nil && *v >= 1 && *v <= 8 {
		return v
	}
	return nil
}

// textValue returns the text as a string; JSON encoding replaces invalid UTF-8.
func textValue(pdu *gosnmp.SnmpPDU) *string {
	b := cell[[]byte](pdu)
	if b == nil {
		return nil
	}
	s := string(*b)
	return &s
}
