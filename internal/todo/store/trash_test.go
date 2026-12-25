package store_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func (f fixture) activity(id, projectID string) {
	f.t.Helper()
	f.exec(`INSERT INTO activity (event_id, project_id, seq, type, actor_id, data, occurred_at)
		VALUES (?, ?, 1, 'TodoCreated', 'owner', '{}', ?)`, id, projectID, sqlitex.FormatTime(at(0)))
}

func trashKey(deletedAt time.Time, id string) model.TrashKey {
	return model.TrashKey{DeletedAt: deletedAt, ID: id}
}

func TestTrashedTodoList(t *testing.T) {
	f := board(t)
	f.boardTodo("old", "p1", 1, at(0))
	f.boardTodo("tie-a", "p1", 1, at(time.Hour))
	f.boardTodo("tie-b", "p1", 1, at(time.Hour))
	f.boardTodo("new", "p1", 1, at(2*time.Hour))
	f.subtask("s1", "t1")

	got := pages(t,
		func(k *model.TrashKey, n int) ([]model.TrashedTodo, error) {
			return f.s.ListTrashedTodos(t.Context(), "p1", k, n)
		},
		func(todo model.TrashedTodo) model.TrashKey { return trashKey(todo.DeletedAt, todo.ID) },
		func(todo model.TrashedTodo) string { return todo.ID })
	if want := []string{"new", "tie-b", "tie-a", "old"}; !slices.Equal(got, want) {
		t.Errorf("trash %v, want %v", got, want)
	}
}

