package httptransport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

func encodeActivityPage(_ context.Context, w http.ResponseWriter, response any) error {
	r, err := responseAs[endpoint.ActivityPageResponse](response)
	if err != nil {
		return err
	}
	body := todoapi.ActivityPage{
		Items:      make([]todoapi.ActivityEvent, len(r.Page.Items)),
		NextCursor: r.Page.NextCursor,
	}
	for i, e := range r.Page.Items {
		var data map[string]any
		if err := json.Unmarshal(e.Data, &data); err != nil {
			return fmt.Errorf("data of event %s: %w", e.EventID, err)
		}
		body.Items[i] = todoapi.ActivityEvent{
			EventId:    e.EventID,
			Type:       todoapi.EventType(e.Type),
			Version:    todoapi.ActivityEventVersion(e.Version),
			ProjectId:  e.ProjectID,
			ActorId:    e.ActorID,
			OccurredAt: e.OccurredAt,
			Seq:        e.Seq,
			Data:       data,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, body)
	return nil
}
