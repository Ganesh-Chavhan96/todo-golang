package purge_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/purge"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

var deletedAt = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func exec(t *testing.T, db *sqlitex.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Write.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func str(t *testing.T, db *sqlitex.DB, query string) string {
	t.Helper()
	var v sql.NullString
	if err := db.Read.QueryRowContext(t.Context(), query).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v.String
}

// trash is a database with a trashed project "gone" and a live one "live", each
// with a todo and an activity row. "live" also has a todo in its trash.
func trash(t *testing.T) *sqlitex.DB {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, migrations.FS); err != nil {
		t.Fatal(err)
	}
	at := sqlitex.FormatTime(deletedAt)
	exec(t, db, `INSERT INTO projects (id, owner_id, name, created_at, updated_at, deleted_at, deleted_by) VALUES
		('gone', 'u', 'n', ?1, ?1, ?1, 'u'), ('live', 'u', 'n', ?1, ?1, NULL, NULL)`, at)
	exec(t, db, `INSERT INTO todos (id, project_id, title, creator_id, position, created_at, updated_at,
		deleted_at, deleted_by, trashed_with_project) VALUES
		('with', 'gone', 'With', 'u', 1, ?1, ?1, ?1, 'u', 1),
		('old', 'live', 'Old', 'u', 1, ?1, ?1, ?1, 'deleter', 0),
		('kept', 'live', 'Kept', 'u', 2, ?1, ?1, NULL, NULL, 0)`, at)
	exec(t, db, `INSERT INTO activity (event_id, project_id, seq, type, actor_id, data, occurred_at) VALUES
		('a1', 'gone', 1, 'TodoCreated', 'u', '{}', ?1), ('a2', 'live', 2, 'TodoCreated', 'u', '{}', ?1)`, at)
	return db
}

const left = `SELECT (SELECT group_concat(id) FROM (SELECT id FROM projects ORDER BY id)) || ' ' ||
	(SELECT group_concat(id) FROM (SELECT id FROM todos ORDER BY id)) || ' ' ||
	(SELECT group_concat(project_id) FROM (SELECT project_id FROM activity ORDER BY project_id))`

func newPurger(t *testing.T, s purge.Store, now *time.Time) *purge.Purger {
	t.Helper()
	p, err := purge.New(purge.Config{Store: s, Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunOnceRetention(t *testing.T) {
	db := trash(t)
	now := deletedAt.Add(29 * day)
	p := newPurger(t, store.New(db), &now)
	run := func(want purge.Result) {
		t.Helper()
		got, err := p.RunOnce(t.Context())
		if err != nil || got != want {
			t.Fatalf("at %s: %+v, %v, want %+v", now, got, err, want)
		}
	}
	run(purge.Result{})
	now = deletedAt.Add(purge.Retention - time.Microsecond)
	run(purge.Result{})
	if got := str(t, db, left); got != "gone,live kept,old,with gone,live" {
		t.Fatalf("before 30 days: %s", got)
	}

	now = deletedAt.Add(30 * day)
	run(purge.Result{Projects: 1, Todos: 1})
	if got := str(t, db, left); got != "live kept live" {
		t.Errorf("after 30 days: %s", got)
	}
	want := `TodoPurged live deleter {"todo_id":"old","title":"Old","reason":"retention"} ` + sqlitex.FormatTime(now)
	const outbox = `SELECT group_concat(type || ' ' || project_id || ' ' || (payload ->> 'actor_id') || ' ' ||
		(payload -> 'data') || ' ' || created_at) FROM outbox`
	if got := str(t, db, outbox); got != want {
		t.Errorf("events %s, want %s", got, want)
	}

	run(purge.Result{})
	if got := str(t, db, outbox); got != want {
		t.Errorf("events after a second run: %s", got)
	}
}

func TestRunOnceTodoOfTrashedProject(t *testing.T) {
	db := trash(t)
	// A todo that was trashed before its project expires before it.
	exec(t, db, `UPDATE todos SET trashed_with_project = 0, deleted_at = ? WHERE id = 'with'`,
		sqlitex.FormatTime(deletedAt.Add(-day)))
	now := deletedAt.Add(29 * day)
	got, err := newPurger(t, store.New(db), &now).RunOnce(t.Context())
	if err != nil || got != (purge.Result{Todos: 1}) {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestRunOnceBatches(t *testing.T) {
	db := trash(t)
	at := sqlitex.FormatTime(deletedAt)
	exec(t, db, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 250)
		INSERT INTO todos (id, project_id, title, creator_id, position, created_at, updated_at, deleted_at, deleted_by)
		SELECT 'n' || i, 'live', 't', 'u', i, ?1, ?1, ?1, 'u' FROM n`, at)
	now := deletedAt.Add(30 * day)
	got, err := newPurger(t, store.New(db), &now).RunOnce(t.Context())
	if err != nil || got != (purge.Result{Projects: 1, Todos: 251}) {
		t.Errorf("%+v, %v", got, err)
	}
}

type fakeStore struct {
	err   error
	calls chan struct{}
}

func (f fakeStore) PurgeExpiredProjects(context.Context, time.Time, int) (int, error) {
	return 0, f.err
}

func (f fakeStore) PurgeExpiredTodos(context.Context, time.Time, time.Time, int) (int, error) {
	if f.calls != nil {
		f.calls <- struct{}{}
	}
	return 1, nil
}

func TestRunOnceErrors(t *testing.T) {
	now := deletedAt
	boom := errors.New("boom")
	got, err := newPurger(t, fakeStore{err: boom}, &now).RunOnce(t.Context())
	if !errors.Is(err, boom) || got.Todos != 1 {
		t.Errorf("a project failure: %+v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err = newPurger(t, fakeStore{}, &now).RunOnce(ctx)
	if !errors.Is(err, context.Canceled) || got != (purge.Result{}) {
		t.Errorf("cancelled: %+v, %v", got, err)
	}
}

func TestRunStops(t *testing.T) {
	calls := make(chan struct{})
	p, err := purge.New(purge.Config{
		Store:    fakeStore{err: errors.New("boom"), calls: calls},
		Interval: time.Millisecond,
		Logger:   slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.Run(ctx)
	}()
	// A failed run doesn't end the loop.
	<-calls
	<-calls
	cancel()
	for {
		select {
		case <-calls:
		case <-done:
			return
		case <-time.After(10 * time.Second):
			t.Fatal("Run didn't stop")
		}
	}
}

func TestNew(t *testing.T) {
	for name, c := range map[string]purge.Config{
		"no store":          {},
		"negative interval": {Store: fakeStore{}, Interval: -time.Second},
	} {
		if _, err := purge.New(c); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
