package httptransport

import (
	"context"
	"net/http"

	kithttp "github.com/go-kit/kit/transport/http"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

func encodeSubtask(status int) kithttp.EncodeResponseFunc {
	return func(_ context.Context, w http.ResponseWriter, response any) error {
		r, err := responseAs[endpoint.SubtaskResponse](response)
		if err != nil {
			return err
		}
		httpx.WriteJSON(w, status, subtaskBody(r.Subtask))
		return nil
	}
}

func encodeSubtaskPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.SubtaskPageResponse](response)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, todoapi.SubtaskPage{
		Items: items(r.Page.Items, subtaskBody), NextCursor: r.Page.NextCursor,
	})
	return nil
}
