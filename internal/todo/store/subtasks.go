package store

import (
	"context"
	"errors"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var _ model.SubtaskStore = (*Store)(nil)

// CheckTodoAccess implements model.SubtaskStore.
func (s *Store) CheckTodoAccess(context.Context, string, string) error {
	// TODO(S5-B)
	return errors.New("check todo access: not implemented")
}

// ListSubtasks implements model.SubtaskStore.
func (s *Store) ListSubtasks(context.Context, string, *model.SubtaskKey, int) ([]model.Subtask, error) {
	// TODO(S5-B)
	return nil, errors.New("list subtasks: not implemented")
}

// CreateSubtask implements model.SubtaskStore.
func (s *Store) CreateSubtask(context.Context, model.Subtask, string) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, errors.New("create subtask: not implemented")
}

// UpdateSubtask implements model.SubtaskStore.
func (s *Store) UpdateSubtask(context.Context, string, string, model.SubtaskPatch, time.Time) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, errors.New("update subtask: not implemented")
}

// DeleteSubtask implements model.SubtaskStore.
func (s *Store) DeleteSubtask(context.Context, string, string, time.Time) error {
	// TODO(S5-B)
	return errors.New("delete subtask: not implemented")
}

// MoveSubtask implements model.SubtaskStore.
func (s *Store) MoveSubtask(context.Context, string, string, model.SubtaskMove, time.Time) (model.Subtask, error) {
	// TODO(S5-B)
	return model.Subtask{}, errors.New("move subtask: not implemented")
}
