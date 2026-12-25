package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func execAll(t *testing.T, db *sqlitex.DB, queries ...string) {
	t.Helper()
	for _, q := range queries {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVisibleTodo(t *testing.T) {
	db := rowsDB(t)
	// "u" owns p and q, "m" collaborates in p only, and q is trashed.
	execAll(t, db,
		`INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES
			('p', 'u', 'owner', '2026-01-01T00:00:00.000000Z'),
			('p', 'm', 'collaborator', '2026-01-01T00:00:00.000000Z'),
			('q', 'u', 'owner', '2026-01-01T00:00:00.000000Z')`,
		`UPDATE projects SET deleted_at = '2026-01-05T00:00:00.000000Z', deleted_by = 'u' WHERE id = 'q'`)

	for _, tt := range []struct {
		name, todo, user string
		visible          bool
	}{
		{"owner", "a", "u", true},
		{"collaborator", "a", "m", true},
		{"not a member", "a", "x", false},
		{"no such todo", "nope", "u", false},
		{"trashed todo", "c", "u", false},
		{"trashed project", "d", "u", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := visibleTodo(t.Context(), db.Read, tt.todo, tt.user)
			if !tt.visible {
				if !errors.Is(err, model.ErrNotFound) {
					t.Errorf("error = %v, want ErrNotFound", err)
				}
				return
			}
			if err != nil || got.ID != tt.todo || got.Subtasks != (model.SubtaskProgress{Done: 2, Total: 3}) {
				t.Errorf("todo = %+v, %v", got, err)
			}
		})
	}
}

func TestMovePosition(t *testing.T) {
	id := func(s string) *string { return &s }
	for _, tt := range []struct {
		name            string
		positions       [3]int64 // of s1, s2 and s3
		moving          string
		before, after   *string
		want            int64
		wantPositions   []int64 // of s1, s2 and s3 afterwards, if renumbered
		wantErrorOfName string
	}{
		{name: "end", moving: "s1", want: 4096},
		{name: "end of the last item", moving: "s3", want: 3072},
		{name: "end for a new item", want: 4096},
		{name: "before the first", moving: "s3", before: id("s1"), want: 0},
		{name: "after the last", moving: "s1", after: id("s3"), want: 4096},
		{name: "before, between", moving: "s3", before: id("s2"), want: 1536},
		{name: "after, between", moving: "s3", after: id("s1"), want: 1536},
		{name: "the moving item is no neighbor", moving: "s2", after: id("s1"), want: 2048},
		{
			name: "no gap before", positions: [3]int64{5, 6, 9000}, moving: "s3", before: id("s2"),
			want: 1536, wantPositions: []int64{1024, 2048, 9000},
		},
		{
			name: "no gap after", positions: [3]int64{7, 7, 9000}, moving: "s3", after: id("s1"),
			want: 1536, wantPositions: []int64{1024, 2048, 9000},
		},
		{name: "itself", moving: "s1", before: id("s1"), wantErrorOfName: model.FieldBeforeID},
		{name: "unknown", moving: "s1", after: id("nope"), wantErrorOfName: model.FieldAfterID},
		{name: "of another list", moving: "s1", before: id("other"), wantErrorOfName: model.FieldBeforeID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := rowsDB(t)
			execAll(t, db, `INSERT INTO subtasks (id, todo_id, title, done, position, created_at, updated_at)
				VALUES ('other', 'b', 'o', 0, 1, '2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z')`)
			if tt.positions != [3]int64{} {
				for i, sid := range []string{"s1", "s2", "s3"} {
					if _, err := db.Write.ExecContext(t.Context(),
						"UPDATE subtasks SET position = ? WHERE id = ?", tt.positions[i], sid); err != nil {
						t.Fatal(err)
					}
				}
			}
			err := sqlitex.WithTx(context.Background(), db.Write, func(tx *sql.Tx) error {
				got, err := movePosition(t.Context(), tx, subtaskScope("a"), tt.moving, tt.before, tt.after)
				if got != tt.want {
					t.Errorf("position = %d, want %d", got, tt.want)
				}
				return err
			})
			if tt.wantErrorOfName != "" {
				if ref, ok := errors.AsType[model.ReferenceError](err); !ok || ref.Field != tt.wantErrorOfName {
					t.Errorf("error = %v, want a ReferenceError of %s", err, tt.wantErrorOfName)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := tt.wantPositions
			if want == nil {
				want = []int64{1024, 2048, 3072}
			}
			got := positions(t, db, "SELECT position FROM subtasks WHERE todo_id = 'a' ORDER BY id")
			if !slices.Equal(got, want) {
				t.Errorf("positions = %v, want %v", got, want)
			}
			if other := positions(t, db, "SELECT position FROM subtasks WHERE id = 'other'"); other[0] != 1 {
				t.Errorf("an item of another list has position %d", other[0])
			}
		})
	}
}

// A renumbered todo column keeps its trash, other columns, versions and times.
func TestMovePositionRenumbersTodoColumn(t *testing.T) {
	db := rowsDB(t)
	execAll(t, db, "UPDATE todos SET position = 1025 WHERE id = 'b'",
		`INSERT INTO todos (id, project_id, title, creator_id, position, created_at, updated_at)
		 VALUES ('e', 'p', 'e', 'u', 7000, '2026-01-02T00:00:00.000000Z', '2026-01-02T00:00:00.000000Z')`,
		"UPDATE todos SET position = 1 WHERE id = 'a'", "UPDATE todos SET position = 2 WHERE id = 'b'")
	before := "b"
	err := sqlitex.WithTx(context.Background(), db.Write, func(tx *sql.Tx) error {
		got, err := movePosition(t.Context(), tx, todoColumnScope("p", model.TodoPending), "e", &before, nil)
		if got != 1536 {
			t.Errorf("position = %d, want 1536", got)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	got := positions(t, db, "SELECT position FROM todos WHERE id IN ('a', 'b', 'c', 'd') ORDER BY id")
	if want := []int64{1024, 2048, 9000, 5000}; !slices.Equal(got, want) {
		t.Errorf("positions = %v, want %v", got, want)
	}
	unchanged := positions(t, db, `SELECT COUNT(*) FROM todos WHERE id = 'a' AND version = 2
		AND updated_at = '2026-01-03T00:00:00.000000Z'`)
	if unchanged[0] != 1 {
		t.Error("renumbering changed the version or update time")
	}
}

func positions(t *testing.T, db *sqlitex.DB, query string) []int64 {
	t.Helper()
	got, err := collect(t.Context(), db.Read, func(row scanner) (n int64, err error) {
		err = row.Scan(&n)
		return n, err
	}, query)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
