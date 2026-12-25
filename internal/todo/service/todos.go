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
func (s *TodoService) ListTodos(ctx context.Context, userID, projectID string, filter model.TodoFilter, page model.PageRequest) (model.Page[model.Todo], error) {
	var none model.Page[model.Todo]
	bound := model.TodoCursorFilter{
		CursorFilter: model.CursorFilter{Endpoint: model.EndpointTodos, ParentID: projectID},
		Status:       filter.Status,
		AssigneeID:   filter.AssigneeID,
		Priority:     filter.Priority,
		Overdue:      filter.Overdue,
		Query:        filter.Query,
	}
	var after *model.TodoKey
	if page.Cursor != "" {
		after = &model.TodoKey{}
		sort, keys := todoCursor(filter.Sort, after)
		if err := s.cursor.Decode(page.Cursor, sort, bound, keys...); err != nil {
			return none, err
		}
	}
	if _, err := s.projects.Project(ctx, projectID, userID); err != nil {
		return none, storeError("list todos", projectNotFound, err)
	}
	rows, err := s.store.ListTodos(ctx, projectID, filter, s.time(), after, page.Limit)
	if err != nil {
		return none, storeError("list todos", projectNotFound, err)
	}
	var next *string
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		last := rows[len(rows)-1]
		sort, keys := todoCursor(filter.Sort, &model.TodoKey{
			Status: last.Status, Position: last.Position, DueDate: last.DueDate, CreatedAt: last.CreatedAt, ID: last.ID,
		})
		token, err := s.cursor.Encode(sort, bound, keys)
		if err != nil {
			return none, internal("encode cursor", err)
		}
		next = &token
	}
	return model.Page[model.Todo]{Items: append([]model.Todo{}, rows...), NextCursor: next}, nil
}

// todoCursor returns the cursor sort name of sort, and pointers to the fields of
// key that its cursor holds, in order. Decode fills them, and Encode reads them.
func todoCursor(sort model.TodoSort, key *model.TodoKey) (string, []any) {
	switch sort {
	case model.TodoSortDueDate:
		return model.SortTodosDueDate, []any{&key.DueDate, &key.ID}
	case model.TodoSortCreatedAt:
		return model.SortTodosCreatedAt, []any{&key.CreatedAt, &key.ID}
	}
	return model.SortTodosPosition, []any{&key.Status, &key.Position, &key.ID}
}

// CreateTodo implements model.TodoService.
func (s *TodoService) CreateTodo(ctx context.Context, userID, projectID string, in model.NewTodo) (model.Todo, error) {
	id, err := newID()
	if err != nil {
		return model.Todo{}, apperr.Internal(err)
	}
	now := s.time()
	t, err := s.store.CreateTodo(ctx, model.Todo{
		ID:          id,
		ProjectID:   projectID,
		Title:       in.Title,
		Description: in.Description,
		Status:      in.Status,
		Priority:    in.Priority,
		DueDate:     in.DueDate,
		AssigneeID:  in.AssigneeID,
		CreatorID:   userID,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return model.Todo{}, storeError("create todo", projectNotFound, err)
	}
	return t, nil
}

// GetTodo implements model.TodoService.
func (s *TodoService) GetTodo(ctx context.Context, userID, todoID string) (model.Todo, error) {
	t, err := s.store.Todo(ctx, todoID, userID)
	if err != nil {
		return model.Todo{}, storeError("get todo", todoNotFound, err)
	}
	return t, nil
}

// UpdateTodo implements model.TodoService.
func (s *TodoService) UpdateTodo(ctx context.Context, userID, todoID string, patch model.TodoPatch) (model.Todo, error) {
	t, err := s.store.UpdateTodo(ctx, todoID, userID, patch, s.time())
	if err != nil {
		return model.Todo{}, storeError("update todo", todoNotFound, err)
	}
	return t, nil
}

// MoveTodo implements model.TodoService.
func (s *TodoService) MoveTodo(ctx context.Context, userID, todoID string, move model.TodoMove) (model.Todo, error) {
	t, err := s.store.MoveTodo(ctx, todoID, userID, move, s.time())
	if err != nil {
		return model.Todo{}, storeError("move todo", todoNotFound, err)
	}
	return t, nil
}

// DeleteTodo implements model.TodoService.
func (s *TodoService) DeleteTodo(ctx context.Context, userID, todoID string) error {
	if err := s.store.TrashTodo(ctx, todoID, userID, s.time()); err != nil {
		return storeError("trash todo", todoNotFound, err)
	}
	return nil
}

// time is now as the Store keeps it.
func (s *TodoService) time() time.Time { return model.TruncateTime(s.now()) }
