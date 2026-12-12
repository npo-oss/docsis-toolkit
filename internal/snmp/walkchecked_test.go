package snmp

import (
	"fmt"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

const walkBase = ".1.3.6.1.4.1.9999.1"

func TestSNMPWalkChecked(t *testing.T) {
	row := func(i int) gosnmp.SnmpPDU {
		return gosnmp.SnmpPDU{Name: fmt.Sprintf("%s.%d", walkBase, i), Type: gosnmp.Integer, Value: i}
	}
	end := gosnmp.SnmpPDU{Name: ".1.3.6.1.4.1.9999.2", Type: gosnmp.Integer, Value: 1}
	for _, tc := range []struct {
		name  string
		first gosnmp.SnmpPacket
		count int
		fail  bool
	}{
		{"empty", gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{end}}, 0, false},
		{"multiple packets", gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{row(9), row(10)}}, 3, false},
		{"refused", gosnmp.SnmpPacket{Error: gosnmp.GenErr}, 0, true},
		{"repeated OID", gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{row(9), row(9)}}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
				if req.Variables[0].Name == walkBase {
					return &tc.first
				}
				return &gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{row(11), end}}
			})
			got, err := SNMPWalkChecked(client, walkBase)
			if (err != nil) != tc.fail || len(got) != tc.count {
				t.Fatalf("rows %v, error %v", got, err)
			}
		})
	}
}
