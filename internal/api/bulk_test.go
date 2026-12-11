package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

func TestBulkSpectrumReportsEveryModem(t *testing.T) {
	prev := config.Config
	t.Cleanup(func() { config.Config = prev })
	config.Config.Default.SNMPVersion = "2c"
	config.Config.DocsisToolkit.CMMacDiscoveryMethod = "db"
	config.Config.DocsisToolkit.Nameservers = nil

	body := `{"modems": ["0.0.0.0", "no-such-modem", "192.0.2.1"]}`
	rec := httptest.NewRecorder()
	// 192.0.2.1 never answers, so with a 1 s budget it must come back as a timeout.
	ModemRouter(rec, httptest.NewRequest(http.MethodPost, "/api/modem/bulk/spectrum?timeout=1", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var resp modem.BulkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Errors {
		got[e.ModemID] = e.Reason
	}
	want := map[string]string{"0.0.0.0": "offline", "no-such-modem": "unresolved", "192.0.2.1": "timeout"}
	if len(resp.Results) != 0 || len(got) != len(want) {
		t.Fatalf("results %v, errors %v", resp.Results, resp.Errors)
	}
	for id, reason := range want {
		if got[id] != reason {
			t.Errorf("%s: reason %q, want %q", id, got[id], reason)
		}
	}
}

func TestBulkSpectrumRejectsBadConcurrency(t *testing.T) {
	rec := httptest.NewRecorder()
	ModemRouter(rec, httptest.NewRequest(http.MethodPost, "/api/modem/bulk/spectrum?concurrency=0", strings.NewReader(`{"modems": ["0.0.0.0"]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}
