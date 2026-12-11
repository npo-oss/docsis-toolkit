package api

import (
	"net/http"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/cmts"
)

// CMTSRouter builds and returns the CMTS subrouter.
// Wrap with:
//
//	mux.Handle("/api/cmts/", InstrumentHandler("cmts", gzipMiddleware(http.StripPrefix("/api/cmts", api.CMTSRouter()))))
//
// Supported endpoints:
// - GET /api/cmts/cmtslist
// - GET /api/cmts/modem-tree[?cmts=<hostname>&domain=<ifName>]
// - GET /api/cmts/{hostname}/status
// - GET /api/cmts/{hostname}/macdomainlist
func CMTSRouter() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /cmtslist", cmts.CMTSListHandler)
	mux.HandleFunc("GET /modem-tree", cmts.CMTSModemTreeHandler)

	mux.HandleFunc("GET /{hostname}/status", withCMTS(cmts.CMTSStatusHandler))
	mux.HandleFunc("GET /{hostname}/macdomainlist", withHostname(cmts.CMTSMacDomainListHandler))

	return mux
}

// withCMTS wraps a handler needing hostname + CMTS config.
func withCMTS(h func(http.ResponseWriter, *http.Request, string, *config.DefaultSNMPConfig)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hostname := r.PathValue("hostname")
		cfg, err := config.GetCMTSConfig(hostname)
		if err != nil {
			http.Error(w, "Error retrieving CMTS configuration: "+err.Error(), http.StatusBadRequest)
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
