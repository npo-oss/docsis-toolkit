package config

import (
	"fmt"
	"io/ioutil"
	"log"
	"math/rand"
	"os"
	"time"

	"gopkg.in/yaml.v2"
)

type DefaultServerConfig struct {
	Nameservers   []string `yaml:"nameservers"`
	TFTPServer    string   `yaml:"tftp-server"`
	TFTPMethod    string   `yaml:"tftp-method"`
	HTTPPort      int      `yaml:"http-port"`
	ServeFrontend bool     `yaml:"serve-frontend"`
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
	DocsisToolkit DefaultServerConfig `yaml:"docsis-toolkit"`
	Default       DefaultSNMPConfig   `yaml:"default"`
	CMTS          []DefaultSNMPConfig `yaml:"cmts"`
	Debug         bool                `yaml:"debug"`
}

var Config SNMPConfig

func LoadConfig(filename string) error {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("error reading config file: %w", err)
	}
	err = yaml.Unmarshal(data, &Config)
	if err != nil {
		return fmt.Errorf("error parsing config file: %w", err)
	}

	// Enable debug mode if specified in the config or environment variable
	if os.Getenv("DEBUG") == "true" {
		Config.Debug = true
	}

	// Seed the random number generator (used for selecting a random nameserver)
	rand.Seed(time.Now().UnixNano())

	LogDebug("Config loaded: SNMP Version = %s, Read Community = %s", Config.Default.SNMPVersion, Config.Default.ReadCommunity)
	LogDebug("Nameservers: %v", Config.DocsisToolkit.Nameservers)
	LogDebug("TFTP Server + HTTP Server: %v", Config.DocsisToolkit.TFTPServer)
	return nil
}

// LogDebug logs a debug message if debug mode is enabled
func LogDebug(message string, args ...interface{}) {
	if Config.Debug {
		log.Printf("[DEBUG] "+message, args...)
	}
}

// Initialize logger to output to console
func init() {
	log.SetOutput(os.Stdout)
}
