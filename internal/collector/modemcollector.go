package collector

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
	"github.com/npo-oss/docsis-toolkit/internal/snmp"
)

// CollectModemSysDescr iterates all known modems and stores sysDescr-derived fields.
// The modemID used is the IPv4 address from cmts_modems; entries with 0.0.0.0 are skipped.
func CollectModemSysDescr(ctx context.Context) {
	logger := logging.Logger().With(slog.String("phase", "modem_sysdescr"))
	logger.Info("collecting modem sysDescr fields")

	dbExt := db.GetDBExt()
	rows, err := dbExt.GetAllModemsMacAndIP(ctx)
	if err != nil {
		logger.Error("failed to load modems from db", slog.Any("err", err))
		return
	}

	// Worker pool + batched writer for efficiency
	const workers = 128
	const batchSize = 1000
	jobs := make(chan struct{ Mac, IP string })
	results := make(chan db.ModemSysDescr, batchSize*2)
	var wg sync.WaitGroup

	// Writer goroutine batches upserts into single transactions
	doneWrite := make(chan struct{})
	go func() {
		defer close(doneWrite)
		buf := make([]db.ModemSysDescr, 0, batchSize)
		flush := func() {
			if len(buf) == 0 {
				return
			}
			if err := dbExt.BatchUpsertModemSysDescr(ctx, buf); err != nil {
				logger.Warn("failed to store modem sysDescr batch", slog.Int("modems", len(buf)), slog.Any("err", err))
			}
			buf = buf[:0]
		}
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case r, ok := <-results:
				if !ok {
					flush()
					return
				}
				buf = append(buf, r)
				if len(buf) >= batchSize {
					flush()
				}
			case <-ticker.C:
				flush()
			case <-ctx.Done():
				flush()
				return
			}
		}
	}()

	// Workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if job.IP == "0.0.0.0" || job.IP == "" {
					continue
				}
				client, err := snmp.NewSNMPClient(job.IP, &config.Config.Default, uint32(10))
				if err != nil {
					continue
				}
				// Strict: 1s timeout, no retries
				client.Timeout = 1 * time.Second
				client.Retries = 0
				func() {
					defer client.Conn.Close()
					sd, err := modem.FetchModemSysDescr(client, job.IP)
					if err != nil {
						return
					}
					select {
					case results <- db.ModemSysDescr{CMMac: job.Mac, SysDescr: sd.SysDescr, Vendor: sd.Vendor, Model: sd.Model, HWRev: sd.HWRev, SWRev: sd.SWRev}:
					case <-ctx.Done():
						return
					}
				}()
			}
		}()
	}

	start := time.Now()
	for _, r := range rows {
		select {
		case jobs <- r:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			close(results)
			<-doneWrite
			logger.Warn("modem sysDescr collection canceled", slog.Any("err", ctx.Err()))
			return
		}
	}
	close(jobs)
	wg.Wait()
	close(results)
	<-doneWrite
	logger.Info("modem sysDescr collection completed", slog.Duration("duration", time.Since(start)))
}
