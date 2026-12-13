package modem

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

func requireNear(t *testing.T, got finiteFloat, want, tol float64) {
	t.Helper()
	if !(math.Abs(float64(got)-want) <= tol) {
		t.Fatalf("got %g, want %g ± %g", got, want, tol)
	}
}

func TestOfdmaSlopeAndRipple(t *testing.T) {
	// -6, 0, +6 dB over 100 kHz with the centre raised by 6 dB.
	d := emptyAnalysis("ofdma", 1)
	d.response([]complex128{0.5, 2, 2}, 10, 0.05, 0)
	a := d.Amplitude
	step := 20 * math.Log10(2)
	requireNear(t, a.SlopeDBPerMHz, step/0.05, 1e-8)
	requireNear(t, a.RipplePPDB, step, 1e-8)
	requireNear(t, a.RippleRMSDB, step*math.Sqrt(2)/3, 1e-8)
}

func TestOfdmaDiscovery(t *testing.T) {
	column := mib.DocsIf31CmUsOfdmaChanPreEqEnabled
	for _, tc := range []struct {
		suffix             string
		value, code, count int
	}{
		{".80", 1, 200, 1}, {".80", 2, 200, 0}, {".80", 0, 502, 0}, {".80.7", 1, 502, 0}, {".0", 1, 502, 0},
	} {
		c := snmptest.New(t, func(*gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			return &gosnmp.SnmpPacket{Variables: []gosnmp.SnmpPDU{
				{Name: column + tc.suffix, Type: gosnmp.Integer, Value: tc.value},
				{Name: column + tc.suffix, Type: gosnmp.EndOfMibView},
			}}
		})
		d := discoverChannels(c, column, 1, "OFDMA")
		if d.code != tc.code || len(d.ifIndexes) != tc.count {
			t.Errorf("%+v: %+v", tc, d)
		}
	}
}

func TestPnmReadiness(t *testing.T) {
	for _, tc := range []struct {
		typ   gosnmp.Asn1BER
		value any
		code  int
	}{
		{gosnmp.NoSuchObject, nil, 200}, {gosnmp.Integer, 3, 503}, {gosnmp.Integer, 7, 502}, {gosnmp.Integer, 2, 0},
	} {
		c := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
			req.Variables[0].Type, req.Variables[0].Value = tc.typ, tc.value
			return req
		})
		d, ready := pnmReady(c)
		if ready != (tc.code == 0) || d.code != tc.code {
			t.Errorf("%+v: %v, %v", tc, d, ready)
		}
	}
}

func TestCaptureBusy(t *testing.T) {
	release, ok := acquirePnmCapture("192.0.2.1")
	if !ok {
		t.Fatal("first capture blocked")
	}
	defer release()
	for _, handler := range []func(http.ResponseWriter, *http.Request, string){ModemOfdmaPreEqHandler, ModemOfdmConstHandler, ModemOfdmMerHandler} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/", nil), "::ffff:192.0.2.1")
		if w.Code != 503 {
			t.Fatalf("second capture status %d", w.Code)
		}
	}
}
