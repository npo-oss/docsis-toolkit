package tftp

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	tftpUploadsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "uploads_total",
			Help:      "Total number of TFTP uploads handled by the internal server.",
		},
		[]string{"result"},
	)

	tftpUploadDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "upload_duration_seconds",
			Help:      "Duration of TFTP uploads handled by the internal server.",
			Buckets:   []float64{0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 40, 80},
		},
		[]string{"result"},
	)

	tftpUploadSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "upload_size_bytes",
			Help:      "Size of files uploaded via the internal TFTP server.",
			Buckets:   prometheus.ExponentialBuckets(1024, 2, 10), // 1 KiB .. ~512 KiB
		},
		[]string{"result"},
	)

	tftpWaitResults = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "wait_results_total",
			Help:      "Outcome of TFTP WaitForFile operations.",
		},
		[]string{"result"},
	)

	tftpFetchDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "fetch_duration_seconds",
			Help:      "Duration of Docsis Toolkit PNM file fetch operations across TFTP methods.",
			Buckets:   []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 40},
		},
		[]string{"method", "result"},
	)

	tftpFetchSize = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: "dt",
			Subsystem: "tftp",
			Name:      "fetch_size_bytes",
			Help:      "Size of files retrieved via configured TFTP methods.",
			Buckets:   prometheus.ExponentialBuckets(1024, 2, 12),
		},
		[]string{"method", "result"},
	)
)

func observeUploadMetrics(bytesTransferred int64, duration time.Duration, err error) {
	result := "success"
	if err != nil {
		result = "error"
	}
	tftpUploadsTotal.WithLabelValues(result).Inc()
	tftpUploadDuration.WithLabelValues(result).Observe(duration.Seconds())
	if bytesTransferred > 0 {
		tftpUploadSize.WithLabelValues(result).Observe(float64(bytesTransferred))
	}
}

func observeWaitResult(result string) {
	tftpWaitResults.WithLabelValues(result).Inc()
}

func observeFetchMetrics(method string, size int, duration time.Duration, err error) {
	result := "success"
	if err != nil {
		result = "error"
	}
	tftpFetchDuration.WithLabelValues(method, result).Observe(duration.Seconds())
	if size > 0 {
		tftpFetchSize.WithLabelValues(method, result).Observe(float64(size))
	}
}
