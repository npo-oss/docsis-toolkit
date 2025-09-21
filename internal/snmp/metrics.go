package snmp

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	snmpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "snmp",
			Name:      "request_duration_seconds",
			Help:      "Duration of SNMP operations performed by the toolkit.",
			Buckets:   []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		},
		[]string{"operation", "result"},
	)

	snmpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "snmp",
			Name:      "requests_total",
			Help:      "Total number of SNMP operations performed by the toolkit.",
		},
		[]string{"operation", "result"},
	)
)

func observeSNMPOperation(operation string, err error, start time.Time) {
	result := "success"
	if err != nil {
		result = "error"
	}
	duration := time.Since(start).Seconds()
	snmpRequestsTotal.WithLabelValues(operation, result).Inc()
	snmpRequestDuration.WithLabelValues(operation, result).Observe(duration)
}
