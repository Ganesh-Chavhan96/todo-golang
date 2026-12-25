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
func (s *SubtaskService) ListSubtasks(context.Context, string, string, model.PageRequest) (model.Page[model.Subtask], error) {
	// TODO(S5-B)
	return model.Page[model.Subtask]{}, apperr.Internal(errors.New("list subtasks: not implemented"))
}

// CreateSubtask implements model.SubtaskService.
func (s *SubtaskService) CreateSubtask(context.Context, string, string, string) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, apperr.Internal(errors.New("create subtask: not implemented"))
}

// UpdateSubtask implements model.SubtaskService.
func (s *SubtaskService) UpdateSubtask(context.Context, string, string, model.SubtaskPatch) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, apperr.Internal(errors.New("update subtask: not implemented"))
}

// DeleteSubtask implements model.SubtaskService.
func (s *SubtaskService) DeleteSubtask(context.Context, string, string) error {
	// TODO(S5-B)
	return apperr.Internal(errors.New("delete subtask: not implemented"))
}

// MoveSubtask implements model.SubtaskService.
func (s *SubtaskService) MoveSubtask(context.Context, string, string, model.SubtaskMove) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, apperr.Internal(errors.New("move subtask: not implemented"))
}
