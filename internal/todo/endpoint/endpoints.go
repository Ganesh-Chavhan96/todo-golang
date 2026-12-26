package endpoint

// Endpoints are all the endpoints of the todo REST API.
type Endpoints struct {
	Projects ProjectEndpoints
	Todos    TodoEndpoints
	Subtasks SubtaskEndpoints
	Trash    TrashEndpoints
	Activity ActivityEndpoints
}
