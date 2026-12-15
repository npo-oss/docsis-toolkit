package modem

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

func TestConstellationIndexedControls(t *testing.T) {
	var samples, offset atomic.Bool
	c := snmptest.NewWritable(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		v := req.Variables[0]
		switch v.Name {
		case mib.DocsPnmCmDsConstDispNumSampleSymb + ".60":
			samples.Store(v.Value == uint(8192))
		case mib.DocsPnmCmDsConstDispModOrderOffset + ".60":
			offset.Store(v.Value == uint(3))
			req.Error = gosnmp.InconsistentValue
		case mib.DocsPnmBulkDestIpAddrType, mib.DocsPnmBulkDestIpAddr, mib.DocsPnmBulkDestPath, mib.DocsPnmBulkUploadControl:
		default:
			t.Error("unexpected SET", v.Name)
		}
		return req
	})
	_, err := uploadChannel(c, 60, []byte{127, 0, 0, 1}, mib.DocsPnmCmDsConstDispTrigEnable, mib.DocsPnmCmDsConstDispFileName, "test", new(3))
	if err == nil || !samples.Load() || !offset.Load() {
		t.Fatal(samples.Load(), offset.Load(), err)
	}
}

func TestLostTriggerReply(t *testing.T) {
	for _, tc := range []struct {
		name               string
		running, wantStops int
	}{
		{"ours", 1, 1}, {"other", 1, 0}, {"ours", 2, 0},
	} {
		var starts, stops atomic.Int32
		c := snmptest.NewWritable(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			v := req.Variables
			if req.PDUType == gosnmp.SetRequest {
				if v[0].Value == 1 {
					starts.Add(1)
					return nil
				}
				if v[0].Value != 2 {
					t.Error(v)
				}
				stops.Add(1)
			} else {
				v[0].Type, v[0].Value = gosnmp.Integer, tc.running
				v[1].Type, v[1].Value = gosnmp.OctetString, []byte(tc.name)
			}
			return req
		})
		c.Retries = 2
		c.Timeout = 100 * time.Millisecond
		ctx, cancel := context.WithTimeout(t.Context(), 70*time.Millisecond)
		c.Context = ctx
		_, err := captureFile(c, mib.DocsPnmCmDsConstDispTrigEnable+".60", mib.DocsPnmCmDsConstDispFileName+".60", "ours")
		cancel()
		if err == nil || starts.Load() != 1 || int(stops.Load()) != tc.wantStops {
			t.Fatalf("%v: starts %d stops %d, %v", tc, starts.Load(), stops.Load(), err)
		}
	}
}

func TestStatusKeepsDescriptionFields(t *testing.T) {
	c := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		for i, v := range req.Variables {
			v.Type = gosnmp.NoSuchInstance
			if v.Name == mib.SysDescr {
				v.Type = gosnmp.OctetString
				v.Value = []byte("CM <<MODEL: Lab; SW_REV: 1.0>>")
			}
			req.Variables[i] = v
		}
		return req
	})
	s, err := FetchModemStatus(c, "192.0.2.1")
	if err != nil || s.Model == nil || *s.Model != "Lab" || s.SWRev == nil || *s.SWRev != "1.0" || s.DocsDevMaxCpe != nil {
		t.Fatal(s, err)
	}
}

func TestMissingStatus(t *testing.T) {
	c := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		for i := range req.Variables {
			req.Variables[i].Type = gosnmp.NoSuchInstance
		}
		return req
	})
	if _, err := FetchModemStatus(c, "192.0.2.1"); err == nil {
		t.Fatal("accepted a response with no readings")
	}
}

// Broadcom modems reject every bulk destination SET shortly after a capture (#15).
func TestConfigureUploadSkipsUnchangedValues(t *testing.T) {
	c := snmptest.NewWritable(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		if req.PDUType == gosnmp.SetRequest {
			req.Error = gosnmp.InconsistentValue
			return req
		}
		values := []any{1, []byte{127, 0, 0, 1}, []byte{}, 3}
		types := []gosnmp.Asn1BER{gosnmp.Integer, gosnmp.OctetString, gosnmp.OctetString, gosnmp.Integer}
		for i := range req.Variables {
			req.Variables[i].Type, req.Variables[i].Value = types[i], values[i]
		}
		return req
	})
	if err := configureUpload(c, []byte{127, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
}
