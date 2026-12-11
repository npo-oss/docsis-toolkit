package api

import "net/http"

// SameOriginOnly rejects requests a browser sent on behalf of another site.
// Capture endpoints act on GET, so a link or <img> on any page could otherwise trigger SNMP SETs.
// Clients that send no Sec-Fetch-Site header (curl, scripts) are allowed.
func SameOriginOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Sec-Fetch-Site") {
		case "", "same-origin", "none":
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "cross-site requests are not allowed", http.StatusForbidden)
		}
	})
}
