package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

func rowsDB(t *testing.T) *sqlitex.DB {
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
	for _, q := range []string{
		`INSERT INTO projects (id, owner_id, name, created_at, updated_at) VALUES
			('p', 'u', 'n', '2026-01-01T00:00:00.000000Z', '2026-01-01T00:00:00.000000Z'),
			('q', 'u', 'n', '2026-01-01T00:00:00.000000Z', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO todos (id, project_id, title, status, priority, due_date, assignee_id, creator_id,
			position, version, created_at, updated_at, deleted_at, deleted_by) VALUES
			('a', 'p', 'full', 'pending', 3, '2026-02-01T00:00:00.000000Z', 'm', 'u', 1024, 2,
				'2026-01-02T00:00:00.000000Z', '2026-01-03T00:00:00.000000Z', NULL, NULL),
			('b', 'p', 'bare', 'pending', 1, NULL, NULL, 'u', 2048, 1,
				'2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z', NULL, NULL),
			('c', 'p', 'trashed', 'pending', 2, NULL, NULL, 'u', 9000, 1,
				'2026-01-02T00:00:00.000000Z', '2026-01-04T00:00:00.000000Z', '2026-01-04T00:00:00.000000Z', 'u'),
			('d', 'q', 'elsewhere', 'done', 2, NULL, NULL, 'u', 5000, 1,
				'2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z', NULL, NULL)`,
		`INSERT INTO subtasks (id, todo_id, title, done, position, created_at, updated_at) VALUES
			('s1', 'a', 'x', 1, 1024, '2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z'),
			('s2', 'a', 'y', 0, 2048, '2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z'),
			('s3', 'a', 'z', 1, 3072, '2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z')`,
	} {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func day(month time.Month, d int) time.Time { return time.Date(2026, month, d, 0, 0, 0, 0, time.UTC) }

func TestScanTodo(t *testing.T) {
	db := rowsDB(t)
	got, err := collect(t.Context(), db.Read, scanTodo,
		"SELECT "+todoColumns+" FROM todos t WHERE t.id IN ('a', 'b') ORDER BY t.id")
	if err != nil {
		t.Fatal(err)
	}
	due, assignee := day(time.February, 1), "m"
	want := []model.Todo{
		{
			ID: "a", ProjectID: "p", Title: "full", Status: model.TodoPending, Priority: model.PriorityHigh,
			DueDate: &due, AssigneeID: &assignee, CreatorID: "u", Position: 1024, Version: 2,
			Subtasks:  model.SubtaskProgress{Done: 2, Total: 3},
			CreatedAt: day(time.January, 2), UpdatedAt: day(time.January, 3),
		},
		{
			ID: "b", ProjectID: "p", Title: "bare", Status: model.TodoPending, Priority: model.PriorityLow,
			CreatorID: "u", Position: 2048, Version: 1,
			CreatedAt: day(time.January, 2), UpdatedAt: day(time.January, 2),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("todos = %+v, want %+v", got, want)
	}
}

func TestScanTrashedTodo(t *testing.T) {
	db := rowsDB(t)
	got, err := scanTrashedTodo(db.Read.QueryRowContext(t.Context(),
		"SELECT "+trashedTodoColumns+" FROM todos t WHERE t.id = 'c'"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "c" || got.Priority != model.PriorityMedium || got.DeletedBy != "u" ||
		!got.DeletedAt.Equal(day(time.January, 4)) {
		t.Errorf("todo = %+v", got)
	}
}

func TestEndOfColumnPosition(t *testing.T) {
	db := rowsDB(t)
	for _, tt := range []struct {
		name    string
		project string
		status  model.TodoStatus
		want    int64
	}{
		{"after the last live todo, not the trashed one", "p", model.TodoPending, 3072},
		{"empty column", "p", model.TodoDone, 1024},
		{"other project", "q", model.TodoDone, 6024},
	} {
		err := sqlitex.WithTx(context.Background(), db.Write, func(tx *sql.Tx) error {
			got, err := endOfColumnPosition(t.Context(), tx, tt.project, tt.status)
			if got != tt.want {
				t.Errorf("%s: position = %d, want %d", tt.name, got, tt.want)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
