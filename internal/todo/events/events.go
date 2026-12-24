// Package events defines the events of the todo service and writes them to the
// outbox. docs/design/events.md describes them.
package events

import (
	"encoding/json"
	"time"
)

// Version is the version of the event envelope.
const Version = 1

// Type names what happened.
type Type string

// The event types. The data of each is the struct of its name with the suffix
// Data.
const (
	ProjectCreated  Type = "ProjectCreated"
	ProjectUpdated  Type = "ProjectUpdated"
	ProjectTrashed  Type = "ProjectTrashed"
	ProjectRestored Type = "ProjectRestored"

	MemberInvited   Type = "MemberInvited"
	InviteAccepted  Type = "InviteAccepted"
	InviteDeclined  Type = "InviteDeclined"
	InviteCancelled Type = "InviteCancelled"
	MemberRemoved   Type = "MemberRemoved"
	MemberLeft      Type = "MemberLeft"

	TodoCreated  Type = "TodoCreated"
	TodoUpdated  Type = "TodoUpdated"
	TodoMoved    Type = "TodoMoved"
	TodoAssigned Type = "TodoAssigned"
	TodoTrashed  Type = "TodoTrashed"
	TodoRestored Type = "TodoRestored"
	TodoPurged   Type = "TodoPurged"

	SubtaskAdded   Type = "SubtaskAdded"
	SubtaskUpdated Type = "SubtaskUpdated"
	SubtaskToggled Type = "SubtaskToggled"
	SubtaskMoved   Type = "SubtaskMoved"
	SubtaskDeleted Type = "SubtaskDeleted"
)

// Event is one change, to be written to the outbox.
type Event struct {
	ProjectID  string
	Type       Type
	ActorID    string
	OccurredAt time.Time // the now of the change
	Data       any       // the data struct of Type; it marshals to a JSON object
}

// Payload is the JSON in outbox.payload.
type Payload struct {
	ActorID    string          `json:"actor_id"`
	OccurredAt string          `json:"occurred_at"` // RFC 3339 in UTC, as sqlitex.FormatTime writes it
	Data       json.RawMessage `json:"data"`
}

// ProjectCreatedData is the data of ProjectCreated.
type ProjectCreatedData struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ProjectUpdatedData is the data of ProjectUpdated, with the values after the
// change.
type ProjectUpdatedData struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ProjectTrashedData is the data of ProjectTrashed.
type ProjectTrashedData struct {
	Name string `json:"name"`
}

// ProjectRestoredData is the data of ProjectRestored.
type ProjectRestoredData struct {
	Name string `json:"name"`
}

// MemberInvitedData is the data of MemberInvited.
type MemberInvitedData struct {
	InvitationID string `json:"invitation_id"`
	InviteeID    string `json:"invitee_id"`
	ExpiresAt    string `json:"expires_at"` // as sqlitex.FormatTime writes it
}

// InviteAcceptedData is the data of InviteAccepted.
type InviteAcceptedData struct {
	InvitationID string `json:"invitation_id"`
	InviteeID    string `json:"invitee_id"`
}

// InviteDeclinedData is the data of InviteDeclined.
type InviteDeclinedData struct {
	InvitationID string `json:"invitation_id"`
	InviteeID    string `json:"invitee_id"`
}

// InviteCancelledData is the data of InviteCancelled.
type InviteCancelledData struct {
	InvitationID string `json:"invitation_id"`
	InviteeID    string `json:"invitee_id"`
}

// MemberRemovedData is the data of MemberRemoved.
type MemberRemovedData struct {
	UserID string `json:"user_id"` // the removed member
}

// MemberLeftData is the data of MemberLeft.
type MemberLeftData struct {
	UserID string `json:"user_id"` // the member who left
}

// TodoAssignedData is the data of TodoAssigned. A nil ID marshals to null and
// means that nobody is assigned.
type TodoAssignedData struct {
	TodoID             string  `json:"todo_id"`
	Title              string  `json:"title"`
	AssigneeID         *string `json:"assignee_id"`
	PreviousAssigneeID *string `json:"previous_assignee_id"`
}

// TodoCreatedData is the data of TodoCreated. A nil pointer marshals to null.
type TodoCreatedData struct {
	TodoID   string  `json:"todo_id"`
	Title    string  `json:"title"`
	Status   string  `json:"status"`
	Priority string  `json:"priority"`
	DueDate  *string `json:"due_date"` // as sqlitex.FormatTime writes it
}

// TodoUpdatedData is the data of TodoUpdated, with the values after the change.
type TodoUpdatedData struct {
	TodoID   string  `json:"todo_id"`
	Title    string  `json:"title"`
	Priority string  `json:"priority"`
	DueDate  *string `json:"due_date"` // as sqlitex.FormatTime writes it
}

// TodoMovedData is the data of TodoMoved. The statuses are equal for a reorder
// within a column.
type TodoMovedData struct {
	TodoID         string `json:"todo_id"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	PreviousStatus string `json:"previous_status"`
}

// TodoTrashedData is the data of TodoTrashed.
type TodoTrashedData struct {
	TodoID string `json:"todo_id"`
	Title  string `json:"title"`
}

// TodoRestoredData is the data of TodoRestored.
type TodoRestoredData struct {
	TodoID string `json:"todo_id"`
	Title  string `json:"title"`
	Status string `json:"status"` // the column that it returned to
}

// The values of TodoPurgedData.Reason.
const (
	PurgeReasonManual    = "manual"    // the actor purged the todo
	PurgeReasonRetention = "retention" // the automatic purge; the actor is the todo's deleted_by
)

// TodoPurgedData is the data of TodoPurged.
type TodoPurgedData struct {
	TodoID string `json:"todo_id"`
	Title  string `json:"title"`
	Reason string `json:"reason"` // PurgeReasonManual or PurgeReasonRetention
}

// SubtaskAddedData is the data of SubtaskAdded.
type SubtaskAddedData struct {
	TodoID    string `json:"todo_id"`
	SubtaskID string `json:"subtask_id"`
	Title     string `json:"title"`
}

// SubtaskUpdatedData is the data of SubtaskUpdated, with the new title.
type SubtaskUpdatedData struct {
	TodoID    string `json:"todo_id"`
	SubtaskID string `json:"subtask_id"`
	Title     string `json:"title"`
}

// SubtaskToggledData is the data of SubtaskToggled, with the new state.
type SubtaskToggledData struct {
	TodoID    string `json:"todo_id"`
	SubtaskID string `json:"subtask_id"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
}

// SubtaskMovedData is the data of SubtaskMoved.
type SubtaskMovedData struct {
	TodoID    string `json:"todo_id"`
	SubtaskID string `json:"subtask_id"`
	Title     string `json:"title"`
}

// SubtaskDeletedData is the data of SubtaskDeleted.
type SubtaskDeletedData struct {
	TodoID    string `json:"todo_id"`
	SubtaskID string `json:"subtask_id"`
	Title     string `json:"title"`
}
