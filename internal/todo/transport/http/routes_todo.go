package httptransport

import (
	"net/http"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
)

// registerTodoRoutes registers the routes of the todos.
func registerTodoRoutes(handle handleFunc, e endpoint.TodoEndpoints) {
	handle("GET /api/v1/projects/{id}/todos", e.ListTodos, decodeListTodos, encodeTodoPage)
	handle("POST /api/v1/projects/{id}/todos", e.CreateTodo, decodeCreateTodo, encodeTodo(http.StatusCreated))
	handle("GET /api/v1/todos/{tid}", e.GetTodo, decodeGetTodo, encodeTodo(http.StatusOK))
	handle("PATCH /api/v1/todos/{tid}", e.UpdateTodo, decodeUpdateTodo, encodeTodo(http.StatusOK))
	handle("DELETE /api/v1/todos/{tid}", e.DeleteTodo, decodeDeleteTodo, encodeNoContent)
	handle("POST /api/v1/todos/{tid}/move", e.MoveTodo, decodeMoveTodo, encodeTodo(http.StatusOK))
}
