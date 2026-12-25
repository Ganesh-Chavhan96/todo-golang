package httptransport

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	todoTestID  = "01932a6b-7c00-7000-8000-0000000000b1"
	otherTodoID = "01932a6b-7c00-7000-8000-0000000000b2"

	todoPath  = "/api/v1/todos/" + todoTestID
	todosPath = projectPath + "/todos"
)

// allowAll is a limiter for concurrent requests, and no token is revoked.
type allowAll struct{}

func (allowAll) Allow(context.Context, string, ratelimit.Rule) ratelimit.Result {
	return ratelimit.Result{Allowed: true}
}

func (allowAll) IsRevoked(context.Context, string) (bool, error) { return false, nil }

// todoHandler is a handler with the endpoints of svc, and a token of userID.
type todoHandler struct {
	handler http.Handler
	token   string
}

func newTodoHandler(t *testing.T, svc model.TodoService) todoHandler {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := authn.NewSigner(priv, authn.SignerOptions{TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(userID, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := authn.NewVerifier(pub, authn.VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(endpoint.Endpoints{Todos: endpoint.MakeTodoEndpoints(svc)}, Options{
		Verifier: verifier, Revocations: allowAll{}, APILimiter: allowAll{}, RPS: 1, Burst: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return todoHandler{handler: h, token: signed.Token}
}

func (h todoHandler) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+h.token)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, r)
	return w
}

// fakeTodoService records the last call.
type fakeTodoService struct {
	err  error
	args []any
}

var testTodo = model.Todo{
	ID: todoTestID, ProjectID: projectID, Title: "Learn", Status: model.TodoPending, Priority: model.PriorityMedium,
	CreatorID: userID, Position: 1024, Version: 1, CreatedAt: testTime, UpdatedAt: testTime,
}

func (s *fakeTodoService) record(args ...any) (model.Todo, error) {
	s.args = args
	return testTodo, s.err
}

func (s *fakeTodoService) ListTodos(_ context.Context, u, p string, f model.TodoFilter, r model.PageRequest) (model.Page[model.Todo], error) {
	_, err := s.record(u, p, f, r)
	return model.Page[model.Todo]{Items: []model.Todo{testTodo}, NextCursor: &testCursor}, err
}

func (s *fakeTodoService) CreateTodo(_ context.Context, u, p string, in model.NewTodo) (model.Todo, error) {
	return s.record(u, p, in)
}

func (s *fakeTodoService) GetTodo(_ context.Context, u, id string) (model.Todo, error) {
	return s.record(u, id)
}

func (s *fakeTodoService) UpdateTodo(_ context.Context, u, id string, p model.TodoPatch) (model.Todo, error) {
	return s.record(u, id, p)
}

func (s *fakeTodoService) MoveTodo(_ context.Context, u, id string, m model.TodoMove) (model.Todo, error) {
	return s.record(u, id, m)
}

func (s *fakeTodoService) DeleteTodo(_ context.Context, u, id string) error {
	_, err := s.record(u, id)
	return err
}

func TestTodoRoutes(t *testing.T) {
	var (
		due      = time.Date(2027, 1, 15, 17, 0, 0, 0, time.UTC)
		assignee = memberID
		before   = otherTodoID
		title    = "New"
		empty    = ""
		status   = model.TodoDone
		priority = model.PriorityHigh
		yes      = true
	)
	const todoFields = "assignee_id,created_at,creator_id,description,due_date,id,position,priority,project_id," +
		"status,subtask_progress,title,updated_at,version"
	for _, tt := range []struct {
		name, method, path, body string
		status                   int
		keys                     string
		args                     []any
	}{
		{
			"list", "GET", todosPath, "", 200, pageKeys,
			[]any{userID, projectID, model.TodoFilter{Sort: model.TodoSortPosition}, model.PageRequest{Limit: 25}},
		},
		{
			"list with every parameter", "GET",
			todosPath + "?status=done&assignee=" + memberID +
				"&priority=high&overdue=true&q=go&sort=due_date&cursor=abc&limit=100",
			"", 200, pageKeys,
			[]any{userID, projectID, model.TodoFilter{
				Status: &status, AssigneeID: &assignee, Priority: &priority, Overdue: &yes, Query: "go",
				Sort: model.TodoSortDueDate,
			}, model.PageRequest{Cursor: "abc", Limit: 100}},
		},
		{
			"create with defaults", "POST", todosPath, `{"title":"  New "}`, 201, todoFields,
			[]any{userID, projectID, model.NewTodo{Title: title, Status: model.TodoPending, Priority: model.PriorityMedium}},
		},
		{
			"create with every field", "POST", todosPath,
			`{"title":"New","description":"","status":"done","priority":"high","due_date":"2027-01-15T17:00:00Z","assignee_id":"` +
				memberID + `"}`, 201, todoFields,
			[]any{userID, projectID, model.NewTodo{
				Title: title, Status: status, Priority: priority, DueDate: &due, AssigneeID: &assignee,
			}},
		},
		{
			"create with nulls", "POST", todosPath, `{"title":"New","due_date":null,"assignee_id":null}`, 201, todoFields,
			[]any{userID, projectID, model.NewTodo{Title: title, Status: model.TodoPending, Priority: model.PriorityMedium}},
		},
		{"get", "GET", todoPath, "", 200, todoFields, []any{userID, todoTestID}},
		{
			"update", "PATCH", todoPath, `{"version":3,"title":" New ","description":""}`, 200, todoFields,
			[]any{userID, todoTestID, model.TodoPatch{Version: 3, Title: &title, Description: &empty}},
		},
		{
			"update to null", "PATCH", todoPath, `{"version":1,"due_date":null,"assignee_id":null}`, 200, todoFields,
			[]any{userID, todoTestID, model.TodoPatch{
				Version:    1,
				DueDate:    model.Nullable[time.Time]{Set: true, Null: true},
				AssigneeID: model.Nullable[string]{Set: true, Null: true},
			}},
		},
		{"delete", "DELETE", todoPath, "", 204, "", []any{userID, todoTestID}},
		{
			"move", "POST", todoPath + "/move", `{"status":"done","before_id":"` + otherTodoID + `"}`, 200, todoFields,
			[]any{userID, todoTestID, model.TodoMove{Status: status, BeforeID: &before}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeTodoService{}
			w := newTodoHandler(t, svc).do(tt.method, tt.path, tt.body)
			if w.Code != tt.status {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if !reflect.DeepEqual(svc.args, tt.args) {
				t.Errorf("args\n got %+v\nwant %+v", svc.args, tt.args)
			}
			if tt.keys != "" {
				if got := keys(decodeObject(t, w)); got != tt.keys {
					t.Errorf("keys %s, want %s", got, tt.keys)
				}
			}
		})
	}
}

func TestTodoRequestsRefused(t *testing.T) {
	long := strings.Repeat("x", 5001)
	for _, tt := range []struct {
		method, path, body string
		fields             string // of the details, in order
	}{
		{
			"GET", todosPath + "?status=&assignee=x&priority=top&overdue=1&q=&sort=title&limit=101", "",
			"status,assignee,priority,overdue,q,sort,limit",
		},
		{"GET", todosPath + "?q=" + long[:101], "", "q"},
		{"GET", "/api/v1/projects/x/todos", "", "id"},
		{"GET", "/api/v1/todos/x", "", "tid"},
		{"DELETE", "/api/v1/todos/x", "", "tid"},
		{"POST", todosPath, `{}`, "title"},
		{
			"POST", todosPath, `{"title":" ","status":"","priority":"","due_date":"2027-01-15T17:00:00+05:30","assignee_id":"x"}`,
			"title,status,priority,due_date,assignee_id",
		},
		{"POST", todosPath, `{"title":"` + long[:201] + `","description":"` + long + `"}`, "title,description"},
		{"POST", todosPath, `{"title":"a","due_date":"soon","assignee_id":7}`, "due_date,assignee_id"},
		{"POST", todosPath, `{"title":null}`, "title"},
		{"POST", todosPath, `{"title":"a","position":1}`, "position"},
		{"PATCH", todoPath, `{"title":"a"}`, "version"},
		{"PATCH", todoPath, `{"version":0,"title":"a"}`, "version"},
		{"PATCH", todoPath, `{"version":1}`, "body"},
		{"PATCH", todoPath, `{"version":1,"title":null}`, "title"},
		{"PATCH", todoPath, `{"version":1,"status":"done"}`, "status"},
		{"POST", todoPath + "/move", `{}`, "status"},
		{"POST", todoPath + "/move", `{"status":"done","before_id":null}`, "before_id"},
		{
			"POST", todoPath + "/move", `{"status":"done","before_id":"` + otherTodoID + `","after_id":"` + otherTodoID + `"}`,
			"after_id",
		},
	} {
		svc := &fakeTodoService{}
		w := newTodoHandler(t, svc).do(tt.method, tt.path, tt.body)
		var body struct {
			Error struct {
				Code    string          `json:"code"`
				Details []apperr.Detail `json:"details"`
			} `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		fields := make([]string, len(body.Error.Details))
		for i, d := range body.Error.Details {
			fields[i] = d.Field
		}
		if got := strings.Join(fields, ","); w.Code != 400 || got != tt.fields || svc.args != nil {
			t.Errorf("%s %s %.80s: status %d, fields %q, want %q", tt.method, tt.path, tt.body, w.Code, got, tt.fields)
		}
	}
}

func TestTodoServiceErrors(t *testing.T) {
	svc := &fakeTodoService{err: apperr.Conflict("stale")}
	h := newTodoHandler(t, svc)
	for _, tt := range []struct{ method, path, body string }{
		{"GET", todosPath, ""},
		{"POST", todosPath, `{"title":"a"}`},
		{"GET", todoPath, ""},
		{"PATCH", todoPath, `{"version":1,"title":"a"}`},
		{"DELETE", todoPath, ""},
		{"POST", todoPath + "/move", `{"status":"done"}`},
	} {
		if w := h.do(tt.method, tt.path, tt.body); w.Code != http.StatusConflict {
			t.Errorf("%s %s: status %d", tt.method, tt.path, w.Code)
		}
		// Every operation needs a signed-in user.
		anonymous := todoHandler{handler: h.handler}
		if w := anonymous.do(tt.method, tt.path, tt.body); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token: status %d", tt.method, tt.path, w.Code)
		}
	}
}
