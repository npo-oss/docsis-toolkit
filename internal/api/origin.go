package api

import (
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
)

// SameOriginOnly rejects requests a browser sent on behalf of another site.
// Keep the site restriction on reads too, since GET can initiate SNMP polling.
func SameOriginOnly(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		site := r.Header.Get("Sec-Fetch-Site")
		if (site != "" && site != "same-origin" && site != "none") || protection.Check(r) != nil {
			httpjson.Error(w, 403, "Cross-site requests are not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}
