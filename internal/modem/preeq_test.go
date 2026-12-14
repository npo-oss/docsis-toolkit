package modem

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"math/cmplx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosnmp/gosnmp"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/snmp/snmptest"
)

func requireNear(t *testing.T, got finiteFloat, want, tol float64) {
	t.Helper()
	if !(math.Abs(float64(got)-want) <= tol) {
		t.Fatalf("got %g, want %g ± %g", got, want, tol)
	}
}

func TestAtdmaChannel(t *testing.T) {
	data := []byte{2, 1, 3, 0, 0, 0, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0}
	row := []gosnmp.SnmpPDU{{Value: 23}, {Value: 460}, {Value: data}, {Value: 30000000}, {Value: 6400000}, {Value: 1}}
	d := atdmaChannelFromGet(row, nil)
	if d.Error != "" || d.ChannelID != 23 {
		t.Fatal(d)
	}
	a := d.Analysis
	requireNear(t, a.Level[0], 46-10*math.Log10(4), 1e-9)
	requireNear(t, a.GroupDelay.MeanNs, 1e9/5.12e6, 1e-8)
	requireNear(t, a.GroupDelay.RipplePPNs, 0, 1e-8)
	requireNear(t, finiteFloat(a.FreqMHz[0]), 27.44, 1e-9)
	b, err := json.Marshal(d)
	if err != nil || !strings.Contains(string(b), `"mtr_db":null`) || !strings.Contains(string(b), `"mag_db":[null,0,null]`) {
		t.Fatalf("%s %v", b, err)
	}
	row[1].Value = nil
	data[5], data[13] = 2, 1
	d = atdmaChannelFromGet(row, nil)
	requireNear(t, d.TapMetrics.PPESR, 6.0206, 1e-4)
	requireNear(t, d.TapMetrics.PPTSR, 6.0206, 1e-4)
	if isFinite(float64(d.Analysis.Level[0])) || !isFinite(float64(d.Analysis.ICFR[0])) {
		t.Fatal("missing Tx should only disable levels")
	}
	row[3].Value = 0
	d = atdmaChannelFromGet(row, nil)
	if len(d.Analysis.FreqMHz) != 0 || d.TapMetrics == nil {
		t.Fatal("unknown centre must suppress frequency plot only")
	}
	for _, state := range []any{nil, 2, 3, "1"} {
		row[5].Value = state
		if d := atdmaChannelFromGet(row, nil); d.Error == "" || d.TapMetrics != nil {
			t.Fatalf("analysed state %v", state)
		}
	}
}

func TestAtdmaLayout(t *testing.T) {
	for _, data := range [][]byte{nil, {0, 1, 1, 0, 0, 1, 0, 0}, {1, 2, 1, 0, 0, 1, 0, 0}, {1, 1, 1, 1, 0, 1, 0, 0}, {1, 1, 2, 0, 0, 1, 0, 0}, {1, 1, 1, 0, 0, 0, 0, 0}} {
		if _, _, err := parseAtdmaPreEqData(data); err == nil {
			t.Errorf("accepted %x", data)
		}
	}
	for _, c := range []struct {
		high byte
		want complex128
	}{{0, -1 + 1i}, {0x10, 4095 + 4097i}} {
		taps, _, err := parseAtdmaPreEqData([]byte{1, 1, 1, 0, 15, 255, c.high, 1})
		if err != nil || taps[0] != c.want {
			t.Errorf("%v %v", taps, err)
		}
	}
}

func TestTapEcho(t *testing.T) {
	a := emptyAnalysis("atdma", 1)
	metrics := analyseTaps(&a, []complex128{10, 0, 1i, 0}, 0, 5.12e6)
	requireNear(t, metrics.MRL, -20, 1e-8)
	if len(a.Echoes) != 1 {
		t.Fatal(a.Echoes)
	}
	requireNear(t, a.Echoes[0].DelayNs, 390.625, 1e-9)
	requireNear(t, a.Echoes[0].LevelDB, -20, 1e-9)
}

func pnn(h []complex128) []byte {
	data := make([]byte, 34+4*len(h))
	binary.BigEndian.PutUint32(data, 0x504E4E06)
	data[4], data[10], data[28], data[29] = 1, 42, 10, 50
	binary.BigEndian.PutUint32(data[23:], 20000000)
	binary.BigEndian.PutUint32(data[30:], uint32(len(h)*4))
	for i, z := range h {
		binary.BigEndian.PutUint16(data[34+4*i:], uint16(int16(math.Round(real(z)*8192))))
		binary.BigEndian.PutUint16(data[36+4*i:], uint16(int16(math.Round(imag(z)*8192))))
	}
	return data
}

