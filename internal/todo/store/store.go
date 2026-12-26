// Package store is the SQLite implementation of model.Store, model.TodoStore,
// model.SubtaskStore, model.TrashStore, model.OutboxStore,
// model.ActivityProjection and model.ActivityStore.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var _ model.Store = (*Store)(nil)

// Store persists projects, members, invitations, todos and subtasks in todo.db,
// and serves the trash. It is also the OutboxStore of the relay, the
// ActivityProjection of the consumer and the ActivityStore of the feed.
type Store struct {
	db *sqlitex.DB
}

// New returns a Store on db, which the migrations have been applied to.
func New(db *sqlitex.DB) *Store { return &Store{db: db} }

// write runs fn in one transaction on the writer, naming op in its error.
func (s *Store) write(ctx context.Context, op string, fn func(*sql.Tx) error) error {
	if err := sqlitex.WithTx(ctx, s.db.Write, fn); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}

// emit writes one event of a change to the outbox in tx.
func emit(ctx context.Context, tx *sql.Tx, projectID string, typ events.Type, actorID string, now time.Time, data any) error {
	return events.Insert(ctx, tx, events.Event{
		ProjectID:  projectID,
		Type:       typ,
		ActorID:    actorID,
		OccurredAt: now,
		Data:       data,
	})
}

// scanner is a *sql.Row or *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

// querier is a *sql.DB or *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// collect returns every row of query, read by scan. The slice is never nil.
func collect[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) (items []T, err error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	items = []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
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
