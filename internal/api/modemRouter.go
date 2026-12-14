package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/httpjson"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
)

// Used for resolveModemAddress
const (
	dnsRetryCount    = 3                      // Number of DNS retry attempts
	dnsRetryInterval = 100 * time.Millisecond // Interval between retries
	dnsLookupTimeout = 2 * time.Second        // Per lookup, so a dead nameserver does not block failover
)

var macPattern = regexp.MustCompile(`(?i)^(?:[0-9a-f]{12}|(?:[0-9a-f]{2}:){5}[0-9a-f]{2}|(?:[0-9a-f]{2}-){5}[0-9a-f]{2}|(?:[0-9a-f]{4}\.){2}[0-9a-f]{4})$`)
var hostPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+(?:\.[a-zA-Z0-9_-]+)*\.?$`)
var errModemOffline = errors.New("modem is offline")
var errUnknownModem = errors.New("unknown modem")

func modemHostname(mac string) string {
	dns := config.Config.DocsisToolkit.CMMacDiscoveryDNS
	size, sep := 12, ""
	switch {
	case strings.Contains(dns.DNSMacFormat, "-"):
		size, sep = 2, "-"
	case strings.Contains(dns.DNSMacFormat, ":"):
		size, sep = 2, ":"
	case strings.Contains(dns.DNSMacFormat, "."):
		size, sep = 4, "."
	}
	var groups []string
	for i := 0; i < len(mac); i += size {
		groups = append(groups, mac[i:i+size])
	}
	return dns.DNSPrefix + strings.Join(groups, sep) + dns.DNSSuffix
}

// resolveModemAddress attempts to resolve the modemID to an IP address with retries
func resolveModemAddress(parent context.Context, modemID string) (string, error) {
	if ip := net.ParseIP(modemID); ip != nil {
		if ip.IsUnspecified() {
			return "", errModemOffline
		}
		return modemID, nil
	}

	if macPattern.MatchString(modemID) {
		normalized := strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(modemID))
		if strings.EqualFold(config.Config.DocsisToolkit.CMMacDiscoveryMethod, "db") {
			ctx, cancel := context.WithTimeout(parent, 2*time.Second)
			defer cancel()

			ip, err := db.GetDBExt().GetModemIPByMac(ctx, normalized)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return "", errUnknownModem
				}
				return "", fmt.Errorf("database lookup failed for MAC %s: %w", normalized, err)
			}
			if ip == "" {
				return "", fmt.Errorf("no IP recorded for MAC %s", normalized)
			}
			if parsed := net.ParseIP(ip); parsed == nil || parsed.IsUnspecified() {
				return "", fmt.Errorf("MAC %s: %w", normalized, errModemOffline)
			}
			return ip, nil
		}
		modemID = modemHostname(normalized)
	}
	logger := logging.Logger().With(slog.String("modem_id", modemID))

	// Get nameservers from config.
	nameservers := config.Config.DocsisToolkit.Nameservers
	if len(nameservers) == 0 {
		incDNSError("none")
		return "", fmt.Errorf("no nameservers configured")
	}
	// Try every nameserver in turn, for up to dnsRetryCount rounds.
	for attempt := 1; attempt <= dnsRetryCount; attempt++ {
		for _, ns := range nameservers {
			if parent.Err() != nil {
				return "", parent.Err()
			}
			resolver := &net.Resolver{
				PreferGo: true,
				Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, network, net.JoinHostPort(ns, "53"))
				},
			}
			ctx, cancel := context.WithTimeout(parent, dnsLookupTimeout)
			start := time.Now()
			ips, err := resolver.LookupIP(ctx, "ip", modemID)
			cancel()
			if parent.Err() != nil {
				return "", parent.Err()
			}
			if err == nil && len(ips) > 0 {
				observeDNSDuration(ns, "success", time.Since(start))
				logger.Info("resolved modem address", slog.String("ip", ips[0].String()), slog.String("nameserver", ns))
				if ips[0].IsUnspecified() {
					return "", errModemOffline
				}
				return ips[0].String(), nil
			}
			observeDNSDuration(ns, "error", time.Since(start))
			logger.Warn("dns resolution attempt failed", slog.Int("attempt", attempt), slog.String("nameserver", ns), slog.Any("err", err))
		}
		if attempt < dnsRetryCount {
			select {
			case <-parent.Done():
				return "", parent.Err()
			case <-time.After(dnsRetryInterval):
			}
		}
	}
	for _, ns := range nameservers {
		incDNSError(ns)
	}
	return "", fmt.Errorf("DNS resolution failed for %s after %d attempts on %d nameservers", modemID, dnsRetryCount, len(nameservers))
}

type modemHandler func(http.ResponseWriter, *http.Request, string)

func serveModem(w http.ResponseWriter, r *http.Request, h modemHandler) {
	id := r.PathValue("id")
	if !validID(id) {
		httpjson.Error(w, 400, "Invalid modem ID")
		return
	}
	addr, err := resolveModemAddress(r.Context(), id)
	if err != nil {
		if errors.Is(err, errUnknownModem) {
			httpjson.Error(w, 404, "Unknown modem")
		} else if errors.Is(err, errModemOffline) {
			httpjson.Error(w, 503, "Modem is offline")
		} else {
			httpjson.Failure(w, 502, "Modem address resolution failed", err)
		}
		return
	}
	h(w, r, addr)
}

func validID(id string) bool {
	return len(id) <= 253 && (net.ParseIP(id) != nil || macPattern.MatchString(id) || hostPattern.MatchString(id))
}

func capture(w http.ResponseWriter, r *http.Request, kind string) {
	switch kind {
	case "spectrum":
		opts := defaultSpectrum()
		if readOptions(w, r, &opts) && validSpectrum(w, opts.Setup) {
			serveModem(w, r, func(w http.ResponseWriter, r *http.Request, id string) {
				modem.ModemSpectrumHandler(w, r, id, opts)
			})
		}
	case "ofdm-constellation":
		var opts struct {
			Offset int `json:"modulation_order_offset"`
		}
		if !readOptions(w, r, &opts) {
			return
		}
		if opts.Offset < 0 || opts.Offset > 10 {
			httpjson.Error(w, 400, "modulation_order_offset must be 0–10")
			return
		}
		serveModem(w, r, func(w http.ResponseWriter, r *http.Request, id string) {
			modem.ModemOfdmConstHandler(w, r, id, opts.Offset)
		})
	default:
		if !readOptions(w, r, &struct{}{}) {
			return
		}
		h := modem.ModemOfdmaPreEqHandler
		if kind == "ofdm-rxmer" {
			h = modem.ModemOfdmMerHandler
		}
		serveModem(w, r, h)
	}
}

func defaultSpectrum() modem.SpectrumOptions {
	return modem.SpectrumOptions{Setup: modem.SpectrumSetup{
		InactivityTimeout: 60, FirstSegmentCenterFrequency: 112500000,
		LastSegmentCenterFrequency: 1212500000, SegmentFrequencySpan: 25000000,
		NumBinsPerSegment: 128, WindowFunction: 1, NumberOfAverages: 4,
	}}
}

// DOCS-IF3-MIB spectrum analysis controls. Device-specific tuning limits still apply.
func validSpectrum(w http.ResponseWriter, s modem.SpectrumSetup) bool {
	var message string
	switch {
	case s.InactivityTimeout < 0 || s.InactivityTimeout > 86400:
		message = "inactivity_timeout_s must be 0–86400"
	case s.FirstSegmentCenterFrequency == 0 || s.LastSegmentCenterFrequency < s.FirstSegmentCenterFrequency:
		message = "Expected positive, ordered segment centers"
	case s.SegmentFrequencySpan < 1e6 || s.SegmentFrequencySpan > 900e6:
		message = "segment_frequency_span_hz must be 1000000–900000000"
	case s.NumBinsPerSegment < 2 || s.NumBinsPerSegment > 2048:
		message = "num_bins_per_segment must be 2–2048"
	case s.WindowFunction < 0 || s.WindowFunction > 7:
		message = "window_function must be 0–7"
	case s.NumberOfAverages < 1 || s.NumberOfAverages > 1000:
		message = "number_of_averages must be 1–1000"
	default:
		return true
	}
	httpjson.Error(w, 400, message)
	return false
}

const maxWorkers = 300

func bulkSpectrum(w http.ResponseWriter, r *http.Request) {
	req := modem.BulkRequest{SpectrumOptions: defaultSpectrum(), Timeout: 30}
	if !readOptions(w, r, &req) || !validSpectrum(w, req.Setup) {
		return
	}
	if len(req.Modems) == 0 || req.Timeout < 1 || req.Timeout > 300 || req.Concurrency != nil && (*req.Concurrency < 1 || *req.Concurrency > maxWorkers) {
		httpjson.Error(w, 400, "Expected modems, concurrency of 1–300 and timeout_s of 1–300")
		return
	}
	for _, id := range req.Modems {
		if !validID(id) {
			httpjson.Error(w, 400, "Invalid modem ID")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(req.Timeout)*time.Second)
	defer cancel()
	resp := runBulk(ctx, req, modem.CaptureBulkSpectrum)
	if r.Context().Err() != nil {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		logging.Logger().Error("bulk spectrum response failed", slog.Any("err", err))
	}
}

// Bound live workers independently of the size of the domain. The default matches
// six simultaneous browser connections with 50 targets each.
func runBulk(ctx context.Context, req modem.BulkRequest, capture func(context.Context, string, string, modem.SpectrumOptions) (modem.SpectrumResponse, *modem.BulkError)) modem.BulkResponse {
	limit := maxWorkers
	if req.Concurrency != nil {
		limit = *req.Concurrency
	}
	type outcome struct {
		index   int
		result  modem.SpectrumResponse
		failure *modem.BulkError
	}
	out := make(chan outcome, min(limit, len(req.Modems)))
	var next atomic.Int64
	var seen sync.Map
	for range cap(out) {
		go func() {
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= len(req.Modems) {
					return
				}
				id := req.Modems[i]
				o := outcome{index: i}
				addr, err := resolveModemAddress(ctx, id)
				if err != nil {
					reason := "unresolved"
					if errors.Is(err, errModemOffline) {
						reason = "offline"
					}
					o.failure = &modem.BulkError{ModemID: id, Reason: reason, Error: "Modem address unavailable"}
				} else if _, duplicate := seen.LoadOrStore(net.ParseIP(addr).String(), true); duplicate {
					o.failure = &modem.BulkError{ModemID: id, Reason: "duplicate", Error: "Duplicate modem address"}
				} else if ctx.Err() == nil {
					o.result, o.failure = capture(ctx, id, addr, req.SpectrumOptions)
				}
				if ctx.Err() != nil {
					return
				}
				select {
				case out <- o:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	resp := modem.BulkResponse{Results: []modem.SpectrumResponse{}, Errors: []modem.BulkError{}}
	done := make([]bool, len(req.Modems))
	for range req.Modems {
		select {
		case o := <-out:
			done[o.index] = true
			if o.failure != nil {
				resp.Errors = append(resp.Errors, *o.failure)
			} else {
				resp.Results = append(resp.Results, o.result)
			}
		case <-ctx.Done():
			for i, id := range req.Modems {
				if !done[i] {
					resp.Errors = append(resp.Errors, modem.BulkError{ModemID: id, Reason: "timeout", Error: "Capture deadline reached"})
				}
			}
			return resp
		}
	}
	return resp
}
