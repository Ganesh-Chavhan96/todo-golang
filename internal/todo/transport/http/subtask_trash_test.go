package httptransport

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	sbTodoID    = "01932a6b-7c00-7000-8000-0000000000b1"
	sbSubtaskID = "01932a6b-7c00-7000-8000-0000000000c1"
	sbOtherID   = "01932a6b-7c00-7000-8000-0000000000c2"

	sbSubtasks = "/api/v1/todos/" + sbTodoID + "/subtasks"
	sbSubtask  = "/api/v1/subtasks/" + sbSubtaskID
)

// sbService is both the subtask and the trash service.
type sbService struct{ fakeService }

var (
	_ model.SubtaskService = (*sbService)(nil)
	_ model.TrashService   = (*sbService)(nil)

	sbItem = model.Subtask{ID: sbSubtaskID, TodoID: sbTodoID, Title: "Read", CreatedAt: testTime, UpdatedAt: testTime}
	sbDone = model.Todo{
		ID: sbTodoID, ProjectID: projectID, Title: "Learn", Status: model.TodoPending,
		Priority: model.PriorityMedium, CreatorID: userID, Version: 1, CreatedAt: testTime, UpdatedAt: testTime,
	}
)

func sbTrashedProject() model.TrashedProject {
	p := testProject
	by := userID
	p.DeletedAt, p.DeletedBy = &testTime, &by
	return model.TrashedProject{ProjectView: p}
}

func (s *sbService) ListSubtasks(_ context.Context, u, id string, p model.PageRequest) (model.Page[model.Subtask], error) {
	return page(&s.fakeService, sbItem), s.record(u, id, p)
}

func (s *sbService) CreateSubtask(_ context.Context, u, id, title string) (model.Subtask, error) {
	return sbItem, s.record(u, id, title)
}

func (s *sbService) UpdateSubtask(_ context.Context, u, id string, p model.SubtaskPatch) (model.Subtask, error) {
	return sbItem, s.record(u, id, p)
}

func (s *sbService) DeleteSubtask(_ context.Context, u, id string) error { return s.record(u, id) }

func (s *sbService) MoveSubtask(_ context.Context, u, id string, m model.SubtaskMove) (model.Subtask, error) {
	return sbItem, s.record(u, id, m)
}

func (s *sbService) ListTrashedTodos(_ context.Context, u, id string, p model.PageRequest) (model.Page[model.TrashedTodo], error) {
	return page(&s.fakeService, model.TrashedTodo{Todo: sbDone, DeletedAt: testTime, DeletedBy: userID}), s.record(u, id, p)
}

func (s *sbService) RestoreTodo(_ context.Context, u, id string) (model.Todo, error) {
	return sbDone, s.record(u, id)
}

func (s *sbService) PurgeTodo(_ context.Context, u, id string) error { return s.record(u, id) }

func (s *sbService) ListTrashedProjects(_ context.Context, u string, p model.PageRequest) (model.Page[model.TrashedProject], error) {
	return page(&s.fakeService, sbTrashedProject()), s.record(u, p)
}

func (s *sbService) RestoreProject(_ context.Context, u, id string) (model.ProjectView, error) {
	return testProject, s.record(u, id)
}

func (s *sbService) PurgeProject(_ context.Context, u, id string) error { return s.record(u, id) }

