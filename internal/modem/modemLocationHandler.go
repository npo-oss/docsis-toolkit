package modem

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/mib"
	"github.com/npo-oss/docsis-toolkit/internal/modemLocator"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// ModemLocatorResponse defines the JSON response structure
type ModemLocatorResponse struct {
	ModemID       string                     `json:"modem_id"`
	CMMAC         string                     `json:"cm_mac"`
	ModemLocation modemLocator.ModemLocation `json:"modem_location"` // Embedded ModemLocation
}

// ModemLocatorHandler handles requests to locate a modem and returns detailed location information
func ModemLocationHandler(w http.ResponseWriter, r *http.Request, modemID string) {
	// Discover the MAC address using the configured method (DNS or SNMP)
	cmMacBytes, err := FindModemMac(modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to discover CM MAC address for modem ID %s: %v", modemID, err), http.StatusInternalServerError)
		return
	}
	// Locate the modem across CMTS configurations
	modemLocation, err := modemLocator.LocateModem(cmMacBytes)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to locate modem with MAC %s: %v", cmMacBytes, err), http.StatusInternalServerError)
		return
	}
	// Convert MAC address to string for response
	cmMac := parseMAC(cmMacBytes)

	// Prepare the response
	response := ModemLocatorResponse{
		ModemID:       modemID,
		CMMAC:         cmMac,
		ModemLocation: *modemLocation,
	}

	// Send the response as JSON
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		config.LogDebug("Failed to send response: %v", err)
		http.Error(w, "Failed to send response", http.StatusInternalServerError)
	}
}

// FindModemMac discovers the MAC address of a modem using reverse DNS or SNMP, based on the configuration.
func FindModemMac(modemID string) ([]byte, error) {
	method := strings.ToLower(config.Config.DocsisToolkit.CMMacDiscoveryMethod)

	if method == "dns" {
		// Perform a reverse DNS lookup
		hostname, err := reverseDNSLookup(modemID)
		if err != nil {
			return nil, fmt.Errorf("failed to perform reverse DNS lookup for %s: %v", modemID, err)
		}

		config.LogDebug("Reverse DNS lookup result for %s: %s", modemID, hostname)

		// Extract the MAC address from the hostname
		mac, err := extractMacFromHostname(hostname)
		if err != nil {
			return nil, fmt.Errorf("failed to extract MAC address from hostname: %v", err)
		}
		return mac, nil
	}

	if method == "snmp" {
		// Use SNMP to retrieve the MAC address
		snmpClient, err := snmp.NewSNMPClient(modemID, &config.Config.Default)
		if err != nil {
			return nil, fmt.Errorf("failed to create SNMP client: %v", err)
		}
		defer snmpClient.Conn.Close()

		// Query for the MAC address
		result, err := snmpClient.Get([]string{mib.IfPhysAddress + ".2"})
		if err != nil || len(result.Variables) == 0 || result.Variables[0].Value == nil {
			return nil, fmt.Errorf("failed to retrieve MAC address via SNMP for modem ID %s", modemID)
		}

		// Parse the MAC address from the SNMP result
		mac, ok := result.Variables[0].Value.([]byte)
		if !ok {
			return nil, fmt.Errorf("invalid MAC address format returned by SNMP for modem ID %s", modemID)
		}
		return mac, nil
	}

	if method == "db" {
		dbExt := db.GetDBExt()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		macString, err := dbExt.GetModemMacByIP(ctx, modemID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("no modem entry found for IP %s", modemID)
			}
			return nil, fmt.Errorf("failed to retrieve MAC from database for modem ID %s: %w", modemID, err)
		}
		mac, err := hex.DecodeString(macString)
		if err != nil {
			return nil, fmt.Errorf("failed to decode MAC from database for modem ID %s: %w", modemID, err)
		}
		return mac, nil
	}

	return nil, fmt.Errorf("unsupported cm-mac-discovery-method: %s", method)
}

// reverseDNSLookup performs a reverse DNS lookup using a custom resolver and nameservers from the configuration.
func reverseDNSLookup(modemID string) (string, error) {
	nameservers := config.Config.DocsisToolkit.Nameservers
	if len(nameservers) == 0 {
		return "", fmt.Errorf("no nameservers configured")
	}

	// Randomly select a nameserver
	rand.Seed(time.Now().UnixNano())
	selectedNameserver := nameservers[rand.Intn(len(nameservers))]

	// Create a custom DNS resolver
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{}
			return d.DialContext(ctx, network, fmt.Sprintf("%s:53", selectedNameserver))
		},
	}

	// Perform the reverse DNS lookup
	hostnames, err := resolver.LookupAddr(context.Background(), modemID)
	if err != nil || len(hostnames) == 0 {
		return "", fmt.Errorf("reverse DNS lookup failed for %s: %v", modemID, err)
	}
	return hostnames[0], nil
}

// extractMacFromHostname parses a MAC address from a reverse DNS hostname.
func extractMacFromHostname(hostname string) ([]byte, error) {
	// Clean the hostname by removing prefix and suffix
	dnsPrefix := strings.ToLower(config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSPrefix)
	dnsSuffix := strings.ToLower(config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSSuffix)

	hostname = strings.ToLower(hostname)
	hostname = strings.TrimPrefix(hostname, dnsPrefix)
	hostname = strings.TrimSuffix(hostname, "."+dnsSuffix)

	// Parse the MAC based on the format
	format := config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSMacFormat
	var regexPattern string

	switch strings.ToUpper(format) {
	case "FF-FF-FF-FF-FF-FF":
		regexPattern = `([0-9A-Fa-f]{2})-([0-9A-Fa-f]{2})-([0-9A-Fa-f]{2})-([0-9A-Fa-f]{2})-([0-9A-Fa-f]{2})-([0-9A-Fa-f]{2})`
	case "FF.FF.FF.FF.FF.FF":
		regexPattern = `([0-9A-Fa-f]{2})\.([0-9A-Fa-f]{2})\.([0-9A-Fa-f]{2})\.([0-9A-Fa-f]{2})\.([0-9A-Fa-f]{2})\.([0-9A-Fa-f]{2})`
	case "FFFFFFFFFFFF":
		regexPattern = `([0-9A-Fa-f]{12})`
	default:
		return nil, fmt.Errorf("unsupported MAC format: %s", format)
	}

	// Match the pattern
	re := regexp.MustCompile(regexPattern)
	matches := re.FindStringSubmatch(hostname)
	if len(matches) < 2 {
		return nil, fmt.Errorf("failed to parse MAC from hostname %s with format %s", hostname, format)
	}

	// Join the matched parts and decode the MAC address
	var macString string
	if format == "FFFFFFFFFFFF" {
		macString = matches[1]
	} else {
		macString = strings.Join(matches[1:], "")
	}

	mac, err := hex.DecodeString(macString)
	if err != nil {
		return nil, fmt.Errorf("failed to decode MAC address: %v", err)
	}
	return mac, nil
}
