package service

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// SubtaskDeps is what a SubtaskService needs.
type SubtaskDeps struct {
	Store  model.SubtaskStore
	Cursor *cursor.Codec
	Now    func() time.Time // nil means time.Now
}

// SubtaskService implements model.SubtaskService, the business logic of subtasks. It is
// safe for concurrent use.
type SubtaskService struct {
	store  model.SubtaskStore
	cursor *cursor.Codec
	now    func() time.Time
}

var _ model.SubtaskService = (*SubtaskService)(nil)

// NewSubtaskService returns a SubtaskService.
func NewSubtaskService(d SubtaskDeps) (*SubtaskService, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new subtask service: no Store")
	case d.Cursor == nil:
		return nil, errors.New("new subtask service: no Cursor")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &SubtaskService{store: d.Store, cursor: d.Cursor, now: d.Now}, nil
}

// ListSubtasks implements model.SubtaskService.
func (s *SubtaskService) ListSubtasks(ctx context.Context, userID, todoID string, page model.PageRequest) (model.Page[model.Subtask], error) {
	var none model.Page[model.Subtask]
	filter := model.CursorFilter{Endpoint: model.EndpointSubtasks, ParentID: todoID}
	var after *model.SubtaskKey
	if page.Cursor != "" {
		after = &model.SubtaskKey{}
		if err := s.cursor.Decode(page.Cursor, model.SortSubtasks, filter, &after.Position, &after.ID); err != nil {
			return none, err
		}
	}
	if err := s.store.CheckTodoAccess(ctx, todoID, userID); err != nil {
		return none, storeError("check todo access", todoNotFound, err)
	}
	rows, err := s.store.ListSubtasks(ctx, todoID, after, page.Limit)
	if err != nil {
		return none, storeError("list subtasks", todoNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortSubtasks, filter, func(st model.Subtask) []any {
		return []any{st.Position, st.ID}
	})
	if err != nil {
		return none, err
	}
	return model.Page[model.Subtask]{Items: append([]model.Subtask{}, rows...), NextCursor: next}, nil
}

// CreateSubtask implements model.SubtaskService.
func (s *SubtaskService) CreateSubtask(ctx context.Context, userID, todoID, title string) (model.Subtask, error) {
	id, err := newID()
	if err != nil {
		return model.Subtask{}, apperr.Internal(err)
	}
	now := s.time()
	st, err := s.store.CreateSubtask(ctx,
		model.Subtask{ID: id, TodoID: todoID, Title: title, CreatedAt: now, UpdatedAt: now}, userID)
	if err != nil {
		return model.Subtask{}, storeError("create subtask", todoNotFound, err)
	}
	return st, nil
}

// UpdateSubtask implements model.SubtaskService.
func (s *SubtaskService) UpdateSubtask(ctx context.Context, userID, subtaskID string, patch model.SubtaskPatch) (model.Subtask, error) {
	st, err := s.store.UpdateSubtask(ctx, subtaskID, userID, patch, s.time())
	if err != nil {
		return model.Subtask{}, storeError("update subtask", subtaskNotFound, err)
	}
	return st, nil
}

// DeleteSubtask implements model.SubtaskService.
func (s *SubtaskService) DeleteSubtask(ctx context.Context, userID, subtaskID string) error {
	if err := s.store.DeleteSubtask(ctx, subtaskID, userID, s.time()); err != nil {
		return storeError("delete subtask", subtaskNotFound, err)
	}
	return nil
}

// MoveSubtask implements model.SubtaskService.
func (s *SubtaskService) MoveSubtask(ctx context.Context, userID, subtaskID string, move model.SubtaskMove) (model.Subtask, error) {
	st, err := s.store.MoveSubtask(ctx, subtaskID, userID, move, s.time())
	if err != nil {
		return model.Subtask{}, storeError("move subtask", subtaskNotFound, err)
	}
	return st, nil
}

// time is now as the store keeps it.
func (s *SubtaskService) time() time.Time { return model.TruncateTime(s.now()) }
