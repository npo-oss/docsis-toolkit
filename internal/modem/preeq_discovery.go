package modem

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// discovery is what the reads before a capture found: the channels to capture (code 200, ifIndexes),
// nothing to capture (code 200, reason), or a failure (code 502/503, reason).
type discovery struct {
	code      int
	reason    string
	ifIndexes []int
}

// pnmStatusNames are the values of docsPnmCmCtlStatus (its own INTEGER enumeration in DOCS-PNM-MIB).
var pnmStatusNames = map[int]string{1: "other", 2: "ready", 3: "testInProgress", 4: "tempReject"}

// pnmReady reads docsPnmCmCtlStatus: ok, or the discovery answer (no PNM support, not ready, failure).
func pnmReady(c *gosnmp.GoSNMP) (discovery, bool) {
	resp, err := snmp.SNMPGet(c, mib.DocsPnmCmCtlStatus)
	if err != nil {
		return discovery{code: http.StatusBadGateway, reason: fmt.Sprintf("PNM status not readable: %v", err)}, false
	}
	v := resp.Variables[0]
	switch v.Type {
	case gosnmp.NoSuchObject, gosnmp.NoSuchInstance:
		return discovery{code: http.StatusOK, reason: "PNM status not available (docsPnmCmCtlStatus missing, typically a DOCSIS 3.0 modem)"}, false
	}
	n, ok := v.Value.(int)
	if !ok {
		return discovery{code: http.StatusBadGateway, reason: fmt.Sprintf("PNM status has unexpected type %v", v.Type)}, false
	}
	name, known := pnmStatusNames[n]
	if !known {
		return discovery{code: http.StatusBadGateway, reason: fmt.Sprintf("PNM status invalid (docsPnmCmCtlStatus %d)", n)}, false
	}
	if n != 2 {
		return discovery{code: http.StatusServiceUnavailable, reason: fmt.Sprintf("PNM not ready (docsPnmCmCtlStatus %s), try again", name)}, false
	}
	return discovery{}, true
}

// Each column is indexed by exactly one positive ifIndex. Reject malformed
// rows before using the index to construct capture SETs.
func discoverChannels(c *gosnmp.GoSNMP, column string, wanted int, kind string) discovery {
	rows, err := snmp.SNMPWalkChecked(c, column)
	if err != nil {
		return discovery{code: http.StatusBadGateway, reason: fmt.Sprintf("%s channel list not readable: %v", kind, err)}
	}
	d := discovery{code: http.StatusOK}
	for _, pdu := range rows {
		suffix := strings.TrimPrefix(pdu.Name, ".")
		idx, err := strconv.ParseInt(strings.TrimPrefix(suffix, strings.TrimPrefix(column, ".")+"."), 10, 32)
		v, ok := pdu.Value.(int)
		if err != nil || idx <= 0 || !ok || (column == mib.DocsIf31CmUsOfdmaChanPreEqEnabled && v != 1 && v != 2) {
			return discovery{code: http.StatusBadGateway, reason: fmt.Sprintf("invalid %s channel row %s", kind, pdu.Name)}
		}
		if v == wanted {
			d.ifIndexes = append(d.ifIndexes, int(idx))
		}
	}
	if len(d.ifIndexes) == 0 {
		d.reason = "no eligible " + kind + " upstream channel"
	}
	return d
}