func TestTrashedProjectList(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	for i, id := range []string{"a", "b", "c", "live"} {
		f.project(id, "owner")
		f.member(id, "col", at(0))
		if id != "live" {
			// b and c are trashed at the same time.
			if err := f.s.TrashProject(ctx, id, "owner", at(time.Duration(min(i, 1))*time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := pages(t,
		func(k *model.TrashKey, n int) ([]model.TrashedProject, error) {
			return f.s.ListTrashedProjects(ctx, "col", k, n)
		},
		func(p model.TrashedProject) model.TrashKey { return trashKey(*p.DeletedAt, p.ID) },
		func(p model.TrashedProject) string { return p.ID })
	if want := []string{"c", "b", "a"}; !slices.Equal(got, want) {
		t.Errorf("trash %v, want %v", got, want)
	}
	first, err := f.s.ListTrashedProjects(ctx, "col", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p := first[0]; p.Role != model.RoleCollaborator || !p.Shared || *p.DeletedBy != "owner" || *p.DeletedAt != at(time.Hour) {
		t.Errorf("project %+v", p)
	}
	none, err := f.s.ListTrashedProjects(ctx, "stranger", nil, 10)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("stranger sees %v, %v", none, err)
	}
}

func TestRestoreTodo(t *testing.T) {
	f := board(t)
	ctx := t.Context()
	f.boardTodo("t2", "p1", 500, at(0))
	f.boardTodo("t3", "p1", 9000, at(0)) // trashed, so it isn't the end of the column
	restore := func(todo, user string) func() error {
		return func() error {
			_, err := f.s.RestoreTodo(ctx, todo, user, at(time.Hour))
			return err
		}
	}
	f.wantErr(model.ErrNotFound, restore("t2", "stranger"))
	f.wantErr(model.ErrForbidden, restore("t2", "col"))
	f.wantErr(model.ErrNotFound, restore("t1", "owner")) // not in the trash
	f.wantErr(model.ErrNotFound, restore("nope", "owner"))

	skip := f.eventCount()
	got, err := f.s.RestoreTodo(ctx, "t2", "owner", at(time.Hour))
	if err != nil || got.Position != 2048 || got.Version != 1 || got.UpdatedAt != at(time.Hour) {
		t.Errorf("restored %+v, %v", got, err)
	}
	f.wantEvents(skip, ev(events.TodoRestored, "p1", "owner", at(time.Hour),
		map[string]any{"todo_id": "t2", "title": "Title t2", "status": "pending"}))

	if err := f.s.TrashProject(ctx, "p1", "owner", at(time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.wantErr(conflict(model.ReasonProjectTrashed), restore("t3", "owner"))
	f.wantErr(model.ErrForbidden, restore("t3", "col"))
}

func TestPurgeTodo(t *testing.T) {
	f := board(t)
	ctx := t.Context()
	f.boardTodo("t2", "p1", 2048, time.Time{})
	f.subtask("s1", "t2")
	f.exec("UPDATE todos SET deleted_at = ?, deleted_by = 'col' WHERE id = 't2'", sqlitex.FormatTime(at(0)))
	f.activity("e1", "p1")
	purge := func(todo, user string) func() error {
		return func() error { return f.s.PurgeTodo(ctx, todo, user, at(time.Hour)) }
	}
	f.wantErr(model.ErrNotFound, purge("t2", "stranger"))
	f.wantErr(model.ErrForbidden, purge("t2", "col"))
	f.wantErr(model.ErrNotFound, purge("t1", "owner"))

	skip := f.eventCount()
	if err := purge("t2", "owner")(); err != nil {
		t.Fatal(err)
	}
	f.wantEvents(skip, ev(events.TodoPurged, "p1", "owner", at(time.Hour),
		map[string]any{"todo_id": "t2", "title": "Title t2", "reason": "manual"}))
	if got := f.str(`SELECT (SELECT COUNT(*) FROM todos WHERE id = 't2') || ' ' ||
		(SELECT COUNT(*) FROM subtasks) || ' ' || (SELECT COUNT(*) FROM activity)`); got != "0 0 1" {
		t.Errorf("todos, subtasks and activity: %s", got)
	}
	f.wantErr(model.ErrNotFound, purge("t2", "owner"))

	f.boardTodo("t3", "p1", 1, at(0))
	if err := f.s.TrashProject(ctx, "p1", "owner", at(0)); err != nil {
		t.Fatal(err)
	}
	f.wantErr(model.ErrNotFound, purge("t3", "owner"))
}

// trashedBoard is board with a live todo t1, a todo "early" that was trashed
// first, a subtask and a pending invitation, all then trashed with p1.
func trashedBoard(t *testing.T) fixture {
	t.Helper()
	f := board(t)
	f.boardTodo("early", "p1", 2048, at(0))
	f.subtask("s1", "t1")
	f.invite("i1", "p1", "bob", at(0))
	if err := f.s.TrashProject(t.Context(), "p1", "owner", at(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRestoreProject(t *testing.T) {
	f := trashedBoard(t)
	ctx := t.Context()
	restore := func(project, user string) func() error {
		return func() error {
			_, err := f.s.RestoreProject(ctx, project, user, at(2*time.Hour))
			return err
		}
	}
	f.wantErr(model.ErrNotFound, restore("p1", "stranger"))
	f.wantErr(model.ErrForbidden, restore("p1", "col"))
	f.wantErr(model.ErrNotFound, restore("nope", "owner"))

	skip := f.eventCount()
	got, err := f.s.RestoreProject(ctx, "p1", "owner", at(2*time.Hour))
	if err != nil || got.ID != "p1" || got.DeletedAt != nil || got.Role != model.RoleOwner || !got.Shared ||
		got.UpdatedAt != at(0) {
		t.Errorf("restored %+v, %v", got, err)
	}
	f.wantEvents(skip, ev(events.ProjectRestored, "p1", "owner", at(2*time.Hour), map[string]any{"name": "Name p1"}))
	if got := f.str("SELECT deleted_at FROM todos WHERE id = 't1'"); got != "<null>" {
		t.Errorf("t1 deleted_at %s", got)
	}
	if got := f.str("SELECT deleted_at FROM todos WHERE id = 'early'"); got != sqlitex.FormatTime(at(0)) {
		t.Errorf("early deleted_at %s", got)
	}
	if got := f.str("SELECT status FROM invitations WHERE id = 'i1'"); got != "cancelled" {
		t.Errorf("invitation %s", got)
	}
	f.wantErr(model.ErrNotFound, restore("p1", "owner"))
}

func TestPurgeProject(t *testing.T) {
	f := trashedBoard(t)
	ctx := t.Context()
	f.project("p2", "owner")
	f.activity("e1", "p1")
	f.activity("e2", "p2")
	purge := func(project, user string) func() error {
		return func() error { return f.s.PurgeProject(ctx, project, user, at(2*time.Hour)) }
	}
	f.wantErr(model.ErrNotFound, purge("p1", "stranger"))
	f.wantErr(model.ErrForbidden, purge("p1", "col"))
	f.wantErr(model.ErrNotFound, purge("p2", "owner")) // not in the trash

	before := f.eventCount()
	if err := purge("p1", "owner")(); err != nil {
		t.Fatal(err)
	}
	// No event is added, and the unsent ones stay.
	if after := f.eventCount(); after != before {
		t.Errorf("events went from %d to %d", before, after)
	}
	if got := f.str(`SELECT (SELECT COUNT(*) FROM projects) || ' ' ||
		(SELECT COUNT(*) FROM project_members WHERE project_id = 'p1') || ' ' ||
		(SELECT COUNT(*) FROM invitations) || ' ' || (SELECT COUNT(*) FROM todos) || ' ' ||
		(SELECT COUNT(*) FROM subtasks) || ' ' || (SELECT group_concat(project_id) FROM activity)`); got != "1 0 0 0 0 p2" {
		t.Errorf("left over: %s", got)
	}
	if err := purge("p1", "owner")(); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("second purge: %v", err)
	}
}
