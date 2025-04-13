package db

import (
	"context"
	"database/sql"
	"sync"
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
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateModem(ctx, arg)
	})
}

// InsertOrUpdateIfTable wraps the generated InsertOrUpdateIfTable function.
func (d *DBExt) InsertOrUpdateIfTable(ctx context.Context, arg InsertOrUpdateIfTableParams) error {
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateIfTable(ctx, arg)
	})
}

// InsertOrUpdateDsChannelTable wraps the generated InsertOrUpdateDsChannelTable function.
func (d *DBExt) InsertOrUpdateDsChannelTable(ctx context.Context, arg InsertOrUpdateDsChannelTableParams) error {
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateDsChannelTable(ctx, arg)
	})
}

// InsertOrUpdateUsChannelTable wraps the generated InsertOrUpdateUsChannelTable function.
func (d *DBExt) InsertOrUpdateUsChannelTable(ctx context.Context, arg InsertOrUpdateUsChannelTableParams) error {
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.InsertOrUpdateUsChannelTable(ctx, arg)
	})
}

// DeleteStaleModems wraps the generated DeleteStaleModems function.
func (d *DBExt) DeleteStaleModems(ctx context.Context, lastUpdated int64) error {
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.DeleteStaleModems(ctx, lastUpdated)
	})
}

// DeleteStaleIfEntries wraps the generated DeleteStaleIfEntries function.
func (d *DBExt) DeleteStaleIfEntries(ctx context.Context, lastUpdated int64) error {
	return d.ExecuteWrite(ctx, func(q *Queries) error {
		return q.DeleteStaleIfEntries(ctx, lastUpdated)
	})
}
