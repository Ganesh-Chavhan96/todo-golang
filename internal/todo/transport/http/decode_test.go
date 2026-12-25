package httptransport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func TestDecodeBodyNullable(t *testing.T) {
	// The shape of the body of PATCH /api/v1/todos/{tid}.
	type patch struct {
		Version    int64           `json:"version"`
		Title      *string         `json:"title"`
		DueDate    json.RawMessage `json:"due_date"`
		AssigneeID json.RawMessage `json:"assignee_id"`
	}
	null := model.Nullable[string]{Set: true, Null: true}
	for _, tt := range []struct {
		name, body    string
		due, assignee model.Nullable[string]
		fields        []string // of the validation error
	}{
		{name: "omitted", body: `{"version":1}`},
		{name: "nulls", body: `{"version":1,"due_date":null,"assignee_id":null}`, due: null, assignee: null},
		{
			name: "values", body: `{"due_date":"d","assignee_id":"a"}`,
			due:      model.Nullable[string]{Set: true, Value: "d"},
			assignee: model.Nullable[string]{Set: true, Value: "a"},
		},
		{name: "null elsewhere", body: `{"version":null,"title":null,"due_date":null}`, fields: []string{"title", "version"}},
		{name: "unknown field", body: `{"due_date":null,"status":null}`, fields: []string{"status"}},
		{name: "other case", body: `{"DUE_DATE":null}`, fields: []string{"DUE_DATE"}},
		{name: "wrong type", body: `{"due_date":1}`, fields: []string{"due_date"}},
		{name: "null body", body: `null`, fields: []string{"body"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			var got patch
			var err error
			withExchange(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				err = decodeBody(r.Context(), r, &got, "due_date", "assignee_id")
			})).ServeHTTP(httptest.NewRecorder(), r)

			if tt.fields == nil {
				if err != nil {
					t.Fatal(err)
				}
				var v validation
				dueDate := v.nullableString("due_date", got.DueDate)
				assignee := v.nullableString("assignee_id", got.AssigneeID)
				if err := v.err(); err != nil || dueDate != tt.due || assignee != tt.assignee {
					t.Errorf("due date = %+v, assignee = %+v, %v", dueDate, assignee, err)
				}
				return
			}
			if err == nil {
				var v validation
				v.nullableString("due_date", got.DueDate)
				err = v.err()
			}
			e := apperr.From(err)
			var fields []string
			for _, d := range e.Details {
				fields = append(fields, d.Field)
			}
			if e.Code != apperr.CodeValidationFailed || !slices.Equal(fields, tt.fields) {
				t.Errorf("error = %s %+v, want the fields %v", e.Code, e.Details, tt.fields)
			}
		})
	}
}
