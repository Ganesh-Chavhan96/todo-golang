// Package sqlitex opens SQLite databases with one writer connection and a
// read-only pool, and runs the embedded goose migrations.
package sqlitex

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // the "sqlite" driver
)

const (
	// minReadConns keeps reads from queueing behind each other on a host with
	// few CPUs.
	minReadConns = 4
	timeLayout   = "2006-01-02T15:04:05.000000Z"
)

// writeQueues holds, for the writer of each open DB, the slot that WithTx takes.
// Goroutines that block on a channel are served in the order they arrived, while
// database/sql picks a random waiter for a free connection. Under load that
// lets a write wait until its request times out.
var writeQueues sync.Map // *sql.DB to chan struct{}

// DB is one SQLite database. Send every write through Write.
type DB struct {
	Write *sql.DB // a single connection; transactions begin immediately
	Read  *sql.DB // a read-only pool
}

// Open opens the database file at path, creating it if needed, in WAL mode.
// The pragmas are part of the DSN, so every pooled connection gets them.
//
// The writer syncs at checkpoints only (synchronous=NORMAL), not at each commit:
// a crash of the process loses nothing, but a power loss or a crash of the
// operating system can lose the last commits. The database stays consistent.
func Open(ctx context.Context, path string) (*DB, error) {
	// The writer goes first: it creates the file and switches it to WAL, which
	// a read-only connection can't do.
	write, err := openPool(ctx, dsn(path, url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}), 1)
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	read, err := openPool(ctx, dsn(path, url.Values{
		"mode":    {"ro"},
		"_pragma": {"busy_timeout(5000)", "synchronous(NORMAL)", "foreign_keys(1)", "query_only(1)"},
	}), max(minReadConns, runtime.GOMAXPROCS(0)))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open reader: %w", err), write.Close())
	}
	writeQueues.Store(write, make(chan struct{}, 1))
	return &DB{Write: write, Read: read}, nil
}

// dsn returns a "file:" URI, with the characters of path that are special in a
// URI escaped.
func dsn(path string, query url.Values) string {
	u := url.URL{Path: filepath.ToSlash(path)}
	return "file:" + u.EscapedPath() + "?" + query.Encode()
}

func openPool(ctx context.Context, dataSource string, conns int) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dataSource)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// Close closes both pools.
func (db *DB) Close() error {
	writeQueues.Delete(db.Write)
	// The writer goes last, so that it can checkpoint the WAL.
	return errors.Join(db.Read.Close(), db.Write.Close())
}

// WithTx runs fn in a transaction, which is committed if fn returns nil and
// rolled back if it returns an error or panics. On the writer of a DB,
// transactions start in the order of their calls, so fn must not call WithTx on
// it again: the nested call blocks until its context ends, so it deadlocks if
// that context has no deadline or cancellation.
func WithTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) (err error) {
	if queue, ok := writeQueues.Load(db); ok {
		slot := queue.(chan struct{})
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			return fmt.Errorf("begin transaction: %w", ctx.Err())
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		// After a commit this returns sql.ErrTxDone, which is not a failure.
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("roll back transaction: %w", rbErr))
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// Migrate applies the pending goose migrations at the root of fsys.
func Migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, fsys)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// FormatTime formats t as it is stored: UTC with exactly 6 fraction digits, so
// that the text order is the time order. Finer precision is truncated.
func FormatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

// ParseTime parses a time written by FormatTime and rejects any other format.
func ParseTime(s string) (time.Time, error) {
	t, err := time.Parse(timeLayout, s)
	// time.Parse is lenient, for example about a comma before the fraction.
	if err != nil || FormatTime(t) != s {
		return time.Time{}, fmt.Errorf("time %q is not in the form %s", s, timeLayout)
	}
	return t, nil
}
