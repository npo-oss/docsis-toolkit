// Package collector orchestrates the scheduled polling cycle that keeps CMTS and
// modem information fresh in the local database. The package is written around a
// tick-driven loop so deployments do not need external cron jobs. CMTS polling
// uses one worker per CMTS; the modem sysDescr pass uses a bounded worker pool. Each
// handler feeds results through the db extension layer, which serialises writes
// to protect SQLite from concurrent access while still allowing read-heavy API
// handlers to run in parallel. Cleanup routines run after every sweep so the
// database reflects current plant topology without requiring manual pruning.
package collector
