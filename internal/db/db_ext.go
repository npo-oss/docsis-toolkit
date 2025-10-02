package db

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"time"
)

// DBExt wraps the generated Queries with a mutex for serializing write operations.
type DBExt struct {
	*Queries
	base *sql.DB
	mu   sync.Mutex
}

// dbExtInstance holds the global instance of DBExt.
var dbExtInstance *DBExt

// NewDBExt creates a new DBExt instance using the provided *sql.DB and stores it globally.
func NewDBExt(db *sql.DB) *DBExt {
	dbExtInstance = &DBExt{
		Queries: New(db),
		base:    db,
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

// DeleteOrphanedModemSysDescr removes entries without a corresponding modem row.
func (d *DBExt) DeleteOrphanedModemSysDescr(ctx context.Context) (int64, error) {
	var rows int64
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		// sqlc generates a helper for the named statement
		// but we want rows affected, so call ExecContext directly using the generated constant.
		result, err := q.db.ExecContext(ctx, deleteOrphanedModemSysDescr)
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
	observeDBOperation("delete_orphaned_modem_sysdescr", err, start)
	return rows, err
}

// ModemSysDescr holds parsed sysDescr fields for a modem.
type ModemSysDescr struct {
	CMMac    string
	SysDescr string
	Vendor   string
	Model    string
	HWRev    string
	SWRev    string
}

// BatchUpsertModemSysDescr writes a batch inside a single transaction using sqlc.
func (d *DBExt) BatchUpsertModemSysDescr(ctx context.Context, items []ModemSysDescr) error {
	if len(items) == 0 {
		return nil
	}
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		if d.base == nil {
			return sql.ErrConnDone
		}
		tx, err := d.base.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		qtx := q.WithTx(tx)
		for _, it := range items {
			if err := qtx.InsertOrUpdateModemSysDescr(ctx, InsertOrUpdateModemSysDescrParams{
				CmMac:    it.CMMac,
				Sysdescr: sql.NullString{String: it.SysDescr, Valid: it.SysDescr != ""},
				Vendor:   sql.NullString{String: it.Vendor, Valid: it.Vendor != ""},
				Model:    sql.NullString{String: it.Model, Valid: it.Model != ""},
				HwRev:    sql.NullString{String: it.HWRev, Valid: it.HWRev != ""},
				SwRev:    sql.NullString{String: it.SWRev, Valid: it.SWRev != ""},
			}); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		return tx.Commit()
	})
	observeDBOperation("batch_upsert_modem_sysdescr", err, start)
	return err
}

// InsertOrUpdateModemSysDescr upserts sysDescr-derived fields by cm_mac.
func (d *DBExt) InsertOrUpdateModemSysDescr(ctx context.Context, m ModemSysDescr) error {
	start := time.Now()
	err := d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateModemSysDescr(ctx, InsertOrUpdateModemSysDescrParams{
			CmMac:    m.CMMac,
			Sysdescr: sql.NullString{String: m.SysDescr, Valid: m.SysDescr != ""},
			Vendor:   sql.NullString{String: m.Vendor, Valid: m.Vendor != ""},
			Model:    sql.NullString{String: m.Model, Valid: m.Model != ""},
			HwRev:    sql.NullString{String: m.HWRev, Valid: m.HWRev != ""},
			SwRev:    sql.NullString{String: m.SWRev, Valid: m.SWRev != ""},
		})
	})
	observeDBOperation("insert_or_update_modem_sysdescr", err, start)
	return err
}

// GetModemSysDescrByMacs returns a map of cm_mac -> ModemSysDescr for the provided MAC list.
func (d *DBExt) GetModemSysDescrByMacs(ctx context.Context, macs []string) (map[string]ModemSysDescr, error) {
	result := make(map[string]ModemSysDescr)
	if len(macs) == 0 {
		return result, nil
	}
	start := time.Now()
	rows, err := d.Queries.GetModemSysDescrByMacs(ctx, macs)
	observeDBOperation("get_modem_sysdescr_by_macs", err, start)
	if err != nil {
		return result, err
	}
	for _, r := range rows {
		msd := ModemSysDescr{CMMac: strings.ToUpper(r.CmMac)}
		if r.Vendor.Valid {
			msd.Vendor = r.Vendor.String
		}
		if r.Model.Valid {
			msd.Model = r.Model.String
		}
		if r.HwRev.Valid {
			msd.HWRev = r.HwRev.String
		}
		if r.SwRev.Valid {
			msd.SWRev = r.SwRev.String
		}
		result[msd.CMMac] = msd
	}
	return result, nil
}

// GetAllModemsMacAndIP returns all modems' mac and ip from cmts_modems.
func (d *DBExt) GetAllModemsMacAndIP(ctx context.Context) ([]struct{ Mac, IP string }, error) {
	start := time.Now()
	rows, err := d.Queries.GetAllModemsMacAndIP(ctx)
	observeDBOperation("get_all_modems_mac_ip", err, start)
	if err != nil {
		return nil, err
	}
	out := make([]struct{ Mac, IP string }, 0, len(rows))
	for _, r := range rows {
		out = append(out, struct{ Mac, IP string }{Mac: strings.ToUpper(r.CmMac), IP: r.CmIp})
	}
	return out, nil
}
