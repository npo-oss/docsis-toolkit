package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	h := Router()
	const root = "/api/v1/modems/0.0.0.0/"
	const spec = root + "captures/spectrum"
	const constellation = root + "captures/ofdm-constellation"
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/api/v1/status", "", 200},
		{"GET", "/api/status", "", 404},
		{"POST", root + "updateFW", "", 404},
		{"POST", root + "status", "", 405},
		{"GET", spec, "", 405},
		{"POST", spec + "?force_tftp=true", "", 400},
		{"POST", spec, "{}", 503},
		{"POST", spec, `{"setup":{"window_function":0,"inactivity_timeout_s":0}}`, 503},
		{"POST", spec, `{"setup":{"bad":1}}`, 400},
		{"POST", spec, `{"setup":{"num_bins_per_segment":2049}}`, 400},
		{"POST", spec, `{"setup":{"first_segment_center_frequency_hz":300000000,"last_segment_center_frequency_hz":100000000}}`, 400},
		{"POST", spec, `{"force_tftp":"true"}`, 400},
		{"POST", spec, `{"force_tftp":true,"force_tftp":false}`, 400},
		{"POST", spec, `{}{}`, 400},
		{"POST", spec, "{", 400},
		{"POST", spec, strings.Repeat(" ", 1<<20+1), 413},
		{"POST", constellation, `{"modulation_order_offset":null}`, 400},
		{"POST", constellation, `{"modulation_order_offset":-1}`, 400},
		{"POST", constellation, `{"modulation_order_offset":11}`, 400},
		{"POST", constellation, `{"modulation_order_offset":10}`, 503},
		{"POST", root + "captures/ofdm-rxmer", "", 503},
		{"POST", root + "captures/ofdma-preeq", `{"extra":true}`, 400},
		{"POST", spec, "text", 415},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.body != "text" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var issue struct{ Code, Message string }
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || w.Code == 405 && w.Header().Get("Allow") == "" || w.Code >= 400 && (json.Unmarshal(w.Body.Bytes(), &issue) != nil || issue.Code == "" || issue.Message == "") {
			t.Errorf("%s %s %.80s: want %d, got %d %s", tc.method, tc.path, tc.body, tc.want, w.Code, w.Body)
		}
	}
}
