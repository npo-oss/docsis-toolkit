package db

import (
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	dbQueryDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "system",
			Name:      "db_query_duration_seconds",
			Help:      "Duration of database operations executed by Docsis Toolkit.",
			Buckets:   []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2},
		},
		[]string{"operation", "result"},
	)

	dbQueriesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "system",
			Name:      "db_queries_total",
			Help:      "Total number of database operations executed by Docsis Toolkit.",
		},
		[]string{"operation", "result"},
	)

	dbSizeBytes = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "dt",
			Subsystem: "system",
			Name:      "db_size_bytes",
			Help:      "Size of the Docsis Toolkit SQLite database on disk.",
		},
	)
)

func observeDBOperation(operation string, err error, start time.Time) {
	result := "success"
	if err != nil {
		result = "error"
	}
	duration := time.Since(start).Seconds()
	dbQueriesTotal.WithLabelValues(operation, result).Inc()
	dbQueryDuration.WithLabelValues(operation, result).Observe(duration)
}

func updateDBSizeMetric(dbPath string) {
	info, err := os.Stat(dbPath)
	if err != nil {
		return
	}
	dbSizeBytes.Set(float64(info.Size()))
}

// StartMetricsReporter periodically refreshes DB size metrics.
func StartMetricsReporter(dbPath string, interval time.Duration) {
	updateDBSizeMetric(dbPath)
	if interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			updateDBSizeMetric(dbPath)
		}
	}()
}
