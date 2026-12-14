package collector

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
)

const collectorTimeout = 90 * time.Second

var (
	processStart   = time.Now()
	firstPassDone  atomic.Bool
	lastCollection atomic.Int64 // Unix nanoseconds of the last completed pass; 0 if none.
	passRunning    atomic.Bool  // Set while a pass runs, including one that outlived its timeout.
)

// Status describes collector progress for the /api/v1/status endpoint.
type Status struct {
	State          string     `json:"state"` // "starting" until the first pass finishes or times out, then "ready"
	StartedAt      time.Time  `json:"started_at"`
	LastCollection *time.Time `json:"last_collection"`
}

// GetStatus returns the current collector status.
func GetStatus() Status {
	s := Status{State: "starting", StartedAt: processStart}
	if firstPassDone.Load() {
		s.State = "ready"
	}
	if ns := lastCollection.Load(); ns != 0 {
		t := time.Unix(0, ns)
		s.LastCollection = &t
	}
	return s
}

// RunCollector runs a collection pass immediately and then on every discovery interval.
func RunCollector() {
	ticker := time.NewTicker(time.Duration(config.Config.DocsisToolkit.CMTSDiscoveryInterval) * time.Second)
	defer ticker.Stop()

	for {
		CollectorWithTimeout(collectorTimeout)
		<-ticker.C
	}
}

// CollectorWithTimeout runs the Collector function but gives up after the specified timeout.
func CollectorWithTimeout(timeout time.Duration) {
	runPass(timeout, Collector)
}

// runPass runs pass with a timeout and records the result for GetStatus.
// A pass that times out keeps running; until it ends, later calls are skipped so passes never overlap.
func runPass(timeout time.Duration, pass func()) {
	if !passRunning.CompareAndSwap(false, true) {
		logging.Logger().Warn("previous collection pass still running; skipping this one")
		return
	}
	done := make(chan struct{})

	go func() {
		pass()
		passRunning.Store(false)
		close(done)
	}()

	select {
	case <-done:
		lastCollection.Store(time.Now().UnixNano())
	case <-time.After(timeout):
		logging.Logger().Warn("collector timed out", slog.Duration("timeout", timeout))
		cmtsCollectorTimeouts.Inc()
	}
	// A failed or timed-out first pass still ends the startup phase.
	firstPassDone.Store(true)
}

