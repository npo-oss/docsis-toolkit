package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"gopkg.in/yaml.v2"
)

type DefaultServerConfig struct {
	Nameservers       []string `yaml:"nameservers"`
	TFTPServer        string   `yaml:"tftp-server"`
	TFTPMethod        string   `yaml:"tftp-method"`
	ModemFWTFTPServer string   `yaml:"modem-fw-tftp-server"`
	HTTPPort          int      `yaml:"http-port"`
	ServeFrontend     bool     `yaml:"serve-frontend"`
	// FirmwareUpdateEnabled shows the firmware update controls in the web UI and
	// accepts update requests. Disabled by default; the update backend is not implemented yet.
	FirmwareUpdateEnabled bool `yaml:"firmware-update-enabled"`
	// BulkSpectrumConcurrency caps concurrent bulk spectrum captures server-wide; 0 means unlimited.
	BulkSpectrumConcurrency int    `yaml:"bulk-spectrum-concurrency"`
	CMTSDiscoveryInterval   int    `yaml:"cmts-discovery-interval"`
	CMTSDiscoveryCleanup    int    `yaml:"cmts-discovery-cleanup-hours"`
	CMMacDiscoveryMethod    string `yaml:"cm-mac-discovery-method"` // "db" or "dns" ("snmp" only changes the location endpoint)
	CMMacDiscoveryDNS       struct {
		DNSPrefix    string `yaml:"dns-prefix"`
		DNSSuffix    string `yaml:"dns-suffix"`
		DNSMacFormat string `yaml:"dns-mac-format"`
	} `yaml:"cm-mac-discovery-dns"`
}

type DefaultSNMPConfig struct {
	SNMPVersion    string `yaml:"snmp_version"`
	ReadCommunity  string `yaml:"read_community"`
	WriteCommunity string `yaml:"write_community"`
	SecurityLevel  string `yaml:"security_level,omitempty"`
	Username       string `yaml:"username,omitempty"`
	AuthProtocol   string `yaml:"auth_protocol,omitempty"`
	AuthPassword   string `yaml:"auth_password,omitempty"`
	PrivProtocol   string `yaml:"priv_protocol,omitempty"`
	PrivPassword   string `yaml:"priv_password,omitempty"`
}

type SNMPConfig struct {
	DocsisToolkit DefaultServerConfig          `yaml:"docsis-toolkit"`
	Default       DefaultSNMPConfig            `yaml:"default"`
	CMTS          map[string]DefaultSNMPConfig `yaml:"cmts"` // Change to map
	ModemFirmware []ModemFirmware              `yaml:"modem-firmware"`
	Debug         bool                         `yaml:"debug"`
}
type ModemFirmware struct {
	Model     string          `yaml:"model"`
	Current   string          `yaml:"current"`   // the preferred, most recent firmware
	Firmwares []FirmwareEntry `yaml:"firmwares"` // list of firmwares for this model
}

type FirmwareEntry struct {
	Version     string `yaml:"version"`
	Filename    string `yaml:"filename"`
	UpgradePath string `yaml:"upgrade-path"` // either "current" or a specific firmware version
	Available   bool   `yaml:"avaliable"`    // note: "avaliable" as in your YAML
	Comment     string `yaml:"comment"`
}

var Config SNMPConfig

func LoadConfig(filename string) error {
	data, err := os.ReadFile(filename) // #nosec G304 -- path comes from the -c flag, chosen by the operator
	if err != nil {
		return fmt.Errorf("error reading config file: %w", err)
	}
	cfg := SNMPConfig{DocsisToolkit: DefaultServerConfig{
		CMTSDiscoveryInterval: 60,
		CMTSDiscoveryCleanup:  10,
	}}
	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return fmt.Errorf("error parsing config file: %w", err)
	}
	if interval := cfg.DocsisToolkit.CMTSDiscoveryInterval; interval <= 0 || int64(interval) > int64((1<<63-1)/time.Second) {
		return fmt.Errorf("cmts-discovery-interval must be a positive number of seconds within Go's duration range")
	}
	if hours := cfg.DocsisToolkit.CMTSDiscoveryCleanup; hours <= 0 || int64(hours) > (1<<63-1)/3600 {
		return fmt.Errorf("cmts-discovery-cleanup-hours must be a positive number of hours")
	}

	// Enable debug mode if specified in the config or environment variable
	if os.Getenv("DEBUG") == "true" {
		cfg.Debug = true
	}

	if cfg.Debug {
		logging.SetLevel(slog.LevelDebug)
	} else {
		logging.SetLevel(slog.LevelInfo)
	}

	Config = cfg
	LogDebug("Config loaded for %d CMTS endpoints", len(Config.CMTS))
	return nil
}

func GetCMTSConfig(hostname string) (*DefaultSNMPConfig, error) {
	normalizedHostname := strings.ToLower(strings.TrimSpace(hostname))

	// Lookup hostname in the CMTS map
	cmtsConfig, found := Config.CMTS[normalizedHostname]
	if found {
		return &cmtsConfig, nil
	}

	LogDebug("No matching CMTS configuration found for hostname: %s", hostname)
	return nil, fmt.Errorf("CMTS with hostname '%s' not found in configuration", hostname)
}

// LogDebug logs a debug message if debug mode is enabled
func LogDebug(message string, args ...interface{}) {
	if logging.Level() > slog.LevelDebug {
		return
	}
	logging.Logger().Debug(fmt.Sprintf(message, args...))
}
