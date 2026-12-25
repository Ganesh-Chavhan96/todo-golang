package httptransport

import (
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

// registerTrashRoutes registers the routes of the trash.
func registerTrashRoutes(handle handleFunc, e endpoint.TrashEndpoints) {
	handle("GET /api/v1/projects/{id}/trash", e.ListTrashedTodos, decodeListTrashedTodos, encodeTrashedTodoPage)
	handle("POST /api/v1/trash/todos/{tid}/restore", e.RestoreTodo, decodeRestoreTodo, encodeTodo(http.StatusOK))
	handle("DELETE /api/v1/trash/todos/{tid}", e.PurgeTodo, decodePurgeTodo, encodeNoContent)
	handle("GET /api/v1/trash/projects",
		e.ListTrashedProjects, decodeListTrashedProjects, encodeTrashedProjectPage)
	handle("POST /api/v1/trash/projects/{id}/restore",
		e.RestoreProject, decodeRestoreProject, encodeProject(http.StatusOK))
	handle("DELETE /api/v1/trash/projects/{id}", e.PurgeProject, decodePurgeProject, encodeNoContent)
}
