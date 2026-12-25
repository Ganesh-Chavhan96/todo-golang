package service

import (
	"context"
	"errors"
	"time"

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
func (s *TrashService) ListTrashedTodos(ctx context.Context, userID, projectID string, page model.PageRequest) (model.Page[model.TrashedTodo], error) {
	var none model.Page[model.TrashedTodo]
	filter := model.CursorFilter{Endpoint: model.EndpointTrashedTodos, ParentID: projectID}
	after, err := s.after(page.Cursor, filter)
	if err != nil {
		return none, err
	}
	if _, err := s.projects.Project(ctx, projectID, userID); err != nil {
		return none, storeError("get project", projectNotFound, err)
	}
	rows, err := s.store.ListTrashedTodos(ctx, projectID, after, page.Limit)
	if err != nil {
		return none, storeError("list trashed todos", projectNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortTrash, filter, func(t model.TrashedTodo) []any {
		return []any{t.DeletedAt, t.ID}
	})
	if err != nil {
		return none, err
	}
	return model.Page[model.TrashedTodo]{Items: append([]model.TrashedTodo{}, rows...), NextCursor: next}, nil
}

// RestoreTodo implements model.TrashService.
func (s *TrashService) RestoreTodo(ctx context.Context, userID, todoID string) (model.Todo, error) {
	t, err := s.store.RestoreTodo(ctx, todoID, userID, s.time())
	if err != nil {
		return model.Todo{}, storeError("restore todo", todoNotFound, err)
	}
	return t, nil
}

// PurgeTodo implements model.TrashService.
func (s *TrashService) PurgeTodo(ctx context.Context, userID, todoID string) error {
	if err := s.store.PurgeTodo(ctx, todoID, userID, s.time()); err != nil {
		return storeError("purge todo", todoNotFound, err)
	}
	return nil
}

// ListTrashedProjects implements model.TrashService.
func (s *TrashService) ListTrashedProjects(ctx context.Context, userID string, page model.PageRequest) (model.Page[model.TrashedProject], error) {
	var none model.Page[model.TrashedProject]
	filter := model.CursorFilter{Endpoint: model.EndpointTrashedProjects, ParentID: userID}
	after, err := s.after(page.Cursor, filter)
	if err != nil {
		return none, err
	}
	rows, err := s.store.ListTrashedProjects(ctx, userID, after, page.Limit)
	if err != nil {
		return none, storeError("list trashed projects", projectNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortTrash, filter, func(p model.TrashedProject) []any {
		return []any{p.DeletedAt, p.ID}
	})
	if err != nil {
		return none, err
	}
	return model.Page[model.TrashedProject]{Items: append([]model.TrashedProject{}, rows...), NextCursor: next}, nil
}

// RestoreProject implements model.TrashService.
func (s *TrashService) RestoreProject(ctx context.Context, userID, projectID string) (model.ProjectView, error) {
	p, err := s.store.RestoreProject(ctx, projectID, userID, s.time())
	if err != nil {
		return model.ProjectView{}, storeError("restore project", projectNotFound, err)
	}
	return p, nil
}

// PurgeProject implements model.TrashService.
func (s *TrashService) PurgeProject(ctx context.Context, userID, projectID string) error {
	if err := s.store.PurgeProject(ctx, projectID, userID, s.time()); err != nil {
		return storeError("purge project", projectNotFound, err)
	}
	return nil
}

// after decodes the cursor of a trash list, and returns nil without one.
func (s *TrashService) after(cursorText string, filter model.CursorFilter) (*model.TrashKey, error) {
	if cursorText == "" {
		return nil, nil
	}
	var key model.TrashKey
	if err := s.cursor.Decode(cursorText, model.SortTrash, filter, &key.DeletedAt, &key.ID); err != nil {
		return nil, err
	}
	return &key, nil
}

// time is now as the store keeps it.
func (s *TrashService) time() time.Time { return model.TruncateTime(s.now()) }
