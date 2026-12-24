package service

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// TodoDeps is what a TodoService needs.
type TodoDeps struct {
	Store    model.TodoStore
	Projects model.ProjectReader
	Cursor   *cursor.Codec
	Now      func() time.Time // nil means time.Now
}

// TodoService implements model.TodoService, the business logic of todos. It is
// safe for concurrent use.
type TodoService struct {
	store    model.TodoStore
	projects model.ProjectReader
	cursor   *cursor.Codec
	now      func() time.Time
}

var _ model.TodoService = (*TodoService)(nil)

// NewTodoService returns a TodoService.
func NewTodoService(d TodoDeps) (*TodoService, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new todo service: no Store")
	case d.Projects == nil:
		return nil, errors.New("new todo service: no Projects")
	case d.Cursor == nil:
		return nil, errors.New("new todo service: no Cursor")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &TodoService{store: d.Store, projects: d.Projects, cursor: d.Cursor, now: d.Now}, nil
}

// ListTodos implements model.TodoService.
func (s *TodoService) ListTodos(context.Context, string, string, model.TodoFilter, model.PageRequest) (model.Page[model.Todo], error) {
	// TODO(S5-A)
	return model.Page[model.Todo]{}, apperr.Internal(errors.New("list todos: not implemented"))
}

// CreateTodo implements model.TodoService.
func (s *TodoService) CreateTodo(context.Context, string, string, model.NewTodo) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, apperr.Internal(errors.New("create todo: not implemented"))
}

// GetTodo implements model.TodoService.
func (s *TodoService) GetTodo(context.Context, string, string) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, apperr.Internal(errors.New("get todo: not implemented"))
}

// UpdateTodo implements model.TodoService.
func (s *TodoService) UpdateTodo(context.Context, string, string, model.TodoPatch) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, apperr.Internal(errors.New("update todo: not implemented"))
}

// MoveTodo implements model.TodoService.
func (s *TodoService) MoveTodo(context.Context, string, string, model.TodoMove) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, apperr.Internal(errors.New("move todo: not implemented"))
}

// DeleteTodo implements model.TodoService.
func (s *TodoService) DeleteTodo(context.Context, string, string) error {
	// TODO(S5-A)
	return apperr.Internal(errors.New("delete todo: not implemented"))
}
