package model

import (
	"context"
	"time"
)

// Subtask is a checklist item of a todo.
type Subtask struct {
	ID        string // UUIDv7
	TodoID    string
	Title     string // trimmed
	Done      bool
	Position  int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SubtaskPatch is a change to a subtask. A nil field doesn't change.
type SubtaskPatch struct {
	Title *string // trimmed
	Done  *bool
}

// SubtaskMove reorders a subtask. At most one of BeforeID and AfterID is set.
// With neither, the subtask goes to the end.
type SubtaskMove struct {
	BeforeID *string
	AfterID  *string
}

// SubtaskKey is the position of a subtask in the list of its todo, which is
// ordered by (Position, ID) ascending. The next page holds rows above it.
type SubtaskKey struct {
	Position int64
	ID       string
}

// SortSubtasks is the sort name of the subtask cursors, and EndpointSubtasks
// the endpoint name in their filter, whose ParentID is the todo ID.
const (
	SortSubtasks     = "subtask_position_asc"
	EndpointSubtasks = "subtasks"
)

// SubtaskStore persists subtasks and writes their events. It follows the rules
// of TodoStore.
//
// The todo of a write must be visible to the actor (see TodoStore), else the
// method returns ErrNotFound. No method changes the version or the UpdatedAt of
// the todo.
type SubtaskStore interface {
	// CheckTodoAccess returns ErrNotFound unless the todo is visible to userID.
	CheckTodoAccess(ctx context.Context, todoID, userID string) error
	// ListSubtasks returns the subtasks of the todo. It checks neither the todo
	// nor the caller.
	ListSubtasks(ctx context.Context, todoID string, after *SubtaskKey, limit int) ([]Subtask, error)
	// CreateSubtask inserts s at the end of the list of s.TodoID and returns it
	// as stored. The caller sets ID, TodoID, Title, CreatedAt and UpdatedAt,
	// and Done is false. It emits SubtaskAdded.
	CreateSubtask(ctx context.Context, s Subtask, actorID string) (Subtask, error)
	// UpdateSubtask applies patch, sets UpdatedAt = now and returns the
	// subtask. It emits SubtaskUpdated if patch.Title is set, then
	// SubtaskToggled if patch.Done is set.
	UpdateSubtask(ctx context.Context, subtaskID, actorID string, patch SubtaskPatch, now time.Time) (Subtask, error)
	// DeleteSubtask deletes the subtask for good and emits SubtaskDeleted.
	DeleteSubtask(ctx context.Context, subtaskID, actorID string, now time.Time) error
	// MoveSubtask places the subtask as move says, sets its UpdatedAt = now and
	// returns it. If there is no gap left, it renumbers the list in the same
	// transaction, which doesn't change the UpdatedAt of the others. It emits
	// SubtaskMoved.
	//
	// After the access check, BeforeID or AfterID is another subtask of the same
	// todo, else ReferenceError FieldBeforeID or FieldAfterID.
	MoveSubtask(ctx context.Context, subtaskID, actorID string, move SubtaskMove, now time.Time) (Subtask, error)
}

// SubtaskService is the business logic of subtasks, with one method for each
// REST operation. It follows the rules of TodoService.
type SubtaskService interface {
	// ListSubtasks decodes the cursor, calls SubtaskStore.CheckTodoAccess and
	// then SubtaskStore.ListSubtasks.
	ListSubtasks(ctx context.Context, userID, todoID string, page PageRequest) (Page[Subtask], error)
	// CreateSubtask adds a subtask with the trimmed title. Store: CreateSubtask.
	CreateSubtask(ctx context.Context, userID, todoID, title string) (Subtask, error)
	// UpdateSubtask edits or checks off the subtask. Store: UpdateSubtask.
	UpdateSubtask(ctx context.Context, userID, subtaskID string, patch SubtaskPatch) (Subtask, error)
	// DeleteSubtask deletes the subtask. Store: DeleteSubtask.
	DeleteSubtask(ctx context.Context, userID, subtaskID string) error
	// MoveSubtask reorders the subtask. Store: MoveSubtask.
	MoveSubtask(ctx context.Context, userID, subtaskID string, move SubtaskMove) (Subtask, error)
}
