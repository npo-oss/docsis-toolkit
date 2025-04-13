package collector

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
)

// RunCollector collects everything ;)

func RunCollector() {
	ticker := time.NewTicker(time.Duration(config.Config.DocsisToolkit.CMTSDiscoveryInterval) * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		CollectorWithTimeout(90 * time.Second)
	}
}

// CollectorWithTimeout runs the Collector function but gives up after the specified timeout.
func CollectorWithTimeout(timeout time.Duration) {
	done := make(chan struct{})

	go func() {
		Collector()
		close(done)
	}()

	select {
	case <-done:
		// Collector finished normally.
	case <-time.After(timeout):
		log.Printf("Collector timed out after %v; moving on...", timeout)
	}
}

func Collector() {
	var wg sync.WaitGroup

	// Process each CMTS concurrently.
	for hostname, cmtsConfig := range config.Config.CMTS {
		wg.Add(1)
		go func(hostname string, cmtsConfig config.DefaultSNMPConfig) {
			defer wg.Done()
			log.Printf("Collecting modems from CMTS: %s", hostname)
			start := time.Now()
			timer := time.Now()

			// Retrieve modem list.
			modems, err := RetrieveCMTSModemList(hostname, &cmtsConfig)
			if err != nil {
				log.Printf("Failed to retrieve modem list for %s: %v", hostname, err)
				return
			}
			log.Printf("[%s] RetrieveCMTSModemList took: %v", hostname, time.Since(timer))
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
				log.Printf("[%s] Failed to retrieve IfTable: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSIfTable took: %v", hostname, time.Since(timer))
			timer = time.Now()

			// Retrieve and store CMTS DS Channel Table.
			if err := RetrieveCMTSDsChannelTable(ctx, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve DS Channel Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSDsChannelTable took: %v", hostname, time.Since(timer))
			timer = time.Now()

			// Retrieve and store CMTS US Channel Table.
			if err := RetrieveCMTSUsChannelTable(ctx, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve US Channel Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSUsChannelTable took: %v", hostname, time.Since(timer))
			timer = time.Now()

			// Retrieve and store CMTS Channel Mapping Table.
			if err := RetrieveCMTSChannelMapping(ctx, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve Channel Mapping Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSChannelMapping took: %v", hostname, time.Since(timer))
			log.Printf("[%s] CMTS Collection took: %v", hostname, time.Since(start))
		}(hostname, cmtsConfig)
	}

	// Wait for all CMTS routines to finish.
	wg.Wait()

	// Cleanup stale DB entries.
	ctx := context.Background()
	if err := CleanupStaleModems(ctx); err != nil {
		log.Printf("Failed to clean up stale modems: %v", err)
	}
	if err := CleanupStaleIfEntries(ctx); err != nil {
		log.Printf("Failed to clean up stale interface entries: %v", err)
	}
}
