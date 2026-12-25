package service

import (
	"context"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// boardCall records the calls of the subtask and trash fakes.
type boardCall struct {
	err  map[string]error // by method name
	name string           // of the last call
	args []any            // of the last call
}

func (c *boardCall) record(name string, args ...any) error {
	c.name, c.args = name, args
	return c.err[name]
}

type fakeSubtaskStore struct {
	*boardCall
	rows []model.Subtask
}

func (f fakeSubtaskStore) CheckTodoAccess(_ context.Context, todoID, userID string) error {
	return f.record("CheckTodoAccess", todoID, userID)
}

func (f fakeSubtaskStore) ListSubtasks(_ context.Context, todoID string, after *model.SubtaskKey, limit int) ([]model.Subtask, error) {
	err := f.record("ListSubtasks", todoID, after, limit)
	return page(f.rows, limit, after == nil, func(s model.Subtask) bool { return s.ID == after.ID }), err
}

func (f fakeSubtaskStore) CreateSubtask(_ context.Context, s model.Subtask, actorID string) (model.Subtask, error) {
	return s, f.record("CreateSubtask", s, actorID)
}

func (f fakeSubtaskStore) UpdateSubtask(_ context.Context, id, actorID string, patch model.SubtaskPatch, now time.Time) (model.Subtask, error) {
	return model.Subtask{ID: id}, f.record("UpdateSubtask", id, actorID, patch, now)
}

func (f fakeSubtaskStore) DeleteSubtask(_ context.Context, id, actorID string, now time.Time) error {
	return f.record("DeleteSubtask", id, actorID, now)
}

func (f fakeSubtaskStore) MoveSubtask(_ context.Context, id, actorID string, move model.SubtaskMove, now time.Time) (model.Subtask, error) {
	return model.Subtask{ID: id}, f.record("MoveSubtask", id, actorID, move, now)
}

// fakeTrashStore is also the ProjectReader.
type fakeTrashStore struct {
	*boardCall
	todos    []model.TrashedTodo
	projects []model.TrashedProject
}

func (f fakeTrashStore) Project(_ context.Context, projectID, userID string) (model.ProjectView, error) {
	return model.ProjectView{}, f.record("Project", projectID, userID)
}

func (f fakeTrashStore) ListTrashedTodos(_ context.Context, projectID string, after *model.TrashKey, limit int) ([]model.TrashedTodo, error) {
	err := f.record("ListTrashedTodos", projectID, after, limit)
	return page(f.todos, limit, after == nil, func(t model.TrashedTodo) bool { return t.ID == after.ID }), err
}

func (f fakeTrashStore) ListTrashedProjects(_ context.Context, userID string, after *model.TrashKey, limit int) ([]model.TrashedProject, error) {
	err := f.record("ListTrashedProjects", userID, after, limit)
	return page(f.projects, limit, after == nil, func(p model.TrashedProject) bool { return p.ID == after.ID }), err
}

func (f fakeTrashStore) RestoreTodo(_ context.Context, id, actorID string, now time.Time) (model.Todo, error) {
	return model.Todo{ID: id}, f.record("RestoreTodo", id, actorID, now)
}

func (f fakeTrashStore) PurgeTodo(_ context.Context, id, actorID string, now time.Time) error {
	return f.record("PurgeTodo", id, actorID, now)
}

func (f fakeTrashStore) RestoreProject(_ context.Context, id, actorID string, now time.Time) (model.ProjectView, error) {
	return model.ProjectView{Project: model.Project{ID: id}}, f.record("RestoreProject", id, actorID, now)
}

func (f fakeTrashStore) PurgeProject(_ context.Context, id, actorID string, now time.Time) error {
	return f.record("PurgeProject", id, actorID, now)
}
