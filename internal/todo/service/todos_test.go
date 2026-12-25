package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var todoNow = time.Date(2026, 3, 1, 12, 0, 0, 123456789, time.FixedZone("IST", 19800))

// fakeTodoStore records the last call and returns err from every method. It is
// also the ProjectReader, with its own error.
type fakeTodoStore struct {
	err, projectErr error
	rows            []model.Todo

	calls   []string
	ids     []string
	created model.Todo
	after   *model.TodoKey
	now     time.Time
}

func (f *fakeTodoStore) record(call string, now time.Time, ids ...string) error {
	f.calls, f.now, f.ids = append(f.calls, call), now, ids
	return f.err
}

func (f *fakeTodoStore) Project(context.Context, string, string) (model.ProjectView, error) {
	f.calls = append(f.calls, "Project")
	return model.ProjectView{}, f.projectErr
}

func (f *fakeTodoStore) ListTodos(_ context.Context, projectID string, _ model.TodoFilter, now time.Time, after *model.TodoKey, _ int) ([]model.Todo, error) {
	f.after = after
	return f.rows, f.record("ListTodos", now, projectID)
}

func (f *fakeTodoStore) Todo(_ context.Context, todoID, userID string) (model.Todo, error) {
	return model.Todo{ID: todoID}, f.record("Todo", time.Time{}, todoID, userID)
}

func (f *fakeTodoStore) CreateTodo(_ context.Context, t model.Todo) (model.Todo, error) {
	f.created = t
	return t, f.record("CreateTodo", t.CreatedAt)
}

func (f *fakeTodoStore) UpdateTodo(_ context.Context, todoID, actorID string, _ model.TodoPatch, now time.Time) (model.Todo, error) {
	return model.Todo{ID: todoID}, f.record("UpdateTodo", now, todoID, actorID)
}

func (f *fakeTodoStore) MoveTodo(_ context.Context, todoID, actorID string, _ model.TodoMove, now time.Time) (model.Todo, error) {
	return model.Todo{ID: todoID}, f.record("MoveTodo", now, todoID, actorID)
}

func (f *fakeTodoStore) TrashTodo(_ context.Context, todoID, actorID string, now time.Time) error {
	return f.record("TrashTodo", now, todoID, actorID)
}

