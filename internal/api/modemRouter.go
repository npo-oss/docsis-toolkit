package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

// Used for resolveModemAddress
const (
	dnsRetryCount    = 3                      // Number of DNS retry attempts
	dnsRetryInterval = 100 * time.Millisecond // Interval between retries
)

var macSanitizer = regexp.MustCompile(`[^0-9A-Fa-f]`)

func normalizeMAC(modemID string) (string, error) {
	clean := macSanitizer.ReplaceAllString(modemID, "")
	if len(clean) != 12 {
		return "", fmt.Errorf("invalid MAC address: %s", modemID)
	}
	return strings.ToUpper(clean), nil
}

// getModemAddress converts a given modem ID in IP, hostname, or MAC address format to the expected hostname format
func getModemAddress(modemID string) (string, error) {
	// If modemID is a valid IP, return unchanged.
	if ip := net.ParseIP(modemID); ip != nil {
		return modemID, nil
	}

	// Define regex patterns for known MAC address formats.
	colonMac := regexp.MustCompile(`^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
	dotMac := regexp.MustCompile(`^([0-9A-Fa-f]{4}\.){2}[0-9A-Fa-f]{4}$`)
	dashMac := regexp.MustCompile(`^([0-9A-Fa-f]{2}-){5}[0-9A-Fa-f]{2}$`)
	plainMac := regexp.MustCompile(`^[0-9A-Fa-f]{12}$`)

	// If modemID does not match any of the known MAC formats, assume it's an FQDN/hostname.
	if !colonMac.MatchString(modemID) && !dotMac.MatchString(modemID) && !dashMac.MatchString(modemID) && !plainMac.MatchString(modemID) {
		return modemID, nil
	}

	// Normalize: remove all non-hex characters and convert to uppercase.
	normalizedMAC := regexp.MustCompile(`[^0-9A-Fa-f]`).ReplaceAllString(modemID, "")
	normalizedMAC = strings.ToUpper(normalizedMAC)
	if len(normalizedMAC) != 12 {
		return "", fmt.Errorf("invalid MAC address: %s", modemID)
	}

	// Determine desired output format from configuration.
	// For example, config may contain "dns-mac-format": "FF-FF-FF-FF-FF-FF" or "FFFF.FFFF.FFFF"
	fmtStr := config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSMacFormat
	var groupSize int
	var sep string

	switch {
	case strings.Contains(fmtStr, "-"):
		groupSize = 2
		sep = "-"
	case strings.Contains(fmtStr, ":"):
		groupSize = 2
		sep = ":"
	case strings.Contains(fmtStr, "."):
		groupSize = 4
		sep = "."
	default:
		// If no recognizable separator is present, return normalized MAC as is.
		return fmt.Sprintf("%s%s%s",
			config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSPrefix,
			normalizedMAC,
			config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSSuffix), nil
	}

	// Split normalized MAC into groups and join with the desired separator.
	var groups []string
	for i := 0; i < len(normalizedMAC); i += groupSize {
		groups = append(groups, normalizedMAC[i:i+groupSize])
	}
	formattedMAC := strings.Join(groups, sep)

	// Return the final modem address with configured DNS prefix and suffix.
	return fmt.Sprintf("%s%s%s",
		config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSPrefix,
		formattedMAC,
		config.Config.DocsisToolkit.CMMacDiscoveryDNS.DNSSuffix), nil
}

// resolveModemAddress attempts to resolve the modemID to an IP address with retries
func resolveModemAddress(modemID string) (string, error) {
	if ip := net.ParseIP(modemID); ip != nil {
		return modemID, nil
	}

	method := strings.ToLower(config.Config.DocsisToolkit.CMMacDiscoveryMethod)
	if method == "db" {
		normalized, err := normalizeMAC(modemID)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			ip, err := db.GetDBExt().GetModemIPByMac(ctx, normalized)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return "", fmt.Errorf("no modem entry found for MAC %s", normalized)
				}
				return "", fmt.Errorf("database lookup failed for MAC %s: %w", normalized, err)
			}
			if ip == "" {
				return "", fmt.Errorf("no IP recorded for MAC %s", normalized)
			}
			return ip, nil
		}
	}

	// Format the modem ID if it's a MAC address
	modemID, _ = getModemAddress(modemID)
	logger := logging.Logger().With(slog.String("modem_id", modemID))

	// Get nameservers from config.
	nameservers := config.Config.DocsisToolkit.Nameservers
	if len(nameservers) == 0 {
		incDNSError("none")
		return "", fmt.Errorf("no nameservers configured")
	}
	var (
		nsIndex int
		nsMu    sync.Mutex
	)
	// Use round-robin to select a nameserver.
	nsMu.Lock()
	selectedNameserver := nameservers[nsIndex%len(nameservers)]
	nsIndex++
	nsMu.Unlock()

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
		attemptStart := time.Now()
		ips, err := resolver.LookupIP(context.Background(), "ip", modemID)
		if err == nil && len(ips) > 0 {
			ip = ips[0].String()
			observeDNSDuration(selectedNameserver, "success", time.Since(attemptStart))
			break
		}
		observeDNSDuration(selectedNameserver, "error", time.Since(attemptStart))

		logger.Warn("dns resolution attempt failed", slog.Int("attempt", attempt), slog.String("nameserver", selectedNameserver), slog.Any("err", err))
		if attempt < dnsRetryCount {
			time.Sleep(dnsRetryInterval)
		} else {
			incDNSError(selectedNameserver)
			return "", fmt.Errorf("DNS resolution failed for %s after %d attempts", modemID, dnsRetryCount)
		}
	}
	logger.Info("resolved modem address", slog.String("ip", ip), slog.String("nameserver", selectedNameserver))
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

	// Bulk spectrum endpoint: POST /api/modem/bulk/spectrum
	if pathParts[3] == "bulk" && len(pathParts) > 4 && pathParts[4] == "spectrum" && r.Method == http.MethodPost {
		// --- Read and parse the incoming JSON body ---
		var bulkReq modem.BulkRequest
		if err := json.NewDecoder(r.Body).Decode(&bulkReq); err != nil {
			http.Error(w, fmt.Sprintf("invalid request body: %v", err), http.StatusBadRequest)
			return
		}

		// --- Resolve each modem ID to IP/FQDN ---
		resolved := make([]string, 0, len(bulkReq.Modems))
		//var unresolved []string

		for _, id := range bulkReq.Modems {
			ip, err := resolveModemAddress(id)
			if err != nil {
				// possibly keep track of modems we couldn't resolve so the handler can report them
				//unresolved = append(unresolved, id)
				continue
			}
			resolved = append(resolved, ip)
		}
		bulkReq.Modems = resolved

		// --- Rebuild the JSON request body with resolved addresses ---
		buf := new(bytes.Buffer)
		if err := json.NewEncoder(buf).Encode(bulkReq); err != nil {
			http.Error(w, fmt.Sprintf("failed to encode modified request: %v", err), http.StatusInternalServerError)
			return
		}
		// Replace the original request body with the resolved one
		r.Body = io.NopCloser(buf)

		modem.ModemSpectrumBulkHandler(w, r)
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
	case "avaliableFW":
		modem.ModemAvaliableFwUpdateHandler(w, r, resolvedIP)
	//case "updateFW":
	//	fwString := queryParams["fwString"].(string)
	//	fmt.Println(fwString)
	//	modem.ModemFwUpdateHandler(w, r, resolvedIP, fwString)
	case "location":
		modem.ModemLocationHandler(w, r, resolvedIP)
	case "rfchannel":
		modem.ModemRfChannelHandler(w, r, resolvedIP)
	case "spectrum":
		tftpEnabled := queryParams["force_tftp"].(bool)
		// Build setup values from sanitized map
		setup := modem.SpectrumSetup{
			InactivityTimeout:           queryParams["inactivity_timeout"].(int),
			FirstSegmentCenterFrequency: queryParams["first_segment_center_frequency_hz"].(uint32),
			LastSegmentCenterFrequency:  queryParams["last_segment_center_frequency_hz"].(uint32),
			SegmentFrequencySpan:        queryParams["segment_frequency_span_hz"].(uint32),
			NumBinsPerSegment:           queryParams["num_bins_per_segment"].(uint32),
			WindowFunction:              queryParams["window_function"].(int),
			NumberOfAverages:            queryParams["number_of_averages"].(uint),
		}
		modem.ModemSpectrumHandler(w, r, resolvedIP, tftpEnabled, setup)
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
	// Spectrum defaults
	if function == "spectrum" {
		sanitized["inactivity_timeout"] = 60
		sanitized["first_segment_center_frequency_hz"] = uint32(112500000)
		sanitized["last_segment_center_frequency_hz"] = uint32(1212500000)
		sanitized["segment_frequency_span_hz"] = uint32(25000000)
		sanitized["num_bins_per_segment"] = uint32(128)
		sanitized["window_function"] = 1
		sanitized["number_of_averages"] = uint(4)
	}
	// Sanitasation Logic
	for key, values := range queryParams {
		if len(values) == 0 {
			continue
		}

		value := values[0] // Use the first value
		switch function {
		case "spectrum":
			switch key {
			case "force_tftp":
				switch value {
				case "true":
					sanitized["force_tftp"] = true
				default:
					sanitized["force_tftp"] = false
				}
			case "inactivity_timeout":
				if iv, err := strconv.Atoi(value); err == nil && iv > 0 {
					sanitized["inactivity_timeout"] = iv
				} else {
					return nil, fmt.Errorf("invalid inactivity_timeout: %q", value)
				}
			case "first_segment_center_frequency_hz":
				if v, err := strconv.ParseUint(value, 10, 32); err == nil && v > 0 {
					sanitized["first_segment_center_frequency_hz"] = uint32(v)
				} else {
					return nil, fmt.Errorf("invalid first_segment_center_frequency_hz: %q", value)
				}
			case "last_segment_center_frequency_hz":
				if v, err := strconv.ParseUint(value, 10, 32); err == nil && v > 0 {
					sanitized["last_segment_center_frequency_hz"] = uint32(v)
				} else {
					return nil, fmt.Errorf("invalid last_segment_center_frequency_hz: %q", value)
				}
			case "segment_frequency_span_hz":
				if v, err := strconv.ParseUint(value, 10, 32); err == nil && v > 0 {
					sanitized["segment_frequency_span_hz"] = uint32(v)
				} else {
					return nil, fmt.Errorf("invalid segment_frequency_span_hz: %q", value)
				}
			case "num_bins_per_segment":
				if v, err := strconv.ParseUint(value, 10, 32); err == nil && v > 0 {
					sanitized["num_bins_per_segment"] = uint32(v)
				} else {
					return nil, fmt.Errorf("invalid num_bins_per_segment: %q", value)
				}
			case "window_function":
				if iv, err := strconv.Atoi(value); err == nil && iv >= 0 {
					sanitized["window_function"] = iv
				} else {
					return nil, fmt.Errorf("invalid window_function: %q", value)
				}
			case "number_of_averages":
				if v, err := strconv.ParseUint(value, 10, 32); err == nil && v > 0 {
					sanitized["number_of_averages"] = uint(v)
				} else {
					return nil, fmt.Errorf("invalid number_of_averages: %q", value)
				}
			}
		case "fwupdate":
			// For firmware update, we expect a key "fwString" that must only contain printable characters.
			if key == "fwString" {
				for _, r := range value {
					if !unicode.IsPrint(r) {
						return nil, fmt.Errorf("fwString contains non-printable character: %q", r)
					}
				}
				sanitized["fwString"] = value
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
	if function == "spectrum" {
		// Cross-field validation
		first := sanitized["first_segment_center_frequency_hz"].(uint32)
		last := sanitized["last_segment_center_frequency_hz"].(uint32)
		if last < first {
			return nil, fmt.Errorf("last_segment_center_frequency_hz must be >= first_segment_center_frequency_hz")
		}
	}
	if function == "fwupdate" {
		if _, ok := sanitized["fwString"]; !ok {
			sanitized["fwString"] = ""
		}
	}
	return sanitized, nil
}