func TestOfdmaDelayAndExclusions(t *testing.T) {
	// A quarter-turn per bin gives 5 µs at 50 kHz and wraps repeatedly.
	h := make([]complex128, 64)
	for i := range h {
		h[i] = cmplx.Rect(1, -math.Pi/2*float64(i))
	}
	h[30] = 0
	d, err := parseOfdmaPreEq(pnn(h), 40)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Analysis
	if d.ChannelID != 42 || a.FreqMHz[0] != 20.5 || len(a.GroupDelay.Ns) != 63 {
		t.Fatal("bad header or axis")
	}
	requireNear(t, finiteFloat(a.GroupDelay.FreqMHz[0]), 20.525, 1e-9)
	requireNear(t, a.GroupDelay.MeanNs, 5000, 1e-8)
	requireNear(t, a.Level[1], 40, 1e-9)
	requireNear(t, a.Phase[55], 0, 1e-9)
	requireNear(t, finiteFloat(d.FDI[55]), 1, 1e-9)
	requireNear(t, finiteFloat(d.MTE), math.Pow(63.0/64, 2), 1e-9)
	for _, v := range []finiteFloat{a.ICFR[30], a.Phase[30], d.PhaseRawRad[30], a.GroupDelay.Ns[29], a.GroupDelay.Ns[30]} {
		if isFinite(float64(v)) {
			t.Fatalf("excluded tone gave %g", v)
		}
	}
	if _, err := json.Marshal(d); err != nil {
		t.Fatal(err)
	}
}

func TestOfdmaBoundaries(t *testing.T) {
	for offset, value := range map[int]byte{3: 5, 4: 2, 27: 255, 29: 10, 33: 3} {
		b := pnn([]complex128{1, 1})
		b[offset] = value
		if _, err := parseOfdmaPreEq(b, 40); err == nil {
			t.Errorf("accepted invalid byte %d", offset)
		}
	}
	if _, err := parseOfdmaPreEq(pnn([]complex128{0, 0}), 40); err == nil {
		t.Error("empty signal")
	}
	d, err := parseOfdmaPreEq(pnn([]complex128{0, 2, 0}), math.NaN())
	if err != nil {
		t.Fatal(err)
	}
	requireNear(t, d.Analysis.Amplitude.MeanDB, 6.0206, 1e-4)
	if isFinite(float64(d.Analysis.Amplitude.SlopeDBPerMHz)) || len(d.Analysis.Impulse.MagDB) > 0 {
		t.Fatal("one tone cannot determine tilt or delay")
	}
}

func TestCaptureBusy(t *testing.T) {
	release, ok := acquirePnmCapture("192.0.2.1")
	if !ok {
		t.Fatal("first capture blocked")
	}
	defer release()
	for _, handler := range []func(http.ResponseWriter, *http.Request, string){ModemOfdmaPreEqHandler, func(w http.ResponseWriter, r *http.Request, id string) { ModemOfdmConstHandler(w, r, id, 0) }, ModemOfdmMerHandler} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/", nil), "::ffff:192.0.2.1")
		if w.Code != 503 {
			t.Fatalf("second capture status %d", w.Code)
		}
	}
}

