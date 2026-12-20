package api

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/cmts"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

func Router() http.Handler {
	mux := http.NewServeMux()
	route := func(group, method, path string, handler http.HandlerFunc) {
		mux.Handle("/api/v1"+path, InstrumentHandler(group, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method {
				w.Header().Set("Allow", method)
				httpjson.Error(w, 405, "Use "+method)
				return
			}
			if r.URL.RawQuery != "" && path != "/cmts/modem-tree" {
				httpjson.Error(w, 400, "Unexpected query parameters")
				return
			}
			handler(w, r)
		})))
	}
	route("status", "GET", "/status", StatusHandler)
	route("cmts", "GET", "/cmts", cmts.CMTSListHandler)
	route("cmts", "GET", "/cmts/modem-tree", cmts.CMTSModemTreeHandler)
	route("cmts", "GET", "/cmts/{hostname}/status", withCMTS(cmts.CMTSStatusHandler))
	route("cmts", "GET", "/cmts/{hostname}/mac-domains", withHostname(cmts.CMTSMacDomainListHandler))
	for path, h := range map[string]modemHandler{
		"status":        modem.ModemStatusHandler,
		"location":      modem.ModemLocationHandler,
		"rf-channels":   modem.ModemRfChannelHandler,
		"firmware":      modem.ModemFirmwareHandler,
		"atdma-preeq":   modem.ModemAtdmaPreEqHandler,
		"cm-event-log":  modem.ModemCmEventLogHandler,
		"bcm-event-log": modem.ModemBcmEventLogHandler,
	} {
		route("modem", "GET", "/modems/{id}/"+path, func(w http.ResponseWriter, r *http.Request) { serveModem(w, r, h) })
	}
	for _, kind := range []string{"spectrum", "ofdma-preeq", "ofdm-constellation", "ofdm-rxmer"} {
		route("modem", "POST", "/modems/{id}/captures/"+kind, func(w http.ResponseWriter, r *http.Request) { capture(w, r, kind) })
	}
	route("modem", "POST", "/modems/bulk/captures/spectrum", bulkSpectrum)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { httpjson.Error(w, 404, "Unknown API endpoint") })
	return SameOriginOnly(mux)
}

func readOptions(w http.ResponseWriter, r *http.Request, options any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httpjson.Error(w, 413, "Request exceeds 1 MiB")
		return false
	}
	if err != nil {
		httpjson.Error(w, 400, "Cannot read request")
		return false
	}
	if len(data) == 0 {
		return true
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		httpjson.Error(w, 415, "Expected application/json")
		return false
	}
	// JSON null would silently reset numeric options to zero, which can select a different measurement.
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.ReadToken()
		if err != nil {
			break
		}
		if tok.Kind() == 'n' {
			httpjson.Error(w, 400, "Omit unspecified fields instead of sending null")
			return false
		}
	}
	if err := json.Unmarshal(data, options, json.RejectUnknownMembers(true)); err != nil {
		httpjson.Error(w, 400, "Expected one JSON object with known fields and valid types")
		return false
	}
	return true
}
