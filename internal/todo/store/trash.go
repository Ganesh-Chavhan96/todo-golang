package store

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var _ model.TrashStore = (*Store)(nil)

// ListTrashedTodos implements model.TrashStore.
func (s *Store) ListTrashedTodos(context.Context, string, *model.TrashKey, int) ([]model.TrashedTodo, error) {
	// TODO(S5-B)
	return nil, errors.New("list trashed todos: not implemented")
}

// ListTrashedProjects implements model.TrashStore.
func (s *Store) ListTrashedProjects(context.Context, string, *model.TrashKey, int) ([]model.TrashedProject, error) {
	// TODO(S5-B)
	return nil, errors.New("list trashed projects: not implemented")
}

// RestoreTodo implements model.TrashStore.
func (s *Store) RestoreTodo(context.Context, string, string, time.Time) (model.Todo, error) {
	// TODO(S5-B)
	return model.Todo{}, errors.New("restore todo: not implemented")
}

// PurgeTodo implements model.TrashStore.
func (s *Store) PurgeTodo(context.Context, string, string, time.Time) error {
	// TODO(S5-B)
	return errors.New("purge todo: not implemented")
}

// RestoreProject implements model.TrashStore.
func (s *Store) RestoreProject(context.Context, string, string, time.Time) (model.ProjectView, error) {
	// TODO(S5-B)
	return model.ProjectView{}, errors.New("restore project: not implemented")
}

// PurgeProject implements model.TrashStore.
func (s *Store) PurgeProject(context.Context, string, string, time.Time) error {
	// TODO(S5-B)
	return errors.New("purge project: not implemented")
}
