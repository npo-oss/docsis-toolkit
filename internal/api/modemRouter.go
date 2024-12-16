package api

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

// Used for resolveModemAddress
const (
	dnsRetryCount    = 3                      // Number of DNS retry attempts
	dnsRetryInterval = 100 * time.Millisecond // Interval between retries
)

// getModemAddress converts a given modem ID in IP, hostname, or MAC address format to the expected hostname format
func getModemAddress(modemID string) (string, error) {
	// Regular expressions for different MAC address formats
	colonMac := regexp.MustCompile(`^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
	dotMac := regexp.MustCompile(`^([0-9A-Fa-f]{4}\.){2}[0-9A-Fa-f]{4}$`)
	dashMac := regexp.MustCompile(`^([0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}$`)

	// Check if modemID matches any MAC address format
	switch {
	case colonMac.MatchString(modemID):
		modemID = strings.ReplaceAll(modemID, ":", "-")
	case dotMac.MatchString(modemID):
		modemID = strings.ReplaceAll(modemID, ".", "")
		modemID = fmt.Sprintf("%s-%s-%s-%s-%s-%s", modemID[0:2], modemID[2:4], modemID[4:6], modemID[6:8], modemID[8:10], modemID[10:])
	case dashMac.MatchString(modemID):
		// Already in dashed format, no conversion needed
	default:
		// If it doesn’t match a MAC address format, assume it’s an IP/hostname
		return modemID, nil
	}

	// Format MAC-based hostname
	return fmt.Sprintf("cm-%s.example.com", modemID), nil
}

// resolveModemAddress attempts to resolve the modemID to an IP address with retries
func resolveModemAddress(modemID string) (string, error) {
	// Format the modem ID if it's a MAC address
	if strings.ContainsAny(modemID, ":-.") {
		modemID, _ = getModemAddress(modemID)
	}

	// Randomly select a nameserver from the configuration
	nameservers := config.Config.DocsisToolkit.Nameservers
	if len(nameservers) == 0 {
		return "", fmt.Errorf("no nameservers configured")
	}
	rand.Seed(time.Now().UnixNano())
	selectedNameserver := nameservers[rand.Intn(len(nameservers))]

	// Create a custom DNS resolver with the selected nameserver
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{}
			return d.DialContext(ctx, network, fmt.Sprintf("%s:53", selectedNameserver))
		},
	}

	// Perform DNS resolution with retries
	var ip string
	for attempt := 1; attempt <= dnsRetryCount; attempt++ {
		// Attempt DNS resolution
		ips, err := resolver.LookupIP(context.Background(), "ip", modemID)
		if err == nil && len(ips) > 0 {
			ip = ips[0].String()
			break // Success, exit loop
		}

		// Log the error and retry after a delay
		log.Printf("DNS resolution attempt %d for %s using %s failed: %v", attempt, modemID, selectedNameserver, err)
		if attempt < dnsRetryCount {
			time.Sleep(dnsRetryInterval)
		} else {
			return "", fmt.Errorf("DNS resolution failed for %s after %d attempts", modemID, dnsRetryCount)
		}
	}
	log.Printf("Successfully resolved %s to IP %s using %s", modemID, ip, selectedNameserver)
	return ip, nil
}

// ModemRouter directs requests to specific modem functions based on URL
func ModemRouter(w http.ResponseWriter, r *http.Request) {
	// Split the URL path to extract modemID and function
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path format. Use /api/modem/<modemID>/<function>", http.StatusBadRequest)
		return
	}

	modemID := pathParts[3]
	function := ""
	if len(pathParts) > 4 {
		function = pathParts[4]
	}

	// Attempt to resolve the modemID
	resolvedIP, err := resolveModemAddress(modemID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Error resolving modem address: %v", err), http.StatusInternalServerError)
		return
	}
	// Parse and sanitize query parameters
	queryParams, err := parseAndSanitizeQueryParams(r.URL.Query(), function)
	if err != nil {
		http.Error(w, fmt.Sprintf("Invalid query parameters: %v", err), http.StatusBadRequest)
		return
	}

	// Route to appropriate handler based on function
	switch function {
	case "status":
		modem.ModemStatusHandler(w, r, resolvedIP)
	case "location":
		modem.ModemLocationHandler(w, r, resolvedIP)
	case "rfchannel":
		modem.ModemRfChannelHandler(w, r, resolvedIP)
	case "spectrum":
		tftpEnabled := queryParams["force_tftp"].(bool)
		modem.ModemSpectrumHandler(w, r, resolvedIP, tftpEnabled)
	case "ofdmapreeq":
		modem.ModemOfdmaPreEqHandler(w, r, resolvedIP)
	case "atdmapreeq":
		modem.ModemAtdmaPreEqHandler(w, r, resolvedIP)
	case "ofdmconst":
		modem.ModemOfdmConstHandler(w, r, resolvedIP)
	case "ofdmdsmer":
		modem.ModemOfdmMerHandler(w, r, resolvedIP)
	default:
		http.Error(w, "Unsupported function: "+function, http.StatusNotFound)
	}
}

// This function is designed to sanitize user input
func parseAndSanitizeQueryParams(queryParams map[string][]string, function string) (map[string]interface{}, error) {
	sanitized := make(map[string]interface{})
	// Setup defaults value is optional
	sanitized["force_tftp"] = false
	// Sanitasation Logic
	for key, values := range queryParams {
		if len(values) == 0 {
			continue
		}

		value := values[0] // Use the first value
		switch function {
		case "spectrum":
			if key == "force_tftp" {
				switch value {
				case "true":
					sanitized["force_tftp"] = true
				default:
					sanitized["force_tftp"] = false
				}
			}
			//} else if key == "timeout" {
			//	// Convert timeout to an integer
			//	timeout, err := strconv.Atoi(value)
			//	if err != nil {
			//		return nil, fmt.Errorf("invalid timeout value: %s", value)
			//	}
			//	sanitized[key] = timeout
			//}
		default:
			// Do nothing
		}
	}

	return sanitized, nil
}
