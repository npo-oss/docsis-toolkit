package modem

import (
	"math"
	"math/cmplx"

	"github.com/gosnmp/gosnmp"
)

// Both equalizers use MHz for frequency and ns for delay.
type PreEqAnalysis struct {
	Type       string             `json:"type"`       // "atdma" | "ofdma"
	ChannelID  int                `json:"channel_id"` // 1–255, 0 = unknown
	CenterMHz  finiteFloat        `json:"center_mhz"` // ATDMA: channel centre; OFDMA: middle of the encompassed spectrum
	StartMHz   finiteFloat        `json:"start_mhz"`  // lower edge: ATDMA centre − width/2; OFDMA first active subcarrier − spacing/2
	WidthMHz   finiteFloat        `json:"width_mhz"`  // ATDMA: channel width; OFDMA: count × spacing (exclusions included)
	SpacingKHz *int               `json:"spacing_khz"`
	TxPer1p6   finiteFloat        `json:"tx_dbmv_per_1p6mhz"`
	FreqMHz    []float64          `json:"freq_mhz"`              // sampled frequencies: ATDMA FFT bins, OFDMA subcarriers
	Level      []finiteFloat      `json:"level_dbmv_per_1p6mhz"` // each type's own calibration
	ICFR       []finiteFloat      `json:"icfr_db"`
	Phase      []finiteFloat      `json:"phase_rad"`   // OFDMA: delay removed, unwrapped per run, null at excluded (0+j0) subcarriers; ATDMA: null (no ATDMA phase; group delay carries it)
	Amplitude  AnalysisAmplitude  `json:"amplitude"`   // OSSI D.4.3 on freq_mhz
	GroupDelay AnalysisGroupDelay `json:"group_delay"` // OSSI D.4.4 on bin midpoints, raw response
	Impulse    AnalysisImpulse    `json:"impulse"`
	Echoes     []AnalysisEcho     `json:"echoes"`
	Energy     AnalysisEnergy     `json:"energy"`
}

type AnalysisAmplitude struct {
	MeanDB        finiteFloat   `json:"mean_db"` // ATDMA null: its raw magnitude depends on the tap encoding
	SlopeDBPerMHz finiteFloat   `json:"slope_db_per_mhz"`
	RipplePPDB    finiteFloat   `json:"ripple_pp_db"`
	RippleRMSDB   finiteFloat   `json:"ripple_rms_db"`
	RippleDB      []finiteFloat `json:"ripple_db"`
}

type AnalysisGroupDelay struct {
	FreqMHz       []float64     `json:"freq_mhz"`
	Ns            []finiteFloat `json:"ns"`
	MeanNs        finiteFloat   `json:"mean_ns"`
	SlopeNsPerMHz finiteFloat   `json:"slope_ns_per_mhz"`
	RipplePPNs    finiteFloat   `json:"ripple_pp_ns"`
	RippleRMSNs   finiteFloat   `json:"ripple_rms_ns"`
	RippleNs      []finiteFloat `json:"ripple_ns"`
}

type AnalysisImpulse struct {
	DtNs      finiteFloat   `json:"dt_ns"`
	MainIndex *int          `json:"main_index"` // 0-based; null without an impulse
	MagDB     []finiteFloat `json:"mag_db"`     // relative to the peak
}

type AnalysisEcho struct {
	Index    int         `json:"index"`    // 0-based peak sample
	Position finiteFloat `json:"position"` // refined, in samples from the main
	DelayNs  finiteFloat `json:"delay_ns"`
	LevelDB  finiteFloat `json:"level_db"`
}

type AnalysisEnergy struct {
	MTRDB   finiteFloat `json:"mtr_db"`   // main / rest (PNMP §6.3.7)
	NMTERDB finiteFloat `json:"nmter_db"` // rest / total (PNMP §6.3.8)
}

// emptyAnalysis is a block with identity only: arrays empty, values null.
func emptyAnalysis(typ string, channelID int) PreEqAnalysis {
	null := finiteFloat(math.NaN())
	return PreEqAnalysis{
		Type: typ, ChannelID: channelID, CenterMHz: null, StartMHz: null, WidthMHz: null, TxPer1p6: null,
		FreqMHz: []float64{}, Level: []finiteFloat{}, ICFR: []finiteFloat{},
		Amplitude:  AnalysisAmplitude{MeanDB: null, SlopeDBPerMHz: null, RipplePPDB: null, RippleRMSDB: null, RippleDB: []finiteFloat{}},
		GroupDelay: AnalysisGroupDelay{FreqMHz: []float64{}, Ns: []finiteFloat{}, MeanNs: null, SlopeNsPerMHz: null, RipplePPNs: null, RippleRMSNs: null, RippleNs: []finiteFloat{}},
		Impulse:    AnalysisImpulse{DtNs: null, MagDB: []finiteFloat{}},
		Echoes:     []AnalysisEcho{},
		Energy:     AnalysisEnergy{MTRDB: null, NMTERDB: null},
	}
}

func snmpNumber(p gosnmp.SnmpPDU) float64 {
	switch v := p.Value.(type) {
	case int:
		return float64(v)
	case uint:
		return float64(v)
	}
	return math.NaN()
}

