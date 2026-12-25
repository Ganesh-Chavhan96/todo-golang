package httptransport

import (
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

// registerSubtaskRoutes registers the routes of the subtasks.
func registerSubtaskRoutes(handle handleFunc, e endpoint.SubtaskEndpoints) {
	handle("GET /api/v1/todos/{tid}/subtasks", e.ListSubtasks, decodeListSubtasks, encodeSubtaskPage)
	handle("POST /api/v1/todos/{tid}/subtasks",
		e.CreateSubtask, decodeCreateSubtask, encodeSubtask(http.StatusCreated))
	handle("PATCH /api/v1/subtasks/{sid}", e.UpdateSubtask, decodeUpdateSubtask, encodeSubtask(http.StatusOK))
	handle("DELETE /api/v1/subtasks/{sid}", e.DeleteSubtask, decodeDeleteSubtask, encodeNoContent)
	handle("POST /api/v1/subtasks/{sid}/move", e.MoveSubtask, decodeMoveSubtask, encodeSubtask(http.StatusOK))
}
