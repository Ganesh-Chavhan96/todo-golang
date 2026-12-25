package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// The limits of the spec that only todos have.
const (
	maxTodoDescription = 5000
	maxSearch          = 100
)

func (v *validation) todoStatus(field string, value model.TodoStatus) {
	switch value {
	case model.TodoPending, model.TodoInProgress, model.TodoDone:
	default:
		v.add(field, "must be pending, in_progress or done")
	}
}

func (v *validation) priority(field string, value model.Priority) {
	if value.Level() == 0 {
		v.add(field, "must be low, medium or high")
	}
}

// dueDate reads a field that decodeBody accepts as null: an RFC 3339 time in
// UTC, written with Z.
func (v *validation) dueDate(field string, raw json.RawMessage) model.Nullable[time.Time] {
	s := v.nullableString(field, raw)
	if !s.Set || s.Null {
		return model.Nullable[time.Time]{Set: s.Set, Null: s.Null}
	}
	t, err := time.Parse(time.RFC3339, s.Value)
	if err != nil || !strings.HasSuffix(s.Value, "Z") {
		v.add(field, "must be a time in UTC, such as 2027-01-15T17:00:00Z")
		return model.Nullable[time.Time]{}
	}
	return model.Nullable[time.Time]{Set: true, Value: model.TruncateTime(t)}
}

// assigneeID reads a field that decodeBody accepts as null.
func (v *validation) assigneeID(field string, raw json.RawMessage) model.Nullable[string] {
	id := v.nullableString(field, raw)
	if id.Set && !id.Null {
		v.id(field, id.Value)
	}
	return id
}

// todoFilter reads the filter and sort parameters of the todo list. A parameter
// that is sent empty is invalid.
func (v *validation) todoFilter(q url.Values) model.TodoFilter {
	filter := model.TodoFilter{Sort: model.TodoSortPosition}
	if q.Has("status") {
		status := model.TodoStatus(q.Get("status"))
		v.todoStatus("status", status)
		filter.Status = &status
	}
	if q.Has("assignee") {
		id := q.Get("assignee")
		v.id("assignee", id)
		filter.AssigneeID = &id
	}
	if q.Has("priority") {
		priority := model.Priority(q.Get("priority"))
		v.priority("priority", priority)
		filter.Priority = &priority
	}
	if q.Has("overdue") {
		value := q.Get("overdue")
		if value != "true" && value != "false" {
			v.add("overdue", "must be true or false")
		}
		overdue := value == "true"
		filter.Overdue = &overdue
	}
	if q.Has("q") {
		filter.Query = q.Get("q")
		v.length("q", filter.Query, 1, maxSearch)
	}
	if q.Has("sort") {
		filter.Sort = model.TodoSort(q.Get("sort"))
		switch filter.Sort {
		case model.TodoSortPosition, model.TodoSortDueDate, model.TodoSortCreatedAt:
		default:
			v.add("sort", "must be position, due_date or created_at")
		}
	}
	return filter
}

func decodeListTodos(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	var v validation
	q := r.URL.Query()
	filter := v.todoFilter(q)
	page := v.page(q)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.ListTodosRequest{UserID: userID, ProjectID: r.PathValue("id"), Filter: filter, Page: page}, nil
}

// todoCreateBody is todoapi.TodoCreate with the nullable fields raw.
type todoCreateBody struct {
	Title       string          `json:"title"`
	Description *string         `json:"description"`
	Status      *string         `json:"status"`
	Priority    *string         `json:"priority"`
	DueDate     json.RawMessage `json:"due_date"`
	AssigneeID  json.RawMessage `json:"assignee_id"`
}

func decodeCreateTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "id")
	if err != nil {
		return nil, err
	}
	var body todoCreateBody
	if err := decodeBody(ctx, r, &body, "due_date", "assignee_id"); err != nil {
		return nil, err
	}
	in := model.NewTodo{
		Title:    strings.TrimSpace(body.Title),
		Status:   model.TodoPending,
		Priority: model.PriorityMedium,
	}
	var v validation
	v.title("title", in.Title)
	if body.Description != nil {
		in.Description = *body.Description
		v.length("description", in.Description, 0, maxTodoDescription)
	}
	if body.Status != nil {
		in.Status = model.TodoStatus(*body.Status)
		v.todoStatus("status", in.Status)
	}
	if body.Priority != nil {
		in.Priority = model.Priority(*body.Priority)
		v.priority("priority", in.Priority)
	}
	in.DueDate = v.dueDate("due_date", body.DueDate).Ptr()
	in.AssigneeID = v.assigneeID("assignee_id", body.AssigneeID).Ptr()
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.CreateTodoRequest{UserID: userID, ProjectID: r.PathValue("id"), Input: in}, nil
}

func decodeGetTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	return endpoint.GetTodoRequest{UserID: userID, TodoID: r.PathValue("tid")}, nil
}

// todoUpdateBody is todoapi.TodoUpdate with the nullable fields raw.
type todoUpdateBody struct {
	Version     *int64          `json:"version"`
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	Priority    *string         `json:"priority"`
	DueDate     json.RawMessage `json:"due_date"`
	AssigneeID  json.RawMessage `json:"assignee_id"`
}

func decodeUpdateTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	var body todoUpdateBody
	if err := decodeBody(ctx, r, &body, "due_date", "assignee_id"); err != nil {
		return nil, err
	}
	var (
		v     validation
		patch model.TodoPatch
	)
	switch {
	case body.Version == nil:
		v.add("version", "is required")
	case *body.Version < 1:
		v.add("version", "must be at least 1")
	default:
		patch.Version = *body.Version
	}
	if body.Title == nil && body.Description == nil && body.Priority == nil &&
		body.DueDate == nil && body.AssigneeID == nil {
		v.add("body", "must have at least one field besides version")
	}
	if body.Title != nil {
		title := strings.TrimSpace(*body.Title)
		v.title("title", title)
		patch.Title = &title
	}
	if body.Description != nil {
		v.length("description", *body.Description, 0, maxTodoDescription)
		patch.Description = body.Description
	}
	if body.Priority != nil {
		priority := model.Priority(*body.Priority)
		v.priority("priority", priority)
		patch.Priority = &priority
	}
	patch.DueDate = v.dueDate("due_date", body.DueDate)
	patch.AssigneeID = v.assigneeID("assignee_id", body.AssigneeID)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.UpdateTodoRequest{UserID: userID, TodoID: r.PathValue("tid"), Patch: patch}, nil
}

func decodeDeleteTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	return endpoint.DeleteTodoRequest{UserID: userID, TodoID: r.PathValue("tid")}, nil
}

// todoMoveBody is todoapi.TodoMove.
type todoMoveBody struct {
	Status   string  `json:"status"`
	BeforeID *string `json:"before_id"`
	AfterID  *string `json:"after_id"`
}

func decodeMoveTodo(ctx context.Context, r *http.Request) (any, error) {
	userID, err := caller(ctx, r, "tid")
	if err != nil {
		return nil, err
	}
	var body todoMoveBody
	if err := decodeBody(ctx, r, &body); err != nil {
		return nil, err
	}
	move := model.TodoMove{Status: model.TodoStatus(body.Status), BeforeID: body.BeforeID, AfterID: body.AfterID}
	var v validation
	v.todoStatus("status", move.Status)
	v.moveRefs(move.BeforeID, move.AfterID)
	if err := v.err(); err != nil {
		return nil, err
	}
	return endpoint.MoveTodoRequest{UserID: userID, TodoID: r.PathValue("tid"), Move: move}, nil
}