func TestBusyAfterChannelFailure(t *testing.T) {
	client := snmptest.New(t, func(req *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
		for i, v := range req.Variables {
			switch v.Name {
			case mib.DocsPnmCmCtlStatus:
				v.Type, v.Value = gosnmp.Integer, 3
			case mib.DocsIf31CmUsOfdmaChanTxPower + ".80":
				v.Type, v.Value = gosnmp.Gauge32, uint(256)
			default:
				v.Type = gosnmp.NoSuchInstance
			}
			req.Variables[i] = v
		}
		return req
	})
	d := captureOfdmaChannel(client, 80, nil, true, logging.Logger())
	if d.Error == "" || d.Analysis.TxPer1p6 != 64 {
		t.Fatal(d)
	}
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

func TestOfdmaSlopeAndRipple(t *testing.T) {
	// -6, 0, +6 dB over 100 kHz with the centre raised by 6 dB.
	d, err := parseOfdmaPreEq(pnn([]complex128{0.5, 2, 2}), 40)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Analysis.Amplitude
	step := 20 * math.Log10(2)
	requireNear(t, a.SlopeDBPerMHz, step/0.05, 1e-8)
	requireNear(t, a.RipplePPDB, step, 1e-8)
	requireNear(t, a.RippleRMSDB, step*math.Sqrt(2)/3, 1e-8)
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

func TestSpectralNullAndZeroRatio(t *testing.T) {
	a := emptyAnalysis("atdma", 1)
	a.CenterMHz = 30
	m := analyseTaps(&a, []complex128{1, 1}, 0, 5.12e6)
	requireNear(t, a.Energy.MTRDB, 0, 0)
	if isFinite(float64(a.Level[0])) || isFinite(float64(a.ICFR[0])) || isFinite(float64(a.GroupDelay.Ns[0])) || isFinite(float64(m.MRL)) {
		t.Fatal("singular bin reported as a measurement")
	}
	b, err := json.Marshal(a)
	if err != nil || !strings.Contains(string(b), `"mtr_db":0`) {
		t.Fatalf("%s %v", b, err)
	}
}

func TestAtdmaPowerAndSymmetry(t *testing.T) {
	// PNMP Table 7, pre and post energies given in dB relative to total.
	for _, tc := range []struct{ pre, post, symmetry float64 }{{-15.8, -11.1, -4.65}, {-20.8, -11, -9.83}} {
		a := emptyAnalysis("atdma", 1)
		a.CenterMHz, a.TxPer1p6 = 30, 40
		p, q := math.Pow(10, tc.pre/10), math.Pow(10, tc.post/10)
		m := analyseTaps(&a, []complex128{complex(0, math.Sqrt(p)), complex(math.Sqrt(1-p-q), 0), complex(math.Sqrt(q), 0)}, 1, 5.12e6)
		requireNear(t, m.PPESR, tc.symmetry, 0.1)
		requireNear(t, finiteFloat(m.TTE), 1, 1e-12)
		var power float64
		for _, level := range a.Level {
			power += math.Pow(10, float64(level-a.TxPer1p6)/10)
		}
		requireNear(t, finiteFloat(power/float64(len(a.Level))), 1, 1e-12)
	}
}

func TestOfdmaAlignedEnergy(t *testing.T) {
	parse := func(h []complex128) OfdmaPreEqData {
		t.Helper()
		data := pnn(h)
		data[29] = 25
		d, err := parseOfdmaPreEq(data, 40)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, n := range []int{400, 1896, 3800} {
		h := make([]complex128, n)
		for i := range h {
			h[i] = 1
		}
		if n != 400 {
			for i := 1; i < n; i += 2 {
				h[i] = -1
			}
		}
		d := parse(h)
		requireNear(t, finiteFloat(d.MTE), 1, 1e-9)
		if isFinite(float64(d.Analysis.Energy.MTRDB)) || len(d.Analysis.Echoes) != 0 {
			t.Fatalf("pure delay produced residual energy at N=%d mtr=%g", n, d.Analysis.Energy.MTRDB)
		}
	}
	// A second path at N/4 produces an exactly representable four-tone cycle.
	h := make([]complex128, 400)
	for _, gain := range []float64{0.125, 1.0 / 8192} {
		for i := range h {
			h[i] = 1 + complex(gain, 0)*[]complex128{1, -1i, -1, 1i}[i%4]
		}
		d := parse(h)
		requireNear(t, d.Analysis.Energy.MTRDB, -20*math.Log10(gain), 0.001)
	}
	for i := range h {
		h[i] = 1
	}
	clear(h[180:220])
	d := parse(h)
	requireNear(t, d.Analysis.Energy.MTRDB, 10*math.Log10(9), 1e-8)
	requireNear(t, d.Analysis.Energy.NMTERDB, -10, 1e-8)
}

func TestOfdmaAlignmentReference(t *testing.T) {
	// A phase jump exactly at the upper edge is outside the fit.
	h := make([]complex128, 201)
	for i := range h {
		h[i] = 1
	}
	h[160] = 1i
	d, err := parseOfdmaPreEq(pnn(h), 40)
	if err != nil {
		t.Fatal(err)
	}
	requireNear(t, d.Analysis.Phase[159], 0, 1e-12)
	// Central tones are aligned, but the outer ones cancel their sum.
	d, err = parseOfdmaPreEq(pnn([]complex128{-1.5, -1.5, 1, 1, 1, 1, 1, 1, -1.5, -1.5}), 40)
	if err != nil || len(d.Analysis.Impulse.MagDB) != 0 || len(d.Analysis.ICFR) != 10 {
		t.Fatal("undefined phase reference should leave the raw response available", err)
	}
}
