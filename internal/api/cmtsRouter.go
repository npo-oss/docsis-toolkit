package api

import (
	"net/http"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
)

// withCMTS wraps a handler needing hostname + CMTS config.
func withCMTS(h func(http.ResponseWriter, *http.Request, string, *config.DefaultSNMPConfig)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hostname := r.PathValue("hostname")
		cfg, err := config.GetCMTSConfig(hostname)
		if err != nil {
			httpjson.Error(w, 404, "Unknown CMTS")
			return
		}
		h(w, r, hostname, cfg)
	}
}

// withHostname wraps a handler that only needs the hostname.
func withHostname(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h(w, r, r.PathValue("hostname"))
	}
}
