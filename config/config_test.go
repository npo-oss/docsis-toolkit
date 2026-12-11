package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExampleConfig(t *testing.T) {
	if err := LoadConfig("../config.yaml.example"); err != nil {
		t.Fatal(err)
	}
	if Config.DocsisToolkit.FirmwareUpdateEnabled {
		t.Fatal("firmware updates must be disabled by default")
	}
}

func TestLoadConfigCollectorIntervals(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config.yaml")
	cases := []struct {
		name    string
		yaml    string
		wantErr bool
	}{
		{name: "omitted", yaml: "{}"},
		{name: "zero interval", yaml: "docsis-toolkit: {cmts-discovery-interval: 0}", wantErr: true},
		{name: "negative retention", yaml: "docsis-toolkit: {cmts-discovery-cleanup-hours: -1}", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filename, []byte(tc.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			if err := LoadConfig(filename); (err != nil) != tc.wantErr {
				t.Fatalf("LoadConfig error = %v, want error %v", err, tc.wantErr)
			}
			if !tc.wantErr && (Config.DocsisToolkit.CMTSDiscoveryInterval != 60 || Config.DocsisToolkit.CMTSDiscoveryCleanup != 10) {
				t.Fatal("collector defaults were not loaded")
			}
		})
	}
}
