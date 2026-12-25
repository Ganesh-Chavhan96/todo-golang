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

// boardTodo seeds a todo of "owner"; a zero trashedAt means that it is live.
func (f fixture) boardTodo(id, projectID string, position int64, trashedAt time.Time) {
	f.t.Helper()
	var deletedAt, deletedBy *string
	if !trashedAt.IsZero() {
		when, by := sqlitex.FormatTime(trashedAt), "owner"
		deletedAt, deletedBy = &when, &by
	}
	created := sqlitex.FormatTime(at(0))
	f.exec(`INSERT INTO todos (id, project_id, title, creator_id, position, created_at, updated_at, deleted_at, deleted_by)
		VALUES (?, ?, ?, 'owner', ?, ?, ?, ?, ?)`,
		id, projectID, "Title "+id, position, created, created, deletedAt, deletedBy)
}

func (f fixture) subtask(id, todoID string) model.Subtask {
	f.t.Helper()
	s, err := f.s.CreateSubtask(f.t.Context(),
		model.Subtask{ID: id, TodoID: todoID, Title: "Title " + id, CreatedAt: at(0), UpdatedAt: at(0)}, "owner")
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// board is project p1 of "owner" with the collaborator "col" and the todo t1.
func board(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.project("p1", "owner")
	f.member("p1", "col", at(0))
	f.boardTodo("t1", "p1", 1024, time.Time{})
	return f
}

// subtaskIDs returns the IDs of the list of the todo, in pages of 2.
func (f fixture) subtaskIDs(todoID string) []string {
	f.t.Helper()
	return pages(f.t,
		func(k *model.SubtaskKey, n int) ([]model.Subtask, error) {
			return f.s.ListSubtasks(f.t.Context(), todoID, k, n)
		},
		func(s model.Subtask) model.SubtaskKey { return model.SubtaskKey{Position: s.Position, ID: s.ID} },
		func(s model.Subtask) string { return s.ID })
}

func subtaskData(id, title string) map[string]any {
	return map[string]any{"todo_id": "t1", "subtask_id": id, "title": title}
}

func TestSubtaskWrites(t *testing.T) {
	f := board(t)
	ctx := t.Context()
	skip := f.eventCount()
	todoState := func() string {
		return f.str("SELECT version || ' ' || updated_at FROM todos WHERE id = 't1'")
	}
	before := todoState()

	s1 := f.subtask("s1", "t1")
	want := model.Subtask{ID: "s1", TodoID: "t1", Title: "Title s1", Position: 1024, CreatedAt: at(0), UpdatedAt: at(0)}
	if s1 != want {
		t.Errorf("created %+v, want %+v", s1, want)
	}
	if s2 := f.subtask("s2", "t1"); s2.Position != 2048 {
		t.Errorf("second position %d", s2.Position)
	}

	title, done, notDone := "New", true, false
	got, err := f.s.UpdateSubtask(ctx, "s1", "col", model.SubtaskPatch{Title: &title, Done: &done}, at(time.Hour))
	want.Title, want.Done, want.UpdatedAt = "New", true, at(time.Hour)
	if err != nil || got != want {
		t.Errorf("updated %+v, %v", got, err)
	}
	// Unchanged values still emit, and an omitted field is kept.
	if _, err := f.s.UpdateSubtask(ctx, "s1", "owner", model.SubtaskPatch{Title: &title}, at(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err = f.s.UpdateSubtask(ctx, "s1", "owner", model.SubtaskPatch{Done: &notDone}, at(3*time.Hour))
	if err != nil || got.Title != "New" || got.Done {
		t.Errorf("unchecked %+v, %v", got, err)
	}
	got, err = f.s.MoveSubtask(ctx, "s1", "col", model.SubtaskMove{}, at(4*time.Hour))
	if err != nil || got.Position != 3072 || got.UpdatedAt != at(4*time.Hour) {
		t.Errorf("moved %+v, %v", got, err)
	}
	if err := f.s.DeleteSubtask(ctx, "s1", "col", at(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := f.subtaskIDs("t1"); !slices.Equal(got, []string{"s2"}) {
		t.Errorf("after delete %v", got)
	}
	if after := todoState(); after != before {
		t.Errorf("todo changed from %s to %s", before, after)
	}

	toggled := func(done bool) map[string]any {
		d := subtaskData("s1", "New")
		d["done"] = done
		return d
	}
	f.wantEvents(skip,
		ev(events.SubtaskAdded, "p1", "owner", at(0), subtaskData("s1", "Title s1")),
		ev(events.SubtaskAdded, "p1", "owner", at(0), subtaskData("s2", "Title s2")),
		ev(events.SubtaskUpdated, "p1", "col", at(time.Hour), subtaskData("s1", "New")),
		ev(events.SubtaskToggled, "p1", "col", at(time.Hour), toggled(true)),
		ev(events.SubtaskUpdated, "p1", "owner", at(2*time.Hour), subtaskData("s1", "New")),
		ev(events.SubtaskToggled, "p1", "owner", at(3*time.Hour), toggled(false)),
		ev(events.SubtaskMoved, "p1", "col", at(4*time.Hour), subtaskData("s1", "New")),
		ev(events.SubtaskDeleted, "p1", "col", at(5*time.Hour), subtaskData("s1", "New")))
}

func TestSubtaskMoves(t *testing.T) {
	f := board(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		f.subtask(id, "t1")
	}
	move := func(id string, m model.SubtaskMove, want ...string) {
		t.Helper()
		if _, err := f.s.MoveSubtask(ctx, id, "owner", m, at(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if got := f.subtaskIDs("t1"); !slices.Equal(got, want) {
			t.Errorf("move %s: %v, want %v", id, got, want)
		}
	}
	ref := func(s string) *string { return &s }
	move("e", model.SubtaskMove{BeforeID: ref("a")}, "e", "a", "b", "c", "d")
	move("e", model.SubtaskMove{AfterID: ref("b")}, "a", "b", "e", "c", "d")
	move("a", model.SubtaskMove{}, "b", "e", "c", "d", "a")

	// No gap is left between b and e, so that the list is renumbered.
	f.exec("UPDATE subtasks SET position = 1 WHERE id = 'b'")
	f.exec("UPDATE subtasks SET position = 2 WHERE id = 'e'")
	move("d", model.SubtaskMove{AfterID: ref("b")}, "b", "d", "e", "c", "a")
	if got := f.str("SELECT updated_at FROM subtasks WHERE id = 'c'"); got != sqlitex.FormatTime(at(0)) {
		t.Errorf("renumbering changed updated_at of c to %s", got)
	}

	f.boardTodo("t2", "p1", 2048, time.Time{})
	f.subtask("other", "t2")
	for name, tt := range map[string]struct {
		move  model.SubtaskMove
		field string
	}{
		"itself":     {model.SubtaskMove{BeforeID: ref("a")}, model.FieldBeforeID},
		"other todo": {model.SubtaskMove{AfterID: ref("other")}, model.FieldAfterID},
		"missing":    {model.SubtaskMove{BeforeID: ref("nope")}, model.FieldBeforeID},
	} {
		before := f.eventCount()
		_, err := f.s.MoveSubtask(ctx, "a", "owner", tt.move, at(time.Hour))
		if got, ok := errors.AsType[model.ReferenceError](err); !ok || got.Field != tt.field {
			t.Errorf("%s: error %v", name, err)
		}
		if f.eventCount() != before {
			t.Errorf("%s: a failed move wrote events", name)
		}
	}
}

func TestSubtaskAccess(t *testing.T) {
	f := board(t)
	ctx := t.Context()
	f.subtask("s1", "t1")
	wantNotFound := func(when, user string) {
		t.Helper()
		title := "x"
		for name, call := range map[string]func() error{
			"check": func() error { return f.s.CheckTodoAccess(ctx, "t1", user) },
			"create": func() error {
				_, err := f.s.CreateSubtask(ctx, model.Subtask{ID: "n", TodoID: "t1", Title: "n", CreatedAt: at(0), UpdatedAt: at(0)}, user)
				return err
			},
			"update": func() error {
				_, err := f.s.UpdateSubtask(ctx, "s1", user, model.SubtaskPatch{Title: &title}, at(0))
				return err
			},
			"delete": func() error { return f.s.DeleteSubtask(ctx, "s1", user, at(0)) },
			"move": func() error {
				_, err := f.s.MoveSubtask(ctx, "s1", user, model.SubtaskMove{}, at(0))
				return err
			},
		} {
			t.Run(when+"/"+name, func(t *testing.T) {
				f := f
				f.t = t
				f.wantErr(model.ErrNotFound, call)
			})
		}
	}
	if err := f.s.CheckTodoAccess(ctx, "t1", "col"); err != nil {
		t.Error(err)
	}
	wantNotFound("non-member", "stranger")
	if err := f.s.DeleteSubtask(ctx, "nope", "owner", at(0)); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("unknown subtask: %v", err)
	}
	f.exec("UPDATE todos SET deleted_at = ?, deleted_by = 'owner' WHERE id = 't1'", sqlitex.FormatTime(at(0)))
	wantNotFound("trashed todo", "owner")
	f.exec("UPDATE todos SET deleted_at = NULL, deleted_by = NULL WHERE id = 't1'")
	if err := f.s.TrashProject(ctx, "p1", "owner", at(0)); err != nil {
		t.Fatal(err)
	}
	wantNotFound("trashed project", "owner")
}