// Compute both summaries from the uncorrected complex response. A zero
// coefficient has neither a logarithmic level nor a phase difference.
func (a *PreEqAnalysis) response(h []complex128, firstMHz, stepMHz, offsetDB float64) {
	n := len(h)
	a.FreqMHz = make([]float64, n)
	a.Level = make([]finiteFloat, n)
	a.ICFR = make([]finiteFloat, n)
	g := &a.GroupDelay
	g.FreqMHz = make([]float64, n-1)
	g.Ns = make([]finiteFloat, n-1)
	for i, z := range h {
		a.FreqMHz[i] = firstMHz + float64(i)*stepMHz
		db := 20 * math.Log10(cmplx.Abs(z))
		a.Level[i] = finiteFloat(db + offsetDB)
		a.ICFR[i] = finiteFloat(db)
		if i == 0 {
			continue
		}
		g.FreqMHz[i-1] = a.FreqMHz[i] - stepMHz/2
		delta := cmplx.Phase(z * cmplx.Conj(h[i-1]))
		if z == 0 || h[i-1] == 0 {
			delta = math.NaN()
		} else if delta == math.Pi {
			delta = -math.Pi
		}
		g.Ns[i-1] = finiteFloat(-delta * 1000 / (2 * math.Pi * stepMHz))
	}
	m := &a.Amplitude
	m.MeanDB, m.SlopeDBPerMHz, m.RipplePPDB, m.RippleRMSDB, m.RippleDB = summary(a.FreqMHz, a.ICFR)
	for i := range a.ICFR {
		a.ICFR[i] -= m.MeanDB
	}
	g.MeanNs, g.SlopeNsPerMHz, g.RipplePPNs, g.RippleRMSNs, g.RippleNs = summary(g.FreqMHz, g.Ns)
}

// CM-OSSI D.4 linear fit and residuals. Centering avoids cancellation on
// narrow bands. A single valid sample gives a mean but no slope or ripple.
func summary(x []float64, y []finiteFloat) (mean, slope, pp, rms finiteFloat, ripple []finiteFloat) {
	var count, mx, my float64
	for i, v := range y {
		if isFinite(float64(v)) {
			count++
			mx += x[i]
			my += float64(v)
		}
	}
	mx /= count
	my /= count
	var xx, xy float64
	for i, v := range y {
		if isFinite(float64(v)) {
			dx := x[i] - mx
			xx += dx * dx
			xy += dx * (float64(v) - my)
		}
	}
	fit := xy / xx // 0/0 when fewer than two samples remain
	ripple = make([]finiteFloat, len(y))
	lo, hi := math.Inf(1), math.Inf(-1)
	var sum float64
	for i, v := range y {
		r := float64(v) - my - fit*(x[i]-mx)
		ripple[i] = finiteFloat(r)
		if !isFinite(r) {
			continue
		}
		lo, hi = math.Min(lo, r), math.Max(hi, r)
		sum += r * r
	}
	if count < 2 {
		sum = math.NaN()
	}
	return finiteFloat(my), finiteFloat(fit), finiteFloat(hi - lo), finiteFloat(math.Sqrt(sum / count)), ripple
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func energy(z complex128) float64    { return real(z)*real(z) + imag(z)*imag(z) }
func ratio(n, d float64) finiteFloat { return finiteFloat(10 * math.Log10(n/d)) }

func (a *PreEqAnalysis) impulse(taps []complex128, main int, dt float64) (pre, post float64) {
	var peak float64
	for i, z := range taps {
		e := energy(z)
		peak = math.Max(peak, e)
		if i < main {
			pre += e
		} else if i > main {
			post += e
		}
	}
	m := energy(taps[main])
	a.Energy = AnalysisEnergy{MTRDB: ratio(m, pre+post), NMTERDB: ratio(pre+post, m+pre+post)}
	db := make([]finiteFloat, len(taps))
	for i, z := range taps {
		db[i] = ratio(energy(z), peak)
	}
	a.Impulse = AnalysisImpulse{DtNs: finiteFloat(dt), MainIndex: &main, MagDB: db}
	// Only positive delays. The second half of a circular IFFT wraps before zero.
	end := len(db) - 1
	if a.Type == "ofdma" {
		end = min(end, len(db)/2+1)
	}
	for i := main + 1; i < end; i++ {
		l, c, r := float64(db[i-1]), float64(db[i]), float64(db[i+1])
		if !(c > l && c > r) {
			continue
		}
		pos := float64(i - main)
		// Fit a parabola in dB only where both neighbours have a level.
		if isFinite(l) && isFinite(r) {
			shift := (l - r) / (2 * (l + r - 2*c))
			pos += shift
			c += (r - l) * shift / 4
		}
		if a.Type == "ofdma" && pos > float64(len(db))/2 {
			continue
		}
		a.Echoes = append(a.Echoes, AnalysisEcho{Index: i, Position: finiteFloat(pos), DelayNs: finiteFloat(pos * dt), LevelDB: finiteFloat(c)})
	}
	return pre, post
}
