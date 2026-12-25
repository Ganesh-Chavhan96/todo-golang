package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func sampleTodo() model.Todo {
	due, assignee := time.Date(2027, 1, 15, 17, 0, 0, 0, time.UTC), "assignee"
	return model.Todo{
		ID: "t", ProjectID: "p", Title: "Learn Go", Description: "basics", Status: model.TodoInProgress,
		Priority: model.PriorityHigh, DueDate: &due, AssigneeID: &assignee, CreatorID: "c",
		Position: 1024, Version: 3, Subtasks: model.SubtaskProgress{Done: 2, Total: 5},
		CreatedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 12, 24, 12, 0, 0, 123456000, time.UTC),
	}
}

const sampleTodoJSON = `{"id":"t","project_id":"p","title":"Learn Go","description":"basics",
	"status":"in_progress","priority":"high","due_date":"2027-01-15T17:00:00Z","assignee_id":"assignee",
	"creator_id":"c","position":1024,"version":3,"subtask_progress":{"done":2,"total":5},
	"created_at":"2026-12-23T12:00:00Z","updated_at":"2026-12-24T12:00:00.123456Z"}`

// wantJSON compares value with want, as JSON objects.
func wantJSON(t *testing.T, value []byte, want string) {
	t.Helper()
	var got, expected map[string]any
	if err := json.Unmarshal(value, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("body = %s, want %s", value, want)
	}
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTodoBody(t *testing.T) {
	wantJSON(t, marshal(t, todoBody(sampleTodo())), sampleTodoJSON)

	bare := sampleTodo()
	bare.DueDate, bare.AssigneeID, bare.Description = nil, nil, ""
	bare.Priority, bare.Status, bare.Subtasks = model.PriorityLow, model.TodoPending, model.SubtaskProgress{}
	wantJSON(t, marshal(t, todoBody(bare)), `{"id":"t","project_id":"p","title":"Learn Go","description":"",
		"status":"pending","priority":"low","due_date":null,"assignee_id":null,"creator_id":"c",
		"position":1024,"version":3,"subtask_progress":{"done":0,"total":0},
		"created_at":"2026-12-23T12:00:00Z","updated_at":"2026-12-24T12:00:00.123456Z"}`)

	medium := sampleTodo()
	medium.Priority = model.PriorityMedium
	if got := todoBody(medium).Priority; got != "medium" {
		t.Errorf("priority = %q", got)
	}
}

func TestTrashedTodoBody(t *testing.T) {
	trashed := model.TrashedTodo{
		Todo: sampleTodo(), DeletedAt: time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC), DeletedBy: "d",
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(sampleTodoJSON), &want); err != nil {
		t.Fatal(err)
	}
	want["deleted_at"], want["deleted_by"] = "2026-12-25T08:00:00Z", "d"
	wantJSON(t, marshal(t, trashedTodoBody(trashed)), string(marshal(t, want)))
}

func TestSubtaskBody(t *testing.T) {
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	wantJSON(t, marshal(t, subtaskBody(model.Subtask{
		ID: "s", TodoID: "t", Title: "Goroutines", Done: true, Position: 2048, CreatedAt: at, UpdatedAt: at,
	})), `{"id":"s","todo_id":"t","title":"Goroutines","done":true,"position":2048,
		"created_at":"2026-12-23T12:00:00Z","updated_at":"2026-12-23T12:00:00Z"}`)
}

func TestEncodeTodo(t *testing.T) {
	w := httptest.NewRecorder()
	err := encodeTodo(http.StatusCreated)(context.Background(), w, endpoint.TodoResponse{Todo: sampleTodo()})
	if err != nil || w.Code != http.StatusCreated {
		t.Fatalf("status = %d, %v", w.Code, err)
	}
	wantJSON(t, w.Body.Bytes(), sampleTodoJSON)

	if err := encodeTodo(http.StatusOK)(context.Background(), httptest.NewRecorder(), "other"); err == nil {
		t.Error("a response of another type was accepted")
	}
}
