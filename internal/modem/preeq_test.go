package modem

import (
	"math"
	"testing"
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
