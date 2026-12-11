package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/npo-oss/docsis-toolkit/config"
)

func TestModemRouterFirmwareUpdateToggle(t *testing.T) {
	prev := config.Config.DocsisToolkit.FirmwareUpdateEnabled
	t.Cleanup(func() { config.Config.DocsisToolkit.FirmwareUpdateEnabled = prev })

	for _, tc := range []struct {
		enabled bool
		want    int
	}{
		{enabled: false, want: http.StatusNotFound},
		{enabled: true, want: http.StatusNotImplemented},
	} {
		config.Config.DocsisToolkit.FirmwareUpdateEnabled = tc.enabled
		rec := httptest.NewRecorder()
		ModemRouter(rec, httptest.NewRequest(http.MethodPost, "/api/modem/192.0.2.1/updateFW", nil))
		if rec.Code != tc.want {
			t.Errorf("enabled=%v: status %d, want %d", tc.enabled, rec.Code, tc.want)
		}
	}
}
