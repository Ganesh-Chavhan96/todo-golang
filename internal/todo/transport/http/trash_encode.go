package httptransport

import (
	"context"
	"net/http"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// trashedProjectBody is projectBody with the deletion, which a trashed project
// always has.
func trashedProjectBody(t model.TrashedProject) todoapi.TrashedProject {
	b := projectBody(t.ProjectView)
	body := todoapi.TrashedProject{
		Id:          b.Id,
		OwnerId:     b.OwnerId,
		Name:        b.Name,
		Description: b.Description,
		Role:        b.Role,
		Shared:      b.Shared,
		CreatedAt:   b.CreatedAt,
		UpdatedAt:   b.UpdatedAt,
	}
	if t.DeletedAt != nil && t.DeletedBy != nil {
		body.DeletedAt, body.DeletedBy = *t.DeletedAt, *t.DeletedBy
	}
	return body
}

func encodeTrashedTodoPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.TrashedTodoPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.TrashedTodoPage{
		Items: items(r.Page.Items, trashedTodoBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}

func encodeTrashedProjectPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.TrashedProjectPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.TrashedProjectPage{
		Items: items(r.Page.Items, trashedProjectBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}
