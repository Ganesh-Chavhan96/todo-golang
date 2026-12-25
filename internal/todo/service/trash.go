package service

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// TrashDeps is what a TrashService needs.
type TrashDeps struct {
	Store    model.TrashStore
	Projects model.ProjectReader
	Cursor   *cursor.Codec
	Now      func() time.Time // nil means time.Now
}

// TrashService implements model.TrashService, the business logic of the trash. It is
// safe for concurrent use.
type TrashService struct {
	store    model.TrashStore
	projects model.ProjectReader
	cursor   *cursor.Codec
	now      func() time.Time
}

var _ model.TrashService = (*TrashService)(nil)

// NewTrashService returns a TrashService.
func NewTrashService(d TrashDeps) (*TrashService, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new trash service: no Store")
	case d.Projects == nil:
		return nil, errors.New("new trash service: no Projects")
	case d.Cursor == nil:
		return nil, errors.New("new trash service: no Cursor")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &TrashService{store: d.Store, projects: d.Projects, cursor: d.Cursor, now: d.Now}, nil
}

// ListTrashedTodos implements model.TrashService.
func (s *TrashService) ListTrashedTodos(context.Context, string, string, model.PageRequest) (model.Page[model.TrashedTodo], error) {
	// TODO(S5-B)
	return model.Page[model.TrashedTodo]{}, apperr.Internal(errors.New("list trashed todos: not implemented"))
}

// RestoreTodo implements model.TrashService.
func (s *TrashService) RestoreTodo(context.Context, string, string) (model.Todo, error) {
	// TODO(S5-B)
	return model.Todo{}, apperr.Internal(errors.New("restore todo: not implemented"))
}

// PurgeTodo implements model.TrashService.
func (s *TrashService) PurgeTodo(context.Context, string, string) error {
	// TODO(S5-B)
	return apperr.Internal(errors.New("purge todo: not implemented"))
}

// ListTrashedProjects implements model.TrashService.
func (s *TrashService) ListTrashedProjects(context.Context, string, model.PageRequest) (model.Page[model.TrashedProject], error) {
	// TODO(S5-B)
	return model.Page[model.TrashedProject]{}, apperr.Internal(errors.New("list trashed projects: not implemented"))
}

// RestoreProject implements model.TrashService.
func (s *TrashService) RestoreProject(context.Context, string, string) (model.ProjectView, error) {
	// TODO(S5-B)
	return model.ProjectView{}, apperr.Internal(errors.New("restore project: not implemented"))
}

// PurgeProject implements model.TrashService.
func (s *TrashService) PurgeProject(context.Context, string, string) error {
	// TODO(S5-B)
	return apperr.Internal(errors.New("purge project: not implemented"))
}
