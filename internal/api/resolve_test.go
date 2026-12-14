package api

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
)

func TestResolveModemAddressRejectsOfflineModems(t *testing.T) {
	for _, id := range []string{"0.0.0.0", "::"} {
		if _, err := resolveModemAddress(t.Context(), id); !errors.Is(err, errModemOffline) {
			t.Errorf("%s: got %v, want errModemOffline", id, err)
		}
	}

	database, err := db.InitializeDB(filepath.Join(t.TempDir(), "toolkit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	ext := db.NewDBExt(database)
	for mac, ip := range map[string]string{"AABBCCDDEEFF": "0.0.0.0", "001122334455": "192.0.2.50"} {
		if err := ext.InsertOrUpdateModem(context.Background(), db.InsertOrUpdateModemParams{CmMac: mac, CmtsHostname: "cmts", CmIp: ip}); err != nil {
			t.Fatal(err)
		}
	}
	prev := config.Config.DocsisToolkit.CMMacDiscoveryMethod
	config.Config.DocsisToolkit.CMMacDiscoveryMethod = "db"
	t.Cleanup(func() { config.Config.DocsisToolkit.CMMacDiscoveryMethod = prev })

	if _, err := resolveModemAddress(t.Context(), "aa:bb:cc:dd:ee:ff"); !errors.Is(err, errModemOffline) {
		t.Errorf("offline MAC: got %v, want errModemOffline", err)
	}
	if ip, err := resolveModemAddress(t.Context(), "00:11:22:33:44:55"); err != nil || ip != "192.0.2.50" {
		t.Errorf("online MAC: got %q, %v", ip, err)
	}
}
