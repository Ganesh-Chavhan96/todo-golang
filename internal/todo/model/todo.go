package model

import (
	"context"
	"time"
)

// TodoStatus is the board column of a todo. The database stores it as is.
type TodoStatus string

// The statuses, in the order of the board columns.
const (
	TodoPending    TodoStatus = "pending"
	TodoInProgress TodoStatus = "in_progress"
	TodoDone       TodoStatus = "done"
)

// Priority is the priority of a todo. The database stores its Level.
type Priority string

// The priorities.
const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
)

// Level returns the stored number of p: 1 low, 2 medium, 3 high, and 0 for a
// value that isn't a priority.
func (p Priority) Level() int {
	switch p {
	case PriorityLow:
		return 1
	case PriorityMedium:
		return 2
	case PriorityHigh:
		return 3
	}
	return 0
}

// PriorityFromLevel is the inverse of Priority.Level. It returns false for an
// unknown level.
func PriorityFromLevel(level int) (Priority, bool) {
	for _, p := range []Priority{PriorityLow, PriorityMedium, PriorityHigh} {
		if p.Level() == level {
			return p, true
		}
	}
	return "", false
}

// SubtaskProgress counts the subtasks of a todo.
type SubtaskProgress struct {
	Done  int
	Total int
}

// Todo is a todo of a project.
type Todo struct {
	ID          string // UUIDv7
	ProjectID   string
	Title       string // trimmed
	Description string // "" if there is none
	Status      TodoStatus
	Priority    Priority
	DueDate     *time.Time // nil if there is none
	AssigneeID  *string    // nil if nobody is assigned
	CreatorID   string
	Position    int64 // in its status column
	Version     int64 // for optimistic concurrency, from 1
	Subtasks    SubtaskProgress
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewTodo is a TodoCreate request, with the defaults applied.
type NewTodo struct {
	Title       string // trimmed
	Description string // "" if it was omitted
	Status      TodoStatus
	Priority    Priority
	DueDate     *time.Time
	AssigneeID  *string
}

// TodoPatch is a change to a todo. A nil or unset field doesn't change.
type TodoPatch struct {
	Version     int64   // the version that the caller last read
	Title       *string // trimmed
	Description *string
	Priority    *Priority
	DueDate     Nullable[time.Time]
	AssigneeID  Nullable[string]
}

// TodoMove puts a todo in the Status column. At most one of BeforeID and
// AfterID is set. With neither, the todo goes to the end of the column.
type TodoMove struct {
	Status   TodoStatus
	BeforeID *string
	AfterID  *string
}

// TodoSort is the order of a todo list. All are ascending.
type TodoSort string

// The sort keys of the API.
const (
	// TodoSortPosition is the default. It orders by (status in board order,
	// position, ID), which within one column is (position, ID).
	TodoSortPosition TodoSort = "position"
	// TodoSortDueDate orders by (due date, ID), with the todos without a due
	// date last.
	TodoSortDueDate TodoSort = "due_date"
	// TodoSortCreatedAt orders by (created at, ID).
	TodoSortCreatedAt TodoSort = "created_at"
)

// TodoFilter selects and orders the todos of a list. The filters combine with
// AND, and a nil or empty one selects everything.
type TodoFilter struct {
	Status     *TodoStatus
	AssigneeID *string // a user who isn't a member selects nothing
	Priority   *Priority
	// Overdue selects the todos that are overdue (a due date before now and a
	// status other than done) if true, and all others if false.
	Overdue *bool
	// Query is matched anywhere in the title, ignoring the case of ASCII
	// letters. % and _ have no special meaning.
	Query string
	Sort  TodoSort // never empty; the transport applies the default
}

// TodoKey is the position of a todo in a list. The fields of the sort are set:
// Status and Position for TodoSortPosition, DueDate (nil for none) for
// TodoSortDueDate and CreatedAt for TodoSortCreatedAt, each with ID. The next
// page holds rows above it.
type TodoKey struct {
	Status    TodoStatus
	Position  int64
	DueDate   *time.Time
	CreatedAt time.Time
	ID        string
}

// TodoCursorFilter is the filter of the cursors of a todo list, so that a
// cursor isn't accepted with another filter. ParentID is the project ID.
type TodoCursorFilter struct {
	CursorFilter
	Status     *TodoStatus `json:"status,omitempty"`
	AssigneeID *string     `json:"assignee,omitempty"`
	Priority   *Priority   `json:"priority,omitempty"`
	Overdue    *bool       `json:"overdue,omitempty"`
	Query      string      `json:"q,omitempty"`
}

// The sort names of the todo cursors.
const (
	SortTodosPosition  = "todo_position_asc"
	SortTodosDueDate   = "todo_due_date_asc"
	SortTodosCreatedAt = "todo_created_at_asc"
)

// EndpointTodos is the endpoint name in the cursor filter of a todo list.
const EndpointTodos = "todos"

// ProjectReader checks access to a project. A Store implements it.
type ProjectReader interface {
	// Project is Store.Project.
	Project(ctx context.Context, projectID, userID string) (ProjectView, error)
}

// TodoStore persists todos and writes their events. It follows the rules of
// Store for transactions, time, lists and errors, and also returns a
// ReferenceError for a user or todo that the request names and can't be used.
//
// A todo is "visible" to a user if it isn't in the trash and its project is
// live and visible to that user. Every returned Todo has its subtask progress.
type TodoStore interface {
	// ListTodos returns the todos of the project that aren't in the trash and
	// match filter, in the order of filter.Sort. now decides which are overdue.
	// It checks neither the project nor the caller.
	ListTodos(ctx context.Context, projectID string, filter TodoFilter, now time.Time, after *TodoKey, limit int) ([]Todo, error)
	// Todo returns the todo, or ErrNotFound unless it is visible to userID.
	Todo(ctx context.Context, todoID, userID string) (Todo, error)
	// CreateTodo inserts t at the end of its status column, with version 1, and
	// returns it as stored. The actor is t.CreatorID. The caller sets ID,
	// ProjectID, Title, Description, Status, Priority, DueDate, AssigneeID,
	// CreatorID, CreatedAt and UpdatedAt.
	//
	// Checks, in order: the project is live and visible to the actor, else
	// ErrNotFound; the assignee is a member, else ReferenceError
	// FieldAssigneeID. It emits TodoCreated, then TodoAssigned if there is an
	// assignee.
	CreateTodo(ctx context.Context, t Todo) (Todo, error)
	// UpdateTodo applies patch, raises the version by 1, sets UpdatedAt = now
	// even if no value differs, and returns the todo.
	//
	// Checks, in order: the todo is visible to actorID, else ErrNotFound; its
	// version is patch.Version, else ConflictError ReasonStaleVersion; a new
	// assignee is a member, else ReferenceError FieldAssigneeID. It emits
	// TodoUpdated, then TodoAssigned if the assignee changed, also to nobody.
	UpdateTodo(ctx context.Context, todoID, actorID string, patch TodoPatch, now time.Time) (Todo, error)
	// MoveTodo places the todo as move says, raises its version by 1, sets
	// UpdatedAt = now and returns it. If there is no gap left between the
	// neighbors, it renumbers the column in the same transaction, which changes
	// neither the version nor the UpdatedAt of the others. Trashed todos are
	// not part of a column.
	//
	// Checks, in order: the todo is visible to actorID, else ErrNotFound;
	// BeforeID or AfterID is another todo of the same project in the target
	// column and not in the trash, else ReferenceError FieldBeforeID or
	// FieldAfterID. It emits TodoMoved.
	MoveTodo(ctx context.Context, todoID, actorID string, move TodoMove, now time.Time) (Todo, error)
	// TrashTodo moves the todo to the trash: it sets deleted_at = now,
	// deleted_by = actorID and updated_at = now, and leaves the version. It
	// emits TodoTrashed.
	//
	// Check: the todo is visible to actorID, else ErrNotFound.
	TrashTodo(ctx context.Context, todoID, actorID string, now time.Time) error
}

// TodoService is the business logic of todos, with one method for each REST
// operation. It follows the rules of Service for input, check order, time,
// cursors and errors. Any member of the project may call every method, and
// anyone else gets not_found.
type TodoService interface {
	// ListTodos decodes the cursor, checks access with ProjectReader.Project
	// and calls TodoStore.ListTodos.
	ListTodos(ctx context.Context, userID, projectID string, filter TodoFilter, page PageRequest) (Page[Todo], error)
	// CreateTodo creates a todo. Store: CreateTodo.
	CreateTodo(ctx context.Context, userID, projectID string, in NewTodo) (Todo, error)
	// GetTodo returns the todo. Store: Todo.
	GetTodo(ctx context.Context, userID, todoID string) (Todo, error)
	// UpdateTodo edits the todo. Store: UpdateTodo.
	UpdateTodo(ctx context.Context, userID, todoID string, patch TodoPatch) (Todo, error)
	// MoveTodo moves or reorders the todo. Store: MoveTodo.
	MoveTodo(ctx context.Context, userID, todoID string, move TodoMove) (Todo, error)
	// DeleteTodo moves the todo to the trash. Store: TrashTodo.
	DeleteTodo(ctx context.Context, userID, todoID string) error
}
