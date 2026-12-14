package snmp

import (
	"errors"
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

// echo answers every requested OID with an integer, in request order.
func echo(req *gosnmp.SnmpPacket) []gosnmp.SnmpPDU {
	out := make([]gosnmp.SnmpPDU, len(req.Variables))
	for i, v := range req.Variables {
		out[i] = gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.Integer, Value: i + 1}
	}
	return out
}

var twoOIDs = []string{".1.3.6.1.2.1.1.3.0", "1.3.6.1.2.1.1.7.0"} // second without the leading dot

func TestSNMPMultiGet(t *testing.T) {
	t.Run("ok, one instance missing", func(t *testing.T) {
		c := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			v := echo(req)
			v[1] = gosnmp.SnmpPDU{Name: v[1].Name, Type: gosnmp.NoSuchInstance}
			return &gosnmp.SnmpPacket{Variables: v}
		})
		got, err := SNMPBulkGet(c, twoOIDs)
		if err != nil || len(got) != 2 || got[0].Value != 1 || got[1].Type != gosnmp.NoSuchInstance {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	for _, c := range []struct {
		name    string
		respond func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket
		want    string
	}{
		{"error status with bindings", func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			return &gosnmp.SnmpPacket{Variables: echo(req), Error: gosnmp.GenErr, ErrorIndex: 1}
		}, "GenErr"},
		{"tooBig without bindings", func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			return &gosnmp.SnmpPacket{Error: gosnmp.TooBig}
		}, "TooBig"},
		{"binding missing", func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			return &gosnmp.SnmpPacket{Variables: echo(req)[:1]}
		}, "1 bindings for 2 OIDs"},
		{"wrong OID", func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			v := echo(req)
			v[0], v[1] = v[1], v[0]
			return &gosnmp.SnmpPacket{Variables: v}
		}, "binding 1 is"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := SNMPBulkGet(snmptest.New(t, c.respond), twoOIDs)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("want an error containing %q, got %v (%+v)", c.want, err, got)
			}
		})
	}
}

// An error status with bindings (e.g. an agent echoing the request) is a failure, not a value.
func TestSNMPGetErrorStatus(t *testing.T) {
	c := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		return &gosnmp.SnmpPacket{Variables: echo(req), Error: gosnmp.GenErr, ErrorIndex: 1}
	})
	if res, err := SNMPGet(c, twoOIDs[0]); err == nil || !strings.Contains(err.Error(), "GenErr") {
		t.Errorf("want the error status, got %v (%+v)", err, res)
	}
}

func TestSetConfirmation(t *testing.T) {
	for _, tc := range []struct {
		status   gosnmp.SNMPError
		rejected bool
	}{{gosnmp.InconsistentValue, true}, {gosnmp.NoError, false}} {
		c := snmptest.NewWritable(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			req.Error = tc.status
			req.Variables[0].Name = twoOIDs[1]
			return req
		})
		c.Retries = 2
		err := SetOnce(c, twoOIDs[0], 1)
		if err == nil || errors.Is(err, ErrSetRejected) != tc.rejected || c.Retries != 2 {
			t.Fatal(tc, err)
		}
	}
}
