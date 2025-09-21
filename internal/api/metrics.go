package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	apiRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "requests_total",
			Help:      "Total HTTP requests handled by API routers.",
		},
		[]string{"route", "method", "status"},
	)

	apiRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "request_duration_seconds",
			Help:      "Duration of API HTTP requests.",
			Buckets:   []float64{0.01, 0.02, 0.05, 0.1, 0.25, 0.5, 1, 2, 5},
		},
		[]string{"route", "method", "status"},
	)

	apiResponseSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "response_size_bytes",
			Help:      "Size of API HTTP responses in bytes.",
			Buckets:   []float64{128, 512, 1024, 2048, 4096, 8192, 16384, 32768, 65536},
		},
		[]string{"route", "method", "status"},
	)

	apiRequestsInFlight = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "requests_in_flight",
			Help:      "Current number of HTTP requests being served per route.",
		},
		[]string{"route", "method"},
	)

	apiDNSResolutionDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "dns_resolution_duration_seconds",
			Help:      "Duration of modem DNS resolution attempts.",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		},
		[]string{"nameserver", "result"},
	)

	apiDNSResolutionErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "api",
			Name:      "dns_resolution_errors_total",
			Help:      "Total number of modem DNS resolution failures.",
		},
		[]string{"nameserver"},
	)
)

type metricResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *metricResponseWriter) WriteHeader(statusCode int) {
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *metricResponseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// InstrumentHandler wraps a handler to record API metrics under the dt_api_ namespace.
func InstrumentHandler(route string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		mw := &metricResponseWriter{ResponseWriter: w, status: http.StatusOK}
		apiRequestsInFlight.WithLabelValues(route, r.Method).Inc()
		defer apiRequestsInFlight.WithLabelValues(route, r.Method).Dec()

		handler.ServeHTTP(mw, r)

		if mw.status == 0 {
			mw.status = http.StatusOK
		}
		statusLabel := strconv.Itoa(mw.status)
		duration := time.Since(start).Seconds()
		apiRequestsTotal.WithLabelValues(route, r.Method, statusLabel).Inc()
		apiRequestDuration.WithLabelValues(route, r.Method, statusLabel).Observe(duration)
		apiResponseSize.WithLabelValues(route, r.Method, statusLabel).Observe(float64(mw.bytes))
	})
}

func observeDNSDuration(nameserver, result string, duration time.Duration) {
	apiDNSResolutionDuration.WithLabelValues(nameserver, result).Observe(duration.Seconds())
}

func incDNSError(nameserver string) {
	apiDNSResolutionErrors.WithLabelValues(nameserver).Inc()
}