func newSbFixture(t *testing.T) (*fixture, *sbService) {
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
	svc := &sbService{}
	f := &fixture{token: signed.Token}
	f.handler, err = NewHandler(endpoint.Endpoints{
		Subtasks: endpoint.MakeSubtaskEndpoints(svc),
		Trash:    endpoint.MakeTrashEndpoints(svc),
	}, Options{
		Verifier: verifier, Revocations: &fakeRevocations{}, RPS: 20, Burst: 40,
		APILimiter: &fakeLimiter{result: ratelimit.Result{Evaluated: true, Allowed: true, Limit: 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, svc
}

func TestSubtaskAndTrashRoutes(t *testing.T) {
	const (
		subtaskKeys = "created_at,done,id,position,title,todo_id,updated_at"
		todoKeys    = "assignee_id,created_at,creator_id,description,due_date,id,position,priority," +
			"project_id,status,subtask_progress,title,updated_at,version"
		trashedTodoKeys = "assignee_id,created_at,creator_id,deleted_at,deleted_by,description,due_date,id," +
			"position,priority,project_id,status,subtask_progress,title,updated_at,version"
		trashedKeys = "created_at,deleted_at,deleted_by,description,id,name,owner_id,role,shared,updated_at"
	)
	title, done, other := "Read", true, sbOtherID
	for _, op := range []operation{
		{"listSubtasks", "GET", sbSubtasks, "", 200, pageKeys, subtaskKeys, []any{userID, sbTodoID, defaultPage}},
		{"createSubtask", "POST", sbSubtasks, `{"title":"  Read "}`, 201, subtaskKeys, "", []any{userID, sbTodoID, "Read"}},
		{
			"updateSubtask", "PATCH", sbSubtask, `{"title":" Read ","done":true}`, 200, subtaskKeys, "",
			[]any{userID, sbSubtaskID, model.SubtaskPatch{Title: &title, Done: &done}},
		},
		{"deleteSubtask", "DELETE", sbSubtask, "", 204, "", "", []any{userID, sbSubtaskID}},
		{
			"moveSubtask", "POST", sbSubtask + "/move", `{"after_id":"` + sbOtherID + `"}`, 200, subtaskKeys, "",
			[]any{userID, sbSubtaskID, model.SubtaskMove{AfterID: &other}},
		},
		{
			"moveSubtaskToEnd", "POST", sbSubtask + "/move", `{}`, 200, subtaskKeys, "",
			[]any{userID, sbSubtaskID, model.SubtaskMove{}},
		},
		{
			"listTrashedTodos", "GET", projectPath + "/trash", "", 200, pageKeys, trashedTodoKeys,
			[]any{userID, projectID, defaultPage},
		},
		{"restoreTodo", "POST", "/api/v1/trash/todos/" + sbTodoID + "/restore", "", 200, todoKeys, "", []any{userID, sbTodoID}},
		{"purgeTodo", "DELETE", "/api/v1/trash/todos/" + sbTodoID, "", 204, "", "", []any{userID, sbTodoID}},
		{"listTrashedProjects", "GET", "/api/v1/trash/projects", "", 200, pageKeys, trashedKeys, []any{userID, defaultPage}},
		{
			"restoreProject", "POST", "/api/v1/trash/projects/" + projectID + "/restore", "", 200, projectKeys, "",
			[]any{userID, projectID},
		},
		{"purgeProject", "DELETE", "/api/v1/trash/projects/" + projectID, "", 204, "", "", []any{userID, projectID}},
	} {
		t.Run(op.name, func(t *testing.T) {
			f, svc := newSbFixture(t)
			w := f.call(op)
			if w.Code != op.status {
				t.Fatalf("status = %d (%s)", w.Code, w.Body)
			}
			if !reflect.DeepEqual(svc.args, op.args) {
				t.Errorf("args = %v, want %v", svc.args, op.args)
			}
			if op.keys != "" {
				body := decodeObject(t, w)
				if got := keys(body); got != op.keys {
					t.Errorf("keys = %s", got)
				}
				if op.itemKeys != "" {
					list, _ := body["items"].([]any)
					if len(list) != 1 || keys(list[0]) != op.itemKeys {
						t.Errorf("items = %v", list)
					}
				}
			}

			svc.err = apperr.Forbidden("only the project owner can do this")
			wantError(t, f.call(op), http.StatusForbidden, apperr.CodeForbidden)

			calls := svc.calls
			wantError(t, f.do(op.method, op.path, op.body), http.StatusUnauthorized, apperr.CodeUnauthenticated)
			if svc.calls != calls {
				t.Error("the service was called without a token")
			}
		})
	}
}

func TestSubtaskAndTrashValidation(t *testing.T) {
	long := make([]byte, 201)
	for i := range long {
		long[i] = 'a'
	}
	for _, tt := range []struct {
		name, method, path, body string
		fields                   []string
	}{
		{"todo ID", "GET", "/api/v1/todos/x/subtasks", "", []string{"tid"}},
		{"subtask ID", "DELETE", "/api/v1/subtasks/x", "", []string{"sid"}},
		{"project ID", "GET", "/api/v1/projects/x/trash", "", []string{"id"}},
		{"restore ID", "POST", "/api/v1/trash/todos/x/restore", "", []string{"tid"}},
		{"purge ID", "DELETE", "/api/v1/trash/projects/x", "", []string{"id"}},
		{"limit", "GET", "/api/v1/trash/projects?limit=101", "", []string{"limit"}},
		{"no title", "POST", sbSubtasks, `{}`, []string{"title"}},
		{"blank title", "POST", sbSubtasks, `{"title":"  "}`, []string{"title"}},
		{"long title", "PATCH", sbSubtask, `{"title":"` + string(long) + `"}`, []string{"title"}},
		{"empty patch", "PATCH", sbSubtask, `{}`, []string{"body"}},
		{"null done", "PATCH", sbSubtask, `{"done":null}`, []string{"done"}},
		{"bad ref", "POST", sbSubtask + "/move", `{"before_id":"x"}`, []string{"before_id"}},
		{
			"both refs", "POST", sbSubtask + "/move",
			`{"before_id":"` + sbOtherID + `","after_id":"` + sbOtherID + `"}`,
			[]string{"after_id"},
		},
		{"unknown field", "POST", sbSubtasks, `{"title":"a","done":true}`, []string{"done"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, svc := newSbFixture(t)
			w := f.authorized(tt.method, tt.path, tt.body)
			wantError(t, w, http.StatusBadRequest, apperr.CodeValidationFailed, tt.fields...)
			if svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}
