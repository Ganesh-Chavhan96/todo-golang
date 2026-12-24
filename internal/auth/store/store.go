// Package store is the SQLite implementation of model.Store.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

var _ model.Store = (*Store)(nil)

// Store persists users and refresh tokens in auth.db.
type Store struct {
	db *sqlitex.DB
}

// New returns a Store on db, which the migrations have been applied to.
func New(db *sqlitex.DB) *Store { return &Store{db: db} }

// scanner is a *sql.Row or *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

// conflict returns a model.ConflictError if err is a unique violation on the
// email or the username of a user, and otherwise err.
func conflict(err error) error {
	sqliteErr, ok := errors.AsType[*sqlite.Error](err)
	if !ok || sqliteErr.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return err
	}
	for _, field := range []string{"email", "username"} {
		if strings.Contains(sqliteErr.Error(), "users."+field) {
			return model.ConflictError{Field: field}
		}
	}
	return err
}

// parseTime parses the time stored in column.
func parseTime(column, value string) (time.Time, error) {
	t, err := sqlitex.ParseTime(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("column %s: %w", column, err)
	}
	return t, nil
}

// parseNullTime is parseTime for a nullable column, and returns nil for NULL.
func parseNullTime(column string, value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}
	t, err := parseTime(column, value.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
