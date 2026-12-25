package httptransport

import (
	"context"
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

func decodeListTrashedTodos(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.ListTrashedTodosRequest{UserID: userID, ProjectID: r.PathValue("id"), Page: page}, nil
}

func decodeRestoreTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	return endpoint.RestoreTodoRequest{UserID: userID, TodoID: r.PathValue("tid")}, nil
}

func decodePurgeTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	return endpoint.PurgeTodoRequest{UserID: userID, TodoID: r.PathValue("tid")}, nil
}

func decodeListTrashedProjects(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r)
	if err != nil {
		return nil, err
	}
	return endpoint.ListTrashedProjectsRequest{UserID: userID, Page: page}, nil
}

func decodeRestoreProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.RestoreProjectRequest{UserID: userID, ProjectID: r.PathValue("id")}, nil
}

func decodePurgeProject(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.PurgeProjectRequest{UserID: userID, ProjectID: r.PathValue("id")}, nil
}
