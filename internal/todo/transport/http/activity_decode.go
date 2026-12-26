package httptransport

import (
	"context"
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

func decodeListActivity(ctx context.Context, r *http.Request) (any, error) {
	userID, page, err := list(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	return endpoint.ListActivityRequest{UserID: userID, ProjectID: r.PathValue("id"), Page: page}, nil
}
