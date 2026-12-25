package service

import (
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func TestStoreErrorOfBoardErrors(t *testing.T) {
	for _, tt := range []struct {
		err     error
		code    apperr.Code
		message string
		field   string
	}{
		{
			model.ConflictError{Reason: model.ReasonStaleVersion},
			apperr.CodeConflict, "the todo has changed; read it again and retry", "",
		},
		{
			model.ConflictError{Reason: model.ReasonProjectTrashed},
			apperr.CodeConflict, "the project is in the trash; restore the project instead", "",
		},
		{model.ReferenceError{Field: model.FieldAssigneeID}, apperr.CodeValidationFailed, "invalid request", "assignee_id"},
		{model.ReferenceError{Field: model.FieldBeforeID}, apperr.CodeValidationFailed, "invalid request", "before_id"},
		{model.ReferenceError{Field: model.FieldAfterID}, apperr.CodeValidationFailed, "invalid request", "after_id"},
		{model.ReferenceError{Field: "other"}, apperr.CodeInternal, "", ""},
	} {
		got := storeError("op", todoNotFound, tt.err)
		if got.Code != tt.code || tt.message != "" && got.Message != tt.message {
			t.Errorf("%v: %s %q", tt.err, got.Code, got.Message)
		}
		if tt.field != "" && (len(got.Details) != 1 || got.Details[0].Field != tt.field || got.Details[0].Issue == "") {
			t.Errorf("%v: details = %+v", tt.err, got.Details)
		}
	}
	for _, message := range []string{todoNotFound, subtaskNotFound} {
		if got := storeError("op", message, model.ErrNotFound); got.Message != message {
			t.Errorf("message = %q, want %q", got.Message, message)
		}
	}
}

func TestNewBoardServices(t *testing.T) {
	// Only the presence of each dependency is checked.
	codec := &cursor.Codec{}
	var (
		todos    struct{ model.TodoStore }
		subtasks struct{ model.SubtaskStore }
		trash    struct{ model.TrashStore }
		projects struct{ model.ProjectReader }
	)
	full := []error{
		second(NewTodoService(TodoDeps{Store: todos, Projects: projects, Cursor: codec})),
		second(NewSubtaskService(SubtaskDeps{Store: subtasks, Cursor: codec})),
		second(NewTrashService(TrashDeps{Store: trash, Projects: projects, Cursor: codec})),
	}
	for i, err := range full {
		if err != nil {
			t.Errorf("service %d: %v", i, err)
		}
	}
	for name, err := range map[string]error{
		"todo store":     second(NewTodoService(TodoDeps{Projects: projects, Cursor: codec})),
		"todo projects":  second(NewTodoService(TodoDeps{Store: todos, Cursor: codec})),
		"todo cursor":    second(NewTodoService(TodoDeps{Store: todos, Projects: projects})),
		"subtask store":  second(NewSubtaskService(SubtaskDeps{Cursor: codec})),
		"subtask cursor": second(NewSubtaskService(SubtaskDeps{Store: subtasks})),
		"trash store":    second(NewTrashService(TrashDeps{Projects: projects, Cursor: codec})),
		"trash projects": second(NewTrashService(TrashDeps{Store: trash, Cursor: codec})),
		"trash cursor":   second(NewTrashService(TrashDeps{Store: trash, Projects: projects})),
	} {
		if err == nil {
			t.Errorf("no error without the %s", name)
		}
	}
}

func second[T any](_ T, err error) error { return err }
