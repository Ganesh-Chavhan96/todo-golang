package httptransport

import (
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

// registerActivityRoutes registers the route of the activity feed.
func registerActivityRoutes(handle handleFunc, e endpoint.ActivityEndpoints) {
	handle("GET /api/v1/projects/{id}/activity", e.ListActivity, decodeListActivity, encodeActivityPage)
}
