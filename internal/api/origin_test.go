package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginOnly(t *testing.T) {
	h := SameOriginOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for site, want := range map[string]int{
		"":            http.StatusOK,
		"same-origin": http.StatusOK,
		"none":        http.StatusOK,
		"same-site":   http.StatusForbidden,
		"cross-site":  http.StatusForbidden,
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/modems/192.0.2.1/captures/ofdm-rxmer", nil)
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("Sec-Fetch-Site %q: status %d, want %d", site, rec.Code, want)
		}
	}
}
