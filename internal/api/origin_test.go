package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginOnly(t *testing.T) {
	h := SameOriginOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, tc := range []struct {
		method, site, origin string
		want                 int
	}{
		{"GET", "cross-site", "", 403},
		{"POST", "same-site", "", 403},
		{"POST", "cross-site", "", 403},
		{"POST", "same-origin", "", 200},
		{"POST", "none", "", 200},
		{"POST", "", "", 200},
		{"POST", "", "https://tool.example", 200},
		{"POST", "", "https://other.example", 403},
		{"POST", "", "null", 403},
	} {
		r := httptest.NewRequest(tc.method, "https://tool.example/", nil)
		if tc.site != "" {
			r.Header.Set("Sec-Fetch-Site", tc.site)
		}
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Errorf("%+v: got %d", tc, rec.Code)
		}
	}
}