func Collector() {
	baseLogger := logging.Logger()
	var wg sync.WaitGroup

	// Process each CMTS concurrently.
	for hostname, cmtsConfig := range config.Config.CMTS {
		wg.Add(1)
		go func(hostname string, cmtsConfig config.DefaultSNMPConfig) {
			defer wg.Done()
			cmtsCollectorInflight.Inc()
			success := true
			cmtsLogger := baseLogger.With(slog.String("cmts", hostname))
			defer func() {
				cmtsCollectorInflight.Dec()
				if success {
					cmtsCollectorLastSuccessTimestamp.WithLabelValues(hostname).Set(float64(time.Now().Unix()))
				}
			}()
			cmtsLogger.Info("collecting modems")
			start := time.Now()
			timer := time.Now()

			// Retrieve modem list.
			modems, err := RetrieveCMTSModemList(hostname, &cmtsConfig)
			duration := time.Since(timer)
			cmtsCollectorPhaseDuration.WithLabelValues(hostname, "modem_list").Observe(duration.Seconds())
			if err != nil {
				cmtsLogger.Error("failed to retrieve modem list", slog.Any("err", err))
				cmtsCollectorPhaseErrors.WithLabelValues(hostname, "modem_list").Inc()
				cmtsCollectorActiveModems.WithLabelValues(hostname).Set(0)
				success = false
				return
			}
			cmtsLogger.Debug("retrieved modem list", slog.Duration("duration", duration), slog.Int("count", len(modems)))
			cmtsCollectorModemsProcessed.WithLabelValues(hostname).Add(float64(len(modems)))
			cmtsCollectorActiveModems.WithLabelValues(hostname).Set(float64(len(modems)))
			timer = time.Now()

			// Use a background context.
			ctx := context.Background()
			// Store each modem in the database.
			for _, modem := range modems {
				if err := SaveOrUpdateModem(ctx, hostname, modem); err != nil {
					config.LogDebug("[%s] Failed to save modem %s: %v", hostname, modem.MacAddress, err)
				}
			}

			// Retrieve and store CMTS IfTable.
			if err := RetrieveCMTSIfTable(ctx, hostname, &cmtsConfig); err != nil {
				cmtsLogger.Error("failed to retrieve ifTable", slog.Any("err", err))
				cmtsCollectorPhaseErrors.WithLabelValues(hostname, "if_table").Inc()
				success = false
			}
			duration = time.Since(timer)
			cmtsLogger.Debug("ifTable retrieved", slog.Duration("duration", duration))
			cmtsCollectorPhaseDuration.WithLabelValues(hostname, "if_table").Observe(duration.Seconds())
			timer = time.Now()

			// Retrieve and store CMTS DS Channel Table.
			if err := RetrieveCMTSDsChannelTable(ctx, hostname, &cmtsConfig); err != nil {
				cmtsLogger.Error("failed to retrieve DS channel table", slog.Any("err", err))
				cmtsCollectorPhaseErrors.WithLabelValues(hostname, "ds_channel_table").Inc()
				success = false
			}
			duration = time.Since(timer)
			cmtsLogger.Debug("ds channel table retrieved", slog.Duration("duration", duration))
			cmtsCollectorPhaseDuration.WithLabelValues(hostname, "ds_channel_table").Observe(duration.Seconds())
			timer = time.Now()

			// Retrieve and store CMTS US Channel Table.
			if err := RetrieveCMTSUsChannelTable(ctx, hostname, &cmtsConfig); err != nil {
				cmtsLogger.Error("failed to retrieve US channel table", slog.Any("err", err))
				cmtsCollectorPhaseErrors.WithLabelValues(hostname, "us_channel_table").Inc()
				success = false
			}
			duration = time.Since(timer)
			cmtsLogger.Debug("us channel table retrieved", slog.Duration("duration", duration))
			cmtsCollectorPhaseDuration.WithLabelValues(hostname, "us_channel_table").Observe(duration.Seconds())
			timer = time.Now()

			// Retrieve and store CMTS Channel Mapping Table.
			if err := RetrieveCMTSChannelMapping(ctx, hostname, &cmtsConfig); err != nil {
				cmtsLogger.Error("failed to retrieve channel mapping", slog.Any("err", err))
				cmtsCollectorPhaseErrors.WithLabelValues(hostname, "channel_mapping").Inc()
				success = false
			}
			duration = time.Since(timer)
			cmtsLogger.Debug("channel mapping retrieved", slog.Duration("duration", duration))
			cmtsCollectorPhaseDuration.WithLabelValues(hostname, "channel_mapping").Observe(duration.Seconds())
			totalDuration := time.Since(start)
			cmtsLogger.Info("collection cycle completed", slog.Duration("duration", totalDuration))
			cmtsCollectorCycleDuration.WithLabelValues(hostname).Observe(totalDuration.Seconds())
		}(hostname, cmtsConfig)
	}

	// Wait for all CMTS routines to finish.
	wg.Wait()

	// Collect modem sysDescr for all known modems.
	ctx := context.Background()
	CollectModemSysDescr(ctx)

	// Cleanup stale DB entries.
	cleanupTimer := time.Now()
	if err := CleanupStaleModems(ctx); err != nil {
		logging.Logger().Error("failed to clean up stale modems", slog.Any("err", err))
		cmtsCollectorCleanupErrors.WithLabelValues("modems").Inc()
	} else {
		cmtsCollectorCleanupDuration.WithLabelValues("modems").Observe(time.Since(cleanupTimer).Seconds())
	}
	cleanupTimer = time.Now()
	if err := CleanupStaleIfEntries(ctx); err != nil {
		logging.Logger().Error("failed to clean up stale interface entries", slog.Any("err", err))
		cmtsCollectorCleanupErrors.WithLabelValues("interfaces").Inc()
	} else {
		cmtsCollectorCleanupDuration.WithLabelValues("interfaces").Observe(time.Since(cleanupTimer).Seconds())
	}
	// Remove orphaned modem_sysdescr entries
	cleanupTimer = time.Now()
	if err := CleanupOrphanedModemSysDescr(ctx); err != nil {
		logging.Logger().Error("failed to clean up orphaned modem sysdescr", slog.Any("err", err))
		cmtsCollectorCleanupErrors.WithLabelValues("sysdescr").Inc()
	} else {
		cmtsCollectorCleanupDuration.WithLabelValues("sysdescr").Observe(time.Since(cleanupTimer).Seconds())
	}
}
