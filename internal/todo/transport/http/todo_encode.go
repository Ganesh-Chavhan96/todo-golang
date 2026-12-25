package httptransport

import (
	"context"
	"net/http"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

func encodeTodoPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.TodoPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.TodoPage{
		Items: items(r.Page.Items, todoBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}
