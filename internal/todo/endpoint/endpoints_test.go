package endpoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var errFake = errors.New("fake")

// The fakes return errFake from every method.
type fakeTodos struct{}

func (fakeTodos) ListTodos(context.Context, string, string, model.TodoFilter, model.PageRequest) (model.Page[model.Todo], error) {
	return model.Page[model.Todo]{}, errFake
}

func (fakeTodos) CreateTodo(context.Context, string, string, model.NewTodo) (model.Todo, error) {
	return model.Todo{}, errFake
}

func (fakeTodos) GetTodo(context.Context, string, string) (model.Todo, error) {
	return model.Todo{}, errFake
}

func (fakeTodos) UpdateTodo(context.Context, string, string, model.TodoPatch) (model.Todo, error) {
	return model.Todo{}, errFake
}

func (fakeTodos) MoveTodo(context.Context, string, string, model.TodoMove) (model.Todo, error) {
	return model.Todo{}, errFake
}

func (fakeTodos) DeleteTodo(context.Context, string, string) error { return errFake }

type fakeSubtasks struct{}

func (fakeSubtasks) ListSubtasks(context.Context, string, string, model.PageRequest) (model.Page[model.Subtask], error) {
	return model.Page[model.Subtask]{}, errFake
}

func (fakeSubtasks) CreateSubtask(context.Context, string, string, string) (model.Subtask, error) {
	return model.Subtask{}, errFake
}

func (fakeSubtasks) UpdateSubtask(context.Context, string, string, model.SubtaskPatch) (model.Subtask, error) {
	return model.Subtask{}, errFake
}

func (fakeSubtasks) DeleteSubtask(context.Context, string, string) error { return errFake }

func (fakeSubtasks) MoveSubtask(context.Context, string, string, model.SubtaskMove) (model.Subtask, error) {
	return model.Subtask{}, errFake
}

type fakeTrash struct{}

func (fakeTrash) ListTrashedTodos(context.Context, string, string, model.PageRequest) (model.Page[model.TrashedTodo], error) {
	return model.Page[model.TrashedTodo]{}, errFake
}

func (fakeTrash) RestoreTodo(context.Context, string, string) (model.Todo, error) {
	return model.Todo{}, errFake
}

func (fakeTrash) PurgeTodo(context.Context, string, string) error { return errFake }

func (fakeTrash) ListTrashedProjects(context.Context, string, model.PageRequest) (model.Page[model.TrashedProject], error) {
	return model.Page[model.TrashedProject]{}, errFake
}

func (fakeTrash) RestoreProject(context.Context, string, string) (model.ProjectView, error) {
	return model.ProjectView{}, errFake
}

func (fakeTrash) PurgeProject(context.Context, string, string) error { return errFake }

// TestBoardEndpoints checks that each endpoint takes its request and passes on
// the error of the service.
func TestBoardEndpoints(t *testing.T) {
	todos := MakeTodoEndpoints(fakeTodos{})
	subtasks := MakeSubtaskEndpoints(fakeSubtasks{})
	trash := MakeTrashEndpoints(fakeTrash{})
	for _, tt := range []struct {
		endpoint kitendpoint.Endpoint
		request  any
	}{
		{todos.ListTodos, ListTodosRequest{}},
		{todos.CreateTodo, CreateTodoRequest{}},
		{todos.GetTodo, GetTodoRequest{}},
		{todos.UpdateTodo, UpdateTodoRequest{}},
		{todos.MoveTodo, MoveTodoRequest{}},
		{todos.DeleteTodo, DeleteTodoRequest{}},
		{subtasks.ListSubtasks, ListSubtasksRequest{}},
		{subtasks.CreateSubtask, CreateSubtaskRequest{}},
		{subtasks.UpdateSubtask, UpdateSubtaskRequest{}},
		{subtasks.DeleteSubtask, DeleteSubtaskRequest{}},
		{subtasks.MoveSubtask, MoveSubtaskRequest{}},
		{trash.ListTrashedTodos, ListTrashedTodosRequest{}},
		{trash.RestoreTodo, RestoreTodoRequest{}},
		{trash.PurgeTodo, PurgeTodoRequest{}},
		{trash.ListTrashedProjects, ListTrashedProjectsRequest{}},
		{trash.RestoreProject, RestoreProjectRequest{}},
		{trash.PurgeProject, PurgeProjectRequest{}},
	} {
		name := reflect.TypeOf(tt.request).Name()
		if response, err := tt.endpoint(t.Context(), tt.request); !errors.Is(err, errFake) || response != nil {
			t.Errorf("%s: %v, %v", name, response, err)
		}
		if _, err := tt.endpoint(t.Context(), struct{}{}); err == nil || errors.Is(err, errFake) {
			t.Errorf("%s: another request type: %v", name, err)
		}
	}
}
