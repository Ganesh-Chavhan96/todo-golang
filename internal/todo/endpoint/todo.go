package endpoint

import (
	"context"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// TodoEndpoints are the endpoints of the todos. Each takes the request type of
// its name. The transport validates the requests.
type TodoEndpoints struct {
	ListTodos  kitendpoint.Endpoint // TodoPageResponse
	CreateTodo kitendpoint.Endpoint // TodoResponse
	GetTodo    kitendpoint.Endpoint // TodoResponse
	UpdateTodo kitendpoint.Endpoint // TodoResponse
	MoveTodo   kitendpoint.Endpoint // TodoResponse
	DeleteTodo kitendpoint.Endpoint // EmptyResponse
}

// The requests. UserID is the caller.
type (
	// ListTodosRequest is the request of ListTodos.
	ListTodosRequest struct {
		UserID    string
		ProjectID string
		Filter    model.TodoFilter
		Page      model.PageRequest
	}
	// CreateTodoRequest is the request of CreateTodo.
	CreateTodoRequest struct {
		UserID    string
		ProjectID string
		Input     model.NewTodo
	}
	// GetTodoRequest is the request of GetTodo.
	GetTodoRequest struct{ UserID, TodoID string }
	// UpdateTodoRequest is the request of UpdateTodo.
	UpdateTodoRequest struct {
		UserID string
		TodoID string
		Patch  model.TodoPatch
	}
	// MoveTodoRequest is the request of MoveTodo.
	MoveTodoRequest struct {
		UserID string
		TodoID string
		Move   model.TodoMove
	}
	// DeleteTodoRequest is the request of DeleteTodo.
	DeleteTodoRequest struct{ UserID, TodoID string }
)

// The responses.
type (
	// TodoResponse is one todo.
	TodoResponse struct{ Todo model.Todo }
	// TodoPageResponse is a page of todos.
	TodoPageResponse struct{ Page model.Page[model.Todo] }
)

// MakeTodoEndpoints returns the endpoints of svc.
func MakeTodoEndpoints(svc model.TodoService) TodoEndpoints {
	return TodoEndpoints{
		ListTodos: adapt(func(ctx context.Context, r ListTodosRequest) (any, error) {
			p, err := svc.ListTodos(ctx, r.UserID, r.ProjectID, r.Filter, r.Page)
			return respond(TodoPageResponse{Page: p}, err)
		}),
		CreateTodo: adapt(func(ctx context.Context, r CreateTodoRequest) (any, error) {
			t, err := svc.CreateTodo(ctx, r.UserID, r.ProjectID, r.Input)
			return respond(TodoResponse{Todo: t}, err)
		}),
		GetTodo: adapt(func(ctx context.Context, r GetTodoRequest) (any, error) {
			t, err := svc.GetTodo(ctx, r.UserID, r.TodoID)
			return respond(TodoResponse{Todo: t}, err)
		}),
		UpdateTodo: adapt(func(ctx context.Context, r UpdateTodoRequest) (any, error) {
			t, err := svc.UpdateTodo(ctx, r.UserID, r.TodoID, r.Patch)
			return respond(TodoResponse{Todo: t}, err)
		}),
		MoveTodo: adapt(func(ctx context.Context, r MoveTodoRequest) (any, error) {
			t, err := svc.MoveTodo(ctx, r.UserID, r.TodoID, r.Move)
			return respond(TodoResponse{Todo: t}, err)
		}),
		DeleteTodo: adapt(func(ctx context.Context, r DeleteTodoRequest) (any, error) {
			return respond(EmptyResponse{}, svc.DeleteTodo(ctx, r.UserID, r.TodoID))
		}),
	}
}
