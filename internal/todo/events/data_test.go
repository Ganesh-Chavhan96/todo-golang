package events

import (
	"encoding/json"
	"testing"
)

func TestDataFields(t *testing.T) {
	due := "2027-01-15T17:00:00.000000Z"
	for _, tt := range []struct {
		data any
		want string
	}{
		{ProjectRestoredData{Name: "n"}, `{"name":"n"}`},
		{
			TodoCreatedData{TodoID: "t", Title: "n", Status: "pending", Priority: "low"},
			`{"todo_id":"t","title":"n","status":"pending","priority":"low","due_date":null}`,
		},
		{
			TodoUpdatedData{TodoID: "t", Title: "n", Priority: "high", DueDate: &due},
			`{"todo_id":"t","title":"n","priority":"high","due_date":"2027-01-15T17:00:00.000000Z"}`,
		},
		{
			TodoMovedData{TodoID: "t", Title: "n", Status: "done", PreviousStatus: "pending"},
			`{"todo_id":"t","title":"n","status":"done","previous_status":"pending"}`,
		},
		{TodoTrashedData{TodoID: "t", Title: "n"}, `{"todo_id":"t","title":"n"}`},
		{TodoRestoredData{TodoID: "t", Title: "n", Status: "done"}, `{"todo_id":"t","title":"n","status":"done"}`},
		{
			TodoPurgedData{TodoID: "t", Title: "n", Reason: PurgeReasonManual},
			`{"todo_id":"t","title":"n","reason":"manual"}`,
		},
		{
			TodoPurgedData{TodoID: "t", Title: "n", Reason: PurgeReasonRetention},
			`{"todo_id":"t","title":"n","reason":"retention"}`,
		},
		{SubtaskAddedData{TodoID: "t", SubtaskID: "s", Title: "n"}, `{"todo_id":"t","subtask_id":"s","title":"n"}`},
		{SubtaskUpdatedData{TodoID: "t", SubtaskID: "s", Title: "n"}, `{"todo_id":"t","subtask_id":"s","title":"n"}`},
		{
			SubtaskToggledData{TodoID: "t", SubtaskID: "s", Title: "n"},
			`{"todo_id":"t","subtask_id":"s","title":"n","done":false}`,
		},
		{SubtaskMovedData{TodoID: "t", SubtaskID: "s", Title: "n"}, `{"todo_id":"t","subtask_id":"s","title":"n"}`},
		{SubtaskDeletedData{TodoID: "t", SubtaskID: "s", Title: "n"}, `{"todo_id":"t","subtask_id":"s","title":"n"}`},
	} {
		got, err := json.Marshal(tt.data)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tt.want {
			t.Errorf("%T = %s, want %s", tt.data, got, tt.want)
		}
	}
}
