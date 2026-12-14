package api

import (
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
)

// SameOriginOnly rejects requests a browser sent on behalf of another site.
// Clients that send no Sec-Fetch-Site header (curl, scripts) are allowed.
func SameOriginOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch r.Header.Get("Sec-Fetch-Site") {
		case "", "same-origin", "none":
			next.ServeHTTP(w, r)
		default:
			httpjson.Error(w, 403, "Cross-site requests are not allowed")
		}
	})
}
