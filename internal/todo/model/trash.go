package model

import (
	"context"
	"time"
)

// TrashedTodo is a todo in the trash of a live project.
type TrashedTodo struct {
	Todo
	DeletedAt time.Time
	DeletedBy string
}

// TrashedProject is a project in the trash as one member sees it. Its
// DeletedAt and DeletedBy aren't nil.
type TrashedProject struct {
	ProjectView
}

// TrashKey is the position of an item in a trash list, which is ordered by
// (deletion time, ID) descending. The next page holds rows below it.
type TrashKey struct {
	DeletedAt time.Time
	ID        string
}

// SortTrash is the sort name of the trash cursors.
const SortTrash = "deleted_at_desc"

// The endpoint names in the cursor filters of the trash lists. ParentID is the
// project ID for the todos, and the caller's user ID for the projects.
const (
	EndpointTrashedTodos    = "trashed_todos"
	EndpointTrashedProjects = "trashed_projects"
)

// TrashStore reads and empties the trash, and writes the events of that. It
// follows the rules of TodoStore.
//
// The writes check, in order: the actor is a member of the project of the item,
// else ErrNotFound (also if the item doesn't exist); the actor is the owner,
// else ErrForbidden; then the state listed on the method.
type TrashStore interface {
	// ListTrashedTodos returns the todos of the project that are in the trash.
	// It checks neither the project nor the caller.
	ListTrashedTodos(ctx context.Context, projectID string, after *TrashKey, limit int) ([]TrashedTodo, error)
	// ListTrashedProjects returns the trashed projects in which userID is a
	// member, with that user's Role and the Shared flag.
	ListTrashedProjects(ctx context.Context, userID string, after *TrashKey, limit int) ([]TrashedProject, error)
	// RestoreTodo takes the todo out of the trash, puts it at the end of its
	// status column, sets updated_at = now, leaves the version and returns it.
	// It emits TodoRestored.
	//
	// State: the todo is in the trash, else ErrNotFound; its project is live,
	// else ConflictError ReasonProjectTrashed.
	RestoreTodo(ctx context.Context, todoID, actorID string, now time.Time) (Todo, error)
	// PurgeTodo deletes the todo and its subtasks for good. Its activity rows
	// stay. It emits TodoPurged with actorID and the reason
	// events.PurgeReasonManual.
	//
	// State: the todo is in the trash and its project is live, else
	// ErrNotFound.
	PurgeTodo(ctx context.Context, todoID, actorID string, now time.Time) error
	// RestoreProject takes the project out of the trash, with the todos that
	// were trashed with it, and returns it. Positions, versions and update
	// times don't change, and cancelled invitations stay cancelled. It emits
	// ProjectRestored.
	//
	// State: the project is in the trash, else ErrNotFound.
	RestoreProject(ctx context.Context, projectID, actorID string, now time.Time) (ProjectView, error)
	// PurgeProject deletes the project, everything in it and its activity rows
	// for good. It emits no event.
	//
	// State: the project is in the trash, else ErrNotFound.
	PurgeProject(ctx context.Context, projectID, actorID string, now time.Time) error
}

// TrashService is the business logic of the trash, with one method for each
// REST operation. It follows the rules of TodoService, and only the owner may
// restore or purge.
type TrashService interface {
	// ListTrashedTodos is for any member. It decodes the cursor, checks access
	// with ProjectReader.Project and calls TrashStore.ListTrashedTodos.
	ListTrashedTodos(ctx context.Context, userID, projectID string, page PageRequest) (Page[TrashedTodo], error)
	// RestoreTodo restores a todo. Store: RestoreTodo.
	RestoreTodo(ctx context.Context, userID, todoID string) (Todo, error)
	// PurgeTodo permanently deletes a trashed todo. Store: PurgeTodo.
	PurgeTodo(ctx context.Context, userID, todoID string) error
	// ListTrashedProjects lists the caller's trashed projects. Store:
	// ListTrashedProjects.
	ListTrashedProjects(ctx context.Context, userID string, page PageRequest) (Page[TrashedProject], error)
	// RestoreProject restores a project. Store: RestoreProject.
	RestoreProject(ctx context.Context, userID, projectID string) (ProjectView, error)
	// PurgeProject permanently deletes a trashed project. Store: PurgeProject.
	PurgeProject(ctx context.Context, userID, projectID string) error
}
