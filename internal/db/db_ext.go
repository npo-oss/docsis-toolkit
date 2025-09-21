package db

import (
	"context"
	"database/sql"
	"sync"
	"time"
)

// DBExt wraps the generated Queries with a mutex for serializing write operations.
type DBExt struct {
	*Queries
	mu sync.Mutex
}

// dbExtInstance holds the global instance of DBExt.
var dbExtInstance *DBExt

// NewDBExt creates a new DBExt instance using the provided *sql.DB and stores it globally.
func NewDBExt(db *sql.DB) *DBExt {
	dbExtInstance = &DBExt{
		Queries: New(db),
	}
	return dbExtInstance
}

// GetDBExt returns the global DBExt instance.
func GetDBExt() *DBExt {
	return dbExtInstance
}

// ExecuteWrite locks the mutex, runs the write function, then unlocks.
func (d *DBExt) ExecuteWrite(ctx context.Context, fn func(q *Queries) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return fn(d.Queries)
}

// SaveOrUpdateModem wraps the generated InsertOrUpdateModem function.
// Note that SQLC generated the function with the signature:
//
//	func (q *Queries) InsertOrUpdateModem(ctx context.Context, arg InsertOrUpdateModemParams) error
func (d *DBExt) InsertOrUpdateModem(ctx context.Context, arg InsertOrUpdateModemParams) error {
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateModem(ctx, arg)
	})
	observeDBOperation("insert_or_update_modem", err, start)
	return err
}

// GetModemIPByMac returns the IP address associated with a MAC address.
func (d *DBExt) GetModemIPByMac(ctx context.Context, mac string) (string, error) {
	start := time.Now()
	ip, err := d.Queries.GetModemIPByMac(ctx, mac)
	observeDBOperation("get_modem_ip_by_mac", err, start)
	return ip, err
}

// GetModemMacByIP returns the MAC address associated with an IP address.
func (d *DBExt) GetModemMacByIP(ctx context.Context, ip string) (string, error) {
	start := time.Now()
	mac, err := d.Queries.GetModemMacByIP(ctx, ip)
	observeDBOperation("get_modem_mac_by_ip", err, start)
	return mac, err
}

// InsertOrUpdateIfTable wraps the generated InsertOrUpdateIfTable function.
func (d *DBExt) InsertOrUpdateIfTable(ctx context.Context, arg InsertOrUpdateIfTableParams) error {
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateIfTable(ctx, arg)
	})
	observeDBOperation("insert_or_update_if_table", err, start)
	return err
}

// InsertOrUpdateDsChannelTable wraps the generated InsertOrUpdateDsChannelTable function.
func (d *DBExt) InsertOrUpdateDsChannelTable(ctx context.Context, arg InsertOrUpdateDsChannelTableParams) error {
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateDsChannelTable(ctx, arg)
	})
	observeDBOperation("insert_or_update_ds_channel", err, start)
	return err
}

// InsertOrUpdateUsChannelTable wraps the generated InsertOrUpdateUsChannelTable function.
func (d *DBExt) InsertOrUpdateUsChannelTable(ctx context.Context, arg InsertOrUpdateUsChannelTableParams) error {
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateUsChannelTable(ctx, arg)
	})
	observeDBOperation("insert_or_update_us_channel", err, start)
	return err
}

// DeleteStaleModems wraps the generated DeleteStaleModems function.
func (d *DBExt) DeleteStaleModems(ctx context.Context, lastUpdated int64) (int64, error) {
	var rows int64
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		result, err := q.db.ExecContext(ctx, deleteStaleModems, lastUpdated)
		if err != nil {
			return err
		}
		r, err := result.RowsAffected()
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	observeDBOperation("delete_stale_modems", err, start)
	return rows, err
}

// DeleteStaleIfEntries wraps the generated DeleteStaleIfEntries function.
func (d *DBExt) DeleteStaleIfEntries(ctx context.Context, lastUpdated int64) (int64, error) {
	var rows int64
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		result, err := q.db.ExecContext(ctx, deleteStaleIfEntries, lastUpdated)
		if err != nil {
			return err
		}
		r, err := result.RowsAffected()
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	observeDBOperation("delete_stale_if_entries", err, start)
	return rows, err
}
