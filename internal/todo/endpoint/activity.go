package endpoint

import (
	"context"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// ActivityEndpoints are the endpoints of the activity feed.
type ActivityEndpoints struct {
	ListActivity kitendpoint.Endpoint // ActivityPageResponse
}

// ListActivityRequest is the request of ListActivity. UserID is the caller.
type ListActivityRequest struct {
	UserID    string
	ProjectID string
	Page      model.PageRequest
}

// ActivityPageResponse is a page of the feed.
type ActivityPageResponse struct{ Page model.Page[model.Event] }

// MakeActivityEndpoints returns the endpoints of svc.
func MakeActivityEndpoints(svc model.ActivityService) ActivityEndpoints {
	return ActivityEndpoints{
		ListActivity: adapt(func(ctx context.Context, r ListActivityRequest) (any, error) {
			p, err := svc.ListActivity(ctx, r.UserID, r.ProjectID, r.Page)
			return respond(ActivityPageResponse{Page: p}, err)
		}),
	}
}
