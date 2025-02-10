package collector

import (
	"context"
	"log"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
)

// RunCollector collects everything ;)
func RunCollector(q *db.Queries) {
	ticker := time.NewTicker(time.Duration(config.Config.DocsisToolkit.CMTSDiscoveryInterval) * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		for hostname, cmtsConfig := range config.Config.CMTS {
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
				if err := SaveOrUpdateModem(ctx, q, hostname, modem); err != nil {
					config.LogDebug("[%s] Failed to save modem %s: %v", hostname, modem.MacAddress, err)
				}
			}
			// Retrieve and store CMTS IfTable.
			if err := RetrieveCMTSIfTable(ctx, q, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve IfTable: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSIfTable took: %v", hostname, time.Since(timer))
			timer = time.Now()
			// Retrieve and store CMTS DS Channel Table.
			if err := RetrieveCMTSDsChannelTable(ctx, q, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve DS Channel Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSDsChannelTable took: %v", hostname, time.Since(timer))
			timer = time.Now()
			// Retrieve and store CMTS US Channel Table.
			if err := RetrieveCMTSUsChannelTable(ctx, q, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve US Channel Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSUsChannelTable took: %v", hostname, time.Since(timer))
			timer = time.Now()
			// Retrieve and store CMTS Channel Mapping Table.
			if err := RetrieveCMTSChannelMapping(ctx, q, hostname, &cmtsConfig); err != nil {
				log.Printf("[%s] Failed to retrieve Channel Mapping Table: %v", hostname, err)
			}
			log.Printf("[%s] RetrieveCMTSChannelMapping took: %v", hostname, time.Since(timer))
			log.Printf("[%s] CMTS Collection took: %v", hostname, time.Since(start))
		}
		// Cleanup stale DB entries.
		ctx := context.Background()
		err := CleanupStaleModems(ctx, q)
		if err != nil {
			log.Printf("Failed to clean up stale modems: %v", err)
		}
		err = CleanupStaleIfEntries(ctx, q)
		if err != nil {
			log.Printf("Failed to clean up stale interface entries: %v", err)
		}
	}
}
