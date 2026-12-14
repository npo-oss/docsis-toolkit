package api

import (
	"encoding/json"
	"net/http"
	"runtime"
	"runtime/debug"

	"github.com/npo-oss/docsis-toolkit/internal/collector"
)

// Packaged builds supply both values at link time. A local Go build can
// supply a revision and working tree status through its VCS stamp.
var version = "dev"
var commit = "unknown"

type buildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Platform  string `json:"platform"`
	GoVersion string `json:"go_version"`
}

var Build = buildInfo{version, commit, runtime.GOOS + "/" + runtime.GOARCH, runtime.Version()}

func init() {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			Build.Commit = setting.Value
		case "vcs.modified":
			if setting.Value == "true" {
				Build.Version += "-dirty"
			}
		}
	}
}

// StatusHandler reports whether the initial collection pass has finished.
// It always answers 200 so that load balancers keep routing to the UI while it starts.
func StatusHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(struct {
		collector.Status
		Build buildInfo `json:"build"`
	}{collector.GetStatus(), Build})
}
