package service

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var boardNow = time.Date(2026, 4, 1, 10, 0, 0, 1234, time.UTC)

type boardEnv struct {
	call     *boardCall
	subtasks *SubtaskService
	trash    *TrashService
}

func newBoardEnv(t *testing.T) boardEnv {
	t.Helper()
	codec, err := cursor.New([]config.CursorKey{{Version: "v1", Key: []byte("test-key-test-key-test-key-12345")}})
	if err != nil {
		t.Fatal(err)
	}
	call := &boardCall{err: map[string]error{}}
	at := boardNow
	project := func(id string) model.TrashedProject {
		return model.TrashedProject{ProjectView: model.ProjectView{Project: model.Project{ID: id, DeletedAt: &at}}}
	}
	trash := fakeTrashStore{
		boardCall: call,
		todos: []model.TrashedTodo{
			{Todo: model.Todo{ID: "c"}, DeletedAt: at},
			{Todo: model.Todo{ID: "b"}, DeletedAt: at},
			{Todo: model.Todo{ID: "a"}, DeletedAt: at},
		},
		projects: []model.TrashedProject{project("c"), project("b"), project("a")},
	}
	e := boardEnv{call: call}
	now := func() time.Time { return boardNow }
	e.subtasks, err = NewSubtaskService(SubtaskDeps{
		Store: fakeSubtaskStore{
			boardCall: call,
			rows:      []model.Subtask{{ID: "a", Position: 1}, {ID: "b", Position: 2}, {ID: "c", Position: 3}},
		},
		Cursor: codec, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	e.trash, err = NewTrashService(TrashDeps{Store: trash, Projects: trash, Cursor: codec, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// boardPages reads every page and returns the IDs.
func boardPages[T any](t *testing.T, list func(model.PageRequest) (model.Page[T], error), id func(T) string) []string {
	t.Helper()
	request := model.PageRequest{Limit: 2}
	var ids []string
	for {
		p, err := list(request)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range p.Items {
			ids = append(ids, id(item))
		}
		if p.NextCursor == nil {
			return ids
		}
		request.Cursor = *p.NextCursor
	}
}

func TestBoardLists(t *testing.T) {
	e := newBoardEnv(t)
	ctx := context.Background()
	subtasks := func(p model.PageRequest) (model.Page[model.Subtask], error) {
		return e.subtasks.ListSubtasks(ctx, "u", "t", p)
	}
	todos := func(p model.PageRequest) (model.Page[model.TrashedTodo], error) {
		return e.trash.ListTrashedTodos(ctx, "u", "p", p)
	}
	projects := func(p model.PageRequest) (model.Page[model.TrashedProject], error) {
		return e.trash.ListTrashedProjects(ctx, "u", p)
	}
	for name, got := range map[string][]string{
		"subtasks": boardPages(t, subtasks, func(s model.Subtask) string { return s.ID }),
		"todos":    boardPages(t, todos, func(x model.TrashedTodo) string { return x.ID }),
		"projects": boardPages(t, projects, func(p model.TrashedProject) string { return p.ID }),
	} {
		want := []string{"c", "b", "a"}
		if name == "subtasks" {
			want = []string{"a", "b", "c"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}

	// A cursor belongs to one list and one parent.
	first, err := todos(model.PageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	next := model.PageRequest{Limit: 2, Cursor: *first.NextCursor}
	for name, call := range map[string]func() error{
		"other list":    func() error { return second(projects(next)) },
		"other project": func() error { return second(e.trash.ListTrashedTodos(ctx, "u", "q", next)) },
		"subtasks":      func() error { return second(subtasks(next)) },
	} {
		got, ok := errors.AsType[*apperr.Error](call())
		if !ok || got.Status != http.StatusBadRequest {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestBoardWrites(t *testing.T) {
	e := newBoardEnv(t)
	ctx := context.Background()
	now := model.TruncateTime(boardNow)
	title := "x"
	patch := model.SubtaskPatch{Title: &title}
	move := model.SubtaskMove{BeforeID: &title}

	created, err := e.subtasks.CreateSubtask(ctx, "u", "t", "Read")
	if err != nil || created.ID == "" || created.TodoID != "t" || created.Title != "Read" || created.Done ||
		created.CreatedAt != now || created.UpdatedAt != now {
		t.Errorf("created %+v, %v", created, err)
	}

	for _, tt := range []struct {
		method   string
		notFound string
		call     func() error
		args     []any
	}{
		{"CreateSubtask", todoNotFound, func() error { return second(e.subtasks.CreateSubtask(ctx, "u", "t", "x")) }, nil},
		{
			"UpdateSubtask", subtaskNotFound, func() error { return second(e.subtasks.UpdateSubtask(ctx, "u", "s", patch)) },
			[]any{"s", "u", patch, now},
		},
		{
			"DeleteSubtask", subtaskNotFound, func() error { return e.subtasks.DeleteSubtask(ctx, "u", "s") },
			[]any{"s", "u", now},
		},
		{
			"MoveSubtask", subtaskNotFound, func() error { return second(e.subtasks.MoveSubtask(ctx, "u", "s", move)) },
			[]any{"s", "u", move, now},
		},
		{
			"RestoreTodo", todoNotFound, func() error { return second(e.trash.RestoreTodo(ctx, "u", "t")) },
			[]any{"t", "u", now},
		},
		{"PurgeTodo", todoNotFound, func() error { return e.trash.PurgeTodo(ctx, "u", "t") }, []any{"t", "u", now}},
		{
			"RestoreProject", projectNotFound, func() error { return second(e.trash.RestoreProject(ctx, "u", "p")) },
			[]any{"p", "u", now},
		},
		{
			"PurgeProject", projectNotFound, func() error { return e.trash.PurgeProject(ctx, "u", "p") },
			[]any{"p", "u", now},
		},
	} {
		if err := tt.call(); err != nil {
			t.Errorf("%s: %v", tt.method, err)
		}
		if tt.args != nil && (e.call.name != tt.method || !reflect.DeepEqual(e.call.args, tt.args)) {
			t.Errorf("%s: store got %s %v", tt.method, e.call.name, e.call.args)
		}
		e.call.err[tt.method] = model.ErrNotFound
		wantError(t, tt.call(), http.StatusNotFound, apperr.CodeNotFound, tt.notFound)
		e.call.err[tt.method] = errors.New("disk")
		if got, ok := errors.AsType[*apperr.Error](tt.call()); !ok || got.Code != apperr.CodeInternal {
			t.Errorf("%s: %v", tt.method, got)
		}
	}
}

func TestBoardListErrors(t *testing.T) {
	ctx := context.Background()
	page := model.PageRequest{Limit: 2}
	for _, tt := range []struct {
		method string
		call   func(boardEnv) error
	}{
		{"CheckTodoAccess", func(e boardEnv) error { return second(e.subtasks.ListSubtasks(ctx, "u", "t", page)) }},
		{"ListSubtasks", func(e boardEnv) error { return second(e.subtasks.ListSubtasks(ctx, "u", "t", page)) }},
		{"Project", func(e boardEnv) error { return second(e.trash.ListTrashedTodos(ctx, "u", "p", page)) }},
		{"ListTrashedTodos", func(e boardEnv) error { return second(e.trash.ListTrashedTodos(ctx, "u", "p", page)) }},
		{"ListTrashedProjects", func(e boardEnv) error { return second(e.trash.ListTrashedProjects(ctx, "u", page)) }},
	} {
		e := newBoardEnv(t)
		e.call.err[tt.method] = model.ErrNotFound
		got, ok := errors.AsType[*apperr.Error](tt.call(e))
		if !ok || got.Code != apperr.CodeNotFound || e.call.name != tt.method {
			t.Errorf("%s: %v, last call %s", tt.method, got, e.call.name)
		}
	}
}
