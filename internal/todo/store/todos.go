package store

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var _ model.TodoStore = (*Store)(nil)

// ListTodos implements model.TodoStore.
func (s *Store) ListTodos(context.Context, string, model.TodoFilter, time.Time, *model.TodoKey, int) ([]model.Todo, error) {
	// TODO(S5-A)
	return nil, errors.New("list todos: not implemented")
}

// Todo implements model.TodoStore.
func (s *Store) Todo(context.Context, string, string) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, errors.New("get todo: not implemented")
}

// CreateTodo implements model.TodoStore.
func (s *Store) CreateTodo(context.Context, model.Todo) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, errors.New("create todo: not implemented")
}

// UpdateTodo implements model.TodoStore.
func (s *Store) UpdateTodo(context.Context, string, string, model.TodoPatch, time.Time) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, errors.New("update todo: not implemented")
}

// MoveTodo implements model.TodoStore.
func (s *Store) MoveTodo(context.Context, string, string, model.TodoMove, time.Time) (model.Todo, error) {
	// TODO(S5-A)
	return model.Todo{}, errors.New("move todo: not implemented")
}

// TrashTodo implements model.TodoStore.
func (s *Store) TrashTodo(context.Context, string, string, time.Time) error {
	// TODO(S5-A)
	return errors.New("trash todo: not implemented")
}
