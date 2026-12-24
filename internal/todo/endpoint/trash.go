package endpoint

import (
	"context"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// TrashEndpoints are the endpoints of the trash. Each takes the request type of
// its name. The transport validates the requests.
type TrashEndpoints struct {
	ListTrashedTodos    kitendpoint.Endpoint // TrashedTodoPageResponse
	RestoreTodo         kitendpoint.Endpoint // TodoResponse
	PurgeTodo           kitendpoint.Endpoint // EmptyResponse
	ListTrashedProjects kitendpoint.Endpoint // TrashedProjectPageResponse
	RestoreProject      kitendpoint.Endpoint // ProjectResponse
	PurgeProject        kitendpoint.Endpoint // EmptyResponse
}

// The requests. UserID is the caller.
type (
	// ListTrashedTodosRequest is the request of ListTrashedTodos.
	ListTrashedTodosRequest struct {
		UserID    string
		ProjectID string
		Page      model.PageRequest
	}
	// RestoreTodoRequest is the request of RestoreTodo.
	RestoreTodoRequest struct{ UserID, TodoID string }
	// PurgeTodoRequest is the request of PurgeTodo.
	PurgeTodoRequest struct{ UserID, TodoID string }
	// ListTrashedProjectsRequest is the request of ListTrashedProjects.
	ListTrashedProjectsRequest struct {
		UserID string
		Page   model.PageRequest
	}
	// RestoreProjectRequest is the request of RestoreProject.
	RestoreProjectRequest struct{ UserID, ProjectID string }
	// PurgeProjectRequest is the request of PurgeProject.
	PurgeProjectRequest struct{ UserID, ProjectID string }
)

// The responses.
type (
	// TrashedTodoPageResponse is a page of trashed todos.
	TrashedTodoPageResponse struct{ Page model.Page[model.TrashedTodo] }
	// TrashedProjectPageResponse is a page of trashed projects.
	TrashedProjectPageResponse struct {
		Page model.Page[model.TrashedProject]
	}
)

// MakeTrashEndpoints returns the endpoints of svc.
func MakeTrashEndpoints(svc model.TrashService) TrashEndpoints {
	return TrashEndpoints{
		ListTrashedTodos: adapt(func(ctx context.Context, r ListTrashedTodosRequest) (any, error) {
			p, err := svc.ListTrashedTodos(ctx, r.UserID, r.ProjectID, r.Page)
			return respond(TrashedTodoPageResponse{Page: p}, err)
		}),
		RestoreTodo: adapt(func(ctx context.Context, r RestoreTodoRequest) (any, error) {
			t, err := svc.RestoreTodo(ctx, r.UserID, r.TodoID)
			return respond(TodoResponse{Todo: t}, err)
		}),
		PurgeTodo: adapt(func(ctx context.Context, r PurgeTodoRequest) (any, error) {
			return respond(EmptyResponse{}, svc.PurgeTodo(ctx, r.UserID, r.TodoID))
		}),
		ListTrashedProjects: adapt(func(ctx context.Context, r ListTrashedProjectsRequest) (any, error) {
			p, err := svc.ListTrashedProjects(ctx, r.UserID, r.Page)
			return respond(TrashedProjectPageResponse{Page: p}, err)
		}),
		RestoreProject: adapt(func(ctx context.Context, r RestoreProjectRequest) (any, error) {
			p, err := svc.RestoreProject(ctx, r.UserID, r.ProjectID)
			return respond(ProjectResponse{Project: p}, err)
		}),
		PurgeProject: adapt(func(ctx context.Context, r PurgeProjectRequest) (any, error) {
			return respond(EmptyResponse{}, svc.PurgeProject(ctx, r.UserID, r.ProjectID))
		}),
	}
}
