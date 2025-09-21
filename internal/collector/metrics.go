package collector

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	cmtsCollectorCycleDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "cycle_duration_seconds",
			Help:      "Total duration of a CMTS collection cycle.",
			Buckets:   []float64{0.5, 1, 2, 3, 5, 8, 13, 21, 34, 55},
		},
		[]string{"cmts"},
	)

	cmtsCollectorPhaseDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "phase_duration_seconds",
			Help:      "Duration of individual phases within the CMTS collector cycle.",
			Buckets:   []float64{0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10},
		},
		[]string{"cmts", "phase"},
	)

	cmtsCollectorPhaseErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "phase_errors_total",
			Help:      "Total number of errors encountered per phase in the CMTS collector.",
		},
		[]string{"cmts", "phase"},
	)

	cmtsCollectorModemsProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "modems_processed_total",
			Help:      "Total number of modems processed during CMTS collection cycles.",
		},
		[]string{"cmts"},
	)

	cmtsCollectorChannelsProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "channels_processed_total",
			Help:      "Total number of CMTS channels processed during collection cycles.",
		},
		[]string{"cmts", "direction"},
	)

	cmtsCollectorMappingsProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "channel_mappings_processed_total",
			Help:      "Total number of channel mapping entries processed during collection cycles.",
		},
		[]string{"cmts"},
	)

	cmtsCollectorActiveModems = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "active_modems",
			Help:      "Number of active modems observed in the most recent CMTS collector cycle.",
		},
		[]string{"cmts"},
	)

	cmtsCollectorLastSuccessTimestamp = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "last_success_timestamp",
			Help:      "Unix timestamp of the most recent successful CMTS collection cycle.",
		},
		[]string{"cmts"},
	)

	cmtsCollectorTimeouts = promauto.NewCounter(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "timeout_total",
			Help:      "Number of times the CMTS collector exceeded its timeout.",
		},
	)

	cmtsCollectorInflight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "inflight_collectors",
			Help:      "Number of CMTS collector goroutines currently running.",
		},
	)

	cmtsCollectorCleanupDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "cleanup_duration_seconds",
			Help:      "Duration of cleanup operations after a CMTS collection cycle.",
			Buckets:   []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1},
		},
		[]string{"task"},
	)

	cmtsCollectorCleanupErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "cleanup_errors_total",
			Help:      "Total number of errors during CMTS collector cleanup tasks.",
		},
		[]string{"task"},
	)

	cmtsCollectorDBErrors = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "db_errors_total",
			Help:      "Total number of database operation errors during CMTS collection.",
		},
		[]string{"operation"},
	)

	cmtsCollectorCleanupDeleted = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "cmtscollector",
			Name:      "cleanup_deleted_total",
			Help:      "Total number of rows removed during collector cleanup tasks.",
		},
		[]string{"task"},
	)
)
