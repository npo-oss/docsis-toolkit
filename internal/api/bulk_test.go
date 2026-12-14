package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

func TestBulkSpectrumReportsEveryModem(t *testing.T) {
	prev := config.Config
	t.Cleanup(func() { config.Config = prev })

	config.Config.DocsisToolkit.CMMacDiscoveryMethod = "db"
	config.Config.DocsisToolkit.Nameservers = nil

	body := `{"timeout_s":1,"modems": ["0.0.0.0", "no-such-modem"]}`
	rec := httptest.NewRecorder()

	bulkRequest(rec, body)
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
	want := map[string]string{"0.0.0.0": "offline", "no-such-modem": "unresolved"}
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
	bulkRequest(rec, `{"concurrency":0,"modems": ["0.0.0.0"]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
}

func bulkRequest(rec *httptest.ResponseRecorder, body string) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/modems/bulk/captures/spectrum", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	Router().ServeHTTP(rec, r)
}

func TestBulkAccounting(t *testing.T) {
	var calls atomic.Int32
	req := modem.BulkRequest{Modems: []string{"192.0.2.1", "::ffff:192.0.2.1", "192.0.2.2"}}
	capture := func(ctx context.Context, id, addr string, opts modem.SpectrumOptions) (modem.SpectrumResponse, *modem.BulkError) {
		calls.Add(1)
		if addr == "192.0.2.2" {
			return modem.SpectrumResponse{}, &modem.BulkError{ModemID: id, Reason: "busy"}
		}
		return modem.SpectrumResponse{ModemID: id}, nil
	}
	r := runBulk(t.Context(), req, capture)
	if calls.Load() != 2 || len(r.Results) != 1 || len(r.Errors) != 2 || r.Errors[0].Reason == r.Errors[1].Reason {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	req.Concurrency = new(1)
	calls.Store(0)
	r = runBulk(ctx, req, func(ctx context.Context, id, addr string, opts modem.SpectrumOptions) (modem.SpectrumResponse, *modem.BulkError) {
		result, err := capture(ctx, id, addr, opts)
		cancel()
		return result, err
	})
	if len(r.Errors) != 3 || r.Errors[0].Reason != "timeout" || calls.Load() != 1 {
		t.Fatal(r, calls.Load())
	}
}