func newTodoEnv(t *testing.T) (*TodoService, *fakeTodoStore) {
	t.Helper()
	codec, err := cursor.New([]config.CursorKey{{Version: "v1", Key: []byte("0123456789abcdef0123456789abcdef")}})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTodoStore{}
	s, err := NewTodoService(TodoDeps{Store: f, Projects: f, Cursor: codec, Now: func() time.Time { return todoNow }})
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func TestCreateTodoFillsTheTodo(t *testing.T) {
	s, f := newTodoEnv(t)
	col := "col"
	got, err := s.CreateTodo(t.Context(), "u", "p", model.NewTodo{
		Title: "T", Description: "D", Status: model.TodoDone, Priority: model.PriorityLow, AssigneeID: &col,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := model.TruncateTime(todoNow)
	want := model.Todo{
		ID: got.ID, ProjectID: "p", Title: "T", Description: "D", Status: model.TodoDone, Priority: model.PriorityLow,
		AssigneeID: &col, CreatorID: "u", CreatedAt: now, UpdatedAt: now,
	}
	if got.ID == "" || f.created != want {
		t.Errorf("created %+v, want %+v", f.created, want)
	}
}

func TestTodoCalls(t *testing.T) {
	ctx := t.Context()
	for _, tt := range []struct {
		call string
		run  func(*TodoService) error
		ids  string
	}{
		{"Todo", func(s *TodoService) error { return second(s.GetTodo(ctx, "u", "t")) }, "t,u"},
		{"UpdateTodo", func(s *TodoService) error { return second(s.UpdateTodo(ctx, "u", "t", model.TodoPatch{})) }, "t,u"},
		{"MoveTodo", func(s *TodoService) error { return second(s.MoveTodo(ctx, "u", "t", model.TodoMove{})) }, "t,u"},
		{"TrashTodo", func(s *TodoService) error { return s.DeleteTodo(ctx, "u", "t") }, "t,u"},
	} {
		t.Run(tt.call, func(t *testing.T) {
			s, f := newTodoEnv(t)
			if err := tt.run(s); err != nil {
				t.Fatal(err)
			}
			if f.calls[0] != tt.call || strings.Join(f.ids, ",") != tt.ids {
				t.Errorf("%v %v", f.calls, f.ids)
			}
			if tt.call != "Todo" && !f.now.Equal(model.TruncateTime(todoNow)) {
				t.Errorf("now %v", f.now)
			}
			f.err = model.ErrNotFound
			wantError(t, tt.run(s), 404, apperr.CodeNotFound, todoNotFound)
			f.err = errors.New("boom")
			wantError(t, tt.run(s), 500, apperr.CodeInternal, "internal server error")
		})
	}
}

func TestListTodosPages(t *testing.T) {
	due := model.TruncateTime(todoNow)
	last := model.Todo{ID: "b", Status: model.TodoDone, Position: 7, DueDate: &due, CreatedAt: due}
	for _, tt := range []struct {
		sort model.TodoSort
		row  model.Todo
		want model.TodoKey
	}{
		{model.TodoSortPosition, last, model.TodoKey{Status: model.TodoDone, Position: 7, ID: "b"}},
		{model.TodoSortDueDate, last, model.TodoKey{DueDate: &due, ID: "b"}},
		{model.TodoSortDueDate, model.Todo{ID: "b"}, model.TodoKey{ID: "b"}},
		{model.TodoSortCreatedAt, last, model.TodoKey{CreatedAt: due, ID: "b"}},
	} {
		s, f := newTodoEnv(t)
		f.rows = []model.Todo{{ID: "a"}, tt.row, {ID: "c"}}
		filter := model.TodoFilter{Sort: tt.sort}
		first, err := s.ListTodos(t.Context(), "u", "p", filter, model.PageRequest{Limit: 2})
		if err != nil || len(first.Items) != 2 || first.NextCursor == nil || f.after != nil {
			t.Fatalf("%s: %+v, %v", tt.sort, first, err)
		}
		f.rows = nil
		next, err := s.ListTodos(t.Context(), "u", "p", filter, model.PageRequest{Limit: 2, Cursor: *first.NextCursor})
		if err != nil || next.Items == nil || len(next.Items) != 0 || next.NextCursor != nil {
			t.Fatalf("%s: %+v, %v", tt.sort, next, err)
		}
		got := *f.after
		sameDue := got.DueDate == nil && tt.want.DueDate == nil ||
			got.DueDate != nil && tt.want.DueDate != nil && got.DueDate.Equal(*tt.want.DueDate)
		got.DueDate, tt.want.DueDate = nil, nil
		if !sameDue || got != tt.want {
			t.Errorf("%s: after %+v, want %+v", tt.sort, f.after, tt.want)
		}
	}
}

func TestListTodosCursorBinding(t *testing.T) {
	s, f := newTodoEnv(t)
	f.rows = []model.Todo{{ID: "a"}, {ID: "b"}}
	status, assignee, priority, yes := model.TodoPending, "col", model.PriorityHigh, true
	base := model.TodoFilter{Sort: model.TodoSortPosition}
	first, err := s.ListTodos(t.Context(), "u", "p", base, model.PageRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	token := *first.NextCursor
	other := func(change func(*model.TodoFilter)) model.TodoFilter {
		filter := base
		change(&filter)
		return filter
	}
	for name, tt := range map[string]struct {
		project, cursor string
		filter          model.TodoFilter
	}{
		"tampered":         {"p", "x" + token, base},
		"truncated":        {"p", token[:len(token)-2], base},
		"another project":  {"q", token, base},
		"another sort":     {"p", token, model.TodoFilter{Sort: model.TodoSortCreatedAt}},
		"another status":   {"p", token, other(func(f *model.TodoFilter) { f.Status = &status })},
		"another assignee": {"p", token, other(func(f *model.TodoFilter) { f.AssigneeID = &assignee })},
		"another priority": {"p", token, other(func(f *model.TodoFilter) { f.Priority = &priority })},
		"another overdue":  {"p", token, other(func(f *model.TodoFilter) { f.Overdue = &yes })},
		"another search":   {"p", token, other(func(f *model.TodoFilter) { f.Query = "go" })},
	} {
		f.calls = nil
		_, err := s.ListTodos(t.Context(), "u", tt.project, tt.filter, model.PageRequest{Limit: 1, Cursor: tt.cursor})
		if e, ok := errors.AsType[*apperr.Error](err); !ok || e.Code != apperr.CodeInvalidCursor {
			t.Errorf("%s: %v", name, err)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s: called %v", name, f.calls)
		}
	}
}

func TestTodoProjectNotFound(t *testing.T) {
	s, f := newTodoEnv(t)
	f.projectErr = model.ErrNotFound
	_, err := s.ListTodos(t.Context(), "u", "p", model.TodoFilter{}, model.PageRequest{Limit: 1})
	wantError(t, err, 404, apperr.CodeNotFound, projectNotFound)
	if len(f.calls) != 1 {
		t.Errorf("calls %v", f.calls)
	}
	f.err = model.ErrNotFound
	_, err = s.CreateTodo(t.Context(), "u", "p", model.NewTodo{})
	wantError(t, err, 404, apperr.CodeNotFound, projectNotFound)
}

// A cursor of another list of the same project is no todo cursor (AC-19.5).
func TestListTodosRefusesCursorOfAnotherEndpoint(t *testing.T) {
	s, _ := newTodoEnv(t)
	id := "a"
	token, err := s.cursor.Encode(model.SortTodosPosition, model.TodoCursorFilter{
		CursorFilter: model.CursorFilter{Endpoint: model.EndpointTrashedTodos, ParentID: "p"},
	}, []any{model.TodoPending, int64(1), id})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ListTodos(t.Context(), "u", "p", model.TodoFilter{}, model.PageRequest{Limit: 1, Cursor: token})
	if e, ok := errors.AsType[*apperr.Error](err); !ok || e.Code != apperr.CodeInvalidCursor {
		t.Errorf("%v", err)
	}
}
