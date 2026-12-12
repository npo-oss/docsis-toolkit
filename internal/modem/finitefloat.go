package modem

import (
	"encoding/json"
	"math"
)

// finiteFloat is a float64 that encodes NaN and ±Inf as JSON null. encoding/json rejects
// them, and one undefined ratio (e.g. PreMTTER of an unadapted equalizer) would otherwise
// fail the whole response.
type finiteFloat float64

func (f finiteFloat) MarshalJSON() ([]byte, error) {
	v := float64(f)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return []byte("null"), nil
	}
	return json.Marshal(v)
}
