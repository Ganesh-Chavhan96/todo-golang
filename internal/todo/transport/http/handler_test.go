package httptransport

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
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
	userID    = "01928c7e-6b3a-7c21-9f4d-2a6b8e1c5d70"
	projectID = "01932a6b-7c00-7000-8000-000000000001"
	memberID  = "01932a6b-7c00-7000-8000-0000000000a2"
	inviteID  = "01932a6b-7c00-7000-8000-0000000000d1"

	projectPath = "/api/v1/projects/" + projectID
)

var (
	testTime    = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	testCursor  = "next-page"
	testProject = model.ProjectView{
		Project: model.Project{
			ID: projectID, OwnerID: userID, Name: "Learning", CreatedAt: testTime, UpdatedAt: testTime,
		},
		Role: model.RoleOwner,
	}
	testSummary    = model.UserSummary{ID: memberID, Username: "sam", DisplayName: "Sam Lee"}
	testMember     = model.MemberView{User: testSummary, Role: model.RoleCollaborator, JoinedAt: testTime}
	testInvitation = model.InvitationView{
		Invitation: model.Invitation{
			ID: inviteID, ProjectID: projectID, InviterID: userID, InviteeID: memberID,
			Status: model.InvitationPending, ExpiresAt: testTime.Add(model.InviteTTL), CreatedAt: testTime,
		},
		ProjectName: "Learning", Inviter: testSummary, Invitee: testSummary,
	}
)

// fakeService records what it is called with and returns err from every method.
type fakeService struct {
	err   error
	empty bool // the lists have no items and no next page
	calls int
	args  []any // of the last call
}

func (s *fakeService) record(args ...any) error {
	s.calls++
	s.args = args
	return s.err
}

func page[T any](s *fakeService, item T) model.Page[T] {
	if s.empty {
		return model.Page[T]{}
	}
	return model.Page[T]{Items: []T{item}, NextCursor: &testCursor}
}

func (s *fakeService) ListProjects(_ context.Context, u string, p model.PageRequest) (model.Page[model.ProjectView], error) {
	return page(s, testProject), s.record(u, p)
}

func (s *fakeService) CreateProject(_ context.Context, u string, in model.CreateProjectInput) (model.ProjectView, error) {
	return testProject, s.record(u, in)
}

func (s *fakeService) GetProject(_ context.Context, u, p string) (model.ProjectView, error) {
	return testProject, s.record(u, p)
}

func (s *fakeService) UpdateProject(_ context.Context, u, p string, in model.ProjectPatch) (model.ProjectView, error) {
	return testProject, s.record(u, p, in)
}

func (s *fakeService) DeleteProject(_ context.Context, u, p string) error { return s.record(u, p) }

func (s *fakeService) ListMembers(_ context.Context, u, p string, r model.PageRequest) (model.Page[model.MemberView], error) {
	return page(s, testMember), s.record(u, p, r)
}

func (s *fakeService) RemoveMember(_ context.Context, u, p, m string) error { return s.record(u, p, m) }

func (s *fakeService) LeaveProject(_ context.Context, u, p string) error { return s.record(u, p) }

func (s *fakeService) ListProjectInvitations(
	_ context.Context, u, p string, r model.PageRequest,
) (model.Page[model.InvitationView], error) {
	return page(s, testInvitation), s.record(u, p, r)
}

func (s *fakeService) CreateInvitation(_ context.Context, u, p, identifier string) (model.InvitationView, error) {
	return testInvitation, s.record(u, p, identifier)
}

func (s *fakeService) CancelInvitation(_ context.Context, u, p, i string) error {
	return s.record(u, p, i)
}

func (s *fakeService) ListMyInvitations(
	_ context.Context, u string, r model.PageRequest,
) (model.Page[model.InvitationView], error) {
	return page(s, testInvitation), s.record(u, r)
}

func (s *fakeService) AcceptInvitation(_ context.Context, u, i string) (model.InvitationView, error) {
	return testInvitation, s.record(u, i)
}

func (s *fakeService) DeclineInvitation(_ context.Context, u, i string) (model.InvitationView, error) {
	return testInvitation, s.record(u, i)
}

var _ model.Service = (*fakeService)(nil)

type fakeRevocations struct {
	revoked bool
	err     error
}

func (f *fakeRevocations) IsRevoked(context.Context, string) (bool, error) { return f.revoked, f.err }

type fakeLimiter struct {
	result ratelimit.Result
	keys   []string
}

func (f *fakeLimiter) Allow(_ context.Context, key string, _ ratelimit.Rule) ratelimit.Result {
	f.keys = append(f.keys, key)
	return f.result
}

type fixture struct {
	svc         *fakeService
	revocations *fakeRevocations
	limiter     *fakeLimiter
	handler     http.Handler
	token       string
}

func newFixture(t *testing.T) *fixture {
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
	f := &fixture{
		svc:         &fakeService{},
		revocations: &fakeRevocations{},
		limiter: &fakeLimiter{result: ratelimit.Result{
			Evaluated: true, Allowed: true, Limit: 40, Remaining: 39, Reset: time.Second,
		}},
		token: signed.Token,
	}
	f.handler, err = NewHandler(endpoint.MakeEndpoints(f.svc), Options{
		Verifier: verifier, Revocations: f.revocations, APILimiter: f.limiter, RPS: 20, Burst: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The fields of the response bodies.
const (
	projectKeys    = "created_at,description,id,name,owner_id,role,shared,updated_at"
	memberKeys     = "joined_at,role,user"
	invitationKeys = "created_at,expires_at,id,invitee,inviter,project_id,project_name,responded_at,status"
	pageKeys       = "items,next_cursor"
)

// operation is a route with a valid request, its success status and the fields
// of its body and of the items of a page.
type operation struct {
	name, method, path, body string
	status                   int
	keys, itemKeys           string
	args                     []any // that the service gets
}

var (
	defaultPage = model.PageRequest{Limit: 25}
	newName     = "Work"
)

var operations = []operation{
	{"listProjects", "GET", "/api/v1/projects", "", 200, pageKeys, projectKeys, []any{userID, defaultPage}},
	{
		"createProject", "POST", "/api/v1/projects", `{"name":"Learning"}`, 201, projectKeys, "",
		[]any{userID, model.CreateProjectInput{Name: "Learning"}},
	},
	{"getProject", "GET", projectPath, "", 200, projectKeys, "", []any{userID, projectID}},
	{
		"updateProject", "PATCH", projectPath, `{"name":"Work"}`, 200, projectKeys, "",
		[]any{userID, projectID, model.ProjectPatch{Name: &newName}},
	},
	{"deleteProject", "DELETE", projectPath, "", 204, "", "", []any{userID, projectID}},
	{
		"listMembers", "GET", projectPath + "/members", "", 200, pageKeys, memberKeys,
		[]any{userID, projectID, defaultPage},
	},
	{
		"removeMember", "DELETE", projectPath + "/members/" + memberID, "", 204, "", "",
		[]any{userID, projectID, memberID},
	},
	{"leaveProject", "POST", projectPath + "/leave", "", 204, "", "", []any{userID, projectID}},
	{
		"listProjectInvitations", "GET", projectPath + "/invitations", "", 200, pageKeys, invitationKeys,
		[]any{userID, projectID, defaultPage},
	},
	{
		"createInvitation", "POST", projectPath + "/invitations", `{"identifier":"sam"}`, 201, invitationKeys, "",
		[]any{userID, projectID, "sam"},
	},
	{
		"cancelInvitation", "DELETE", projectPath + "/invitations/" + inviteID, "", 204, "", "",
		[]any{userID, projectID, inviteID},
	},
	{"listMyInvitations", "GET", "/api/v1/invitations", "", 200, pageKeys, invitationKeys, []any{userID, defaultPage}},
	{
		"acceptInvitation", "POST", "/api/v1/invitations/" + inviteID + "/accept", "", 200, invitationKeys, "",
		[]any{userID, inviteID},
	},
	{
		"declineInvitation", "POST", "/api/v1/invitations/" + inviteID + "/decline", "", 200, invitationKeys, "",
		[]any{userID, inviteID},
	},
}

func operationNamed(t *testing.T, name string) operation {
	t.Helper()
	i := slices.IndexFunc(operations, func(o operation) bool { return o.name == name })
	if i < 0 {
		t.Fatalf("no operation %q", name)
	}
	return operations[i]
}

func (f *fixture) do(method, path, body string, header ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

// authorized sends a request with the access token.
func (f *fixture) authorized(method, path, body string) *httptest.ResponseRecorder {
	return f.do(method, path, body, "Authorization", "Bearer "+f.token)
}

func (f *fixture) call(op operation) *httptest.ResponseRecorder {
	return f.authorized(op.method, op.path, op.body)
}

func decodeObject(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}
	return m
}

func keys(m any) string {
	object, _ := m.(map[string]any)
	var k []string
	for name := range object {
		k = append(k, name)
	}
	slices.Sort(k)
	return strings.Join(k, ",")
}

// wantError checks the status, code and, in order, the fields of the details.
func wantError(t *testing.T, w *httptest.ResponseRecorder, status int, code apperr.Code, fields ...string) {
	t.Helper()
	if w.Code != status {
		t.Errorf("status = %d, want %d (%s)", w.Code, status, w.Body)
	}
	var body apperr.Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}
	if body.Error.Code != code {
		t.Errorf("code = %q, want %q", body.Error.Code, code)
	}
	var got []string
	for _, d := range body.Error.Details {
		got = append(got, d.Field)
	}
	if !slices.Equal(got, fields) {
		t.Errorf("detail fields = %v, want %v (%s)", got, fields, w.Body)
	}
	if body.Error.Details == nil {
		t.Error("details is null")
	}
}

func TestSuccess(t *testing.T) {
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			w := f.call(op)
			if w.Code != op.status {
				t.Fatalf("status = %d, want %d (%s)", w.Code, op.status, w.Body)
			}
			if f.svc.calls != 1 || !reflect.DeepEqual(f.svc.args, op.args) {
				t.Errorf("service calls = %d, args = %+v, want %+v", f.svc.calls, f.svc.args, op.args)
			}
			if op.keys == "" {
				if w.Body.Len() != 0 {
					t.Errorf("body = %q, want none", w.Body)
				}
			} else {
				body := decodeObject(t, w)
				if got := keys(body); got != op.keys {
					t.Errorf("fields = %s, want %s", got, op.keys)
				}
				if op.itemKeys != "" {
					list, _ := body["items"].([]any)
					if len(list) != 1 || keys(list[0]) != op.itemKeys || body["next_cursor"] != testCursor {
						t.Errorf("page = %s", w.Body)
					}
				}
			}
			if want := []string{ratelimit.APIUserKey(userID)}; !slices.Equal(f.limiter.keys, want) {
				t.Errorf("limiter keys = %v, want %v", f.limiter.keys, want)
			}
			if got := w.Header().Get("RateLimit-Limit"); got != "40" {
				t.Errorf("RateLimit-Limit = %q", got)
			}
		})
	}
}

func TestEmptyPage(t *testing.T) {
	for _, op := range operations {
		if op.itemKeys == "" {
			continue
		}
		f := newFixture(t)
		f.svc.empty = true
		if got := strings.TrimSpace(f.call(op).Body.String()); got != `{"items":[],"next_cursor":null}` {
			t.Errorf("%s: body = %s", op.name, got)
		}
	}
}

func TestBodyValues(t *testing.T) {
	f := newFixture(t)
	w := f.call(operationNamed(t, "acceptInvitation"))
	body := decodeObject(t, w)
	if body["responded_at"] != nil || body["status"] != "pending" || body["created_at"] != "2026-12-23T10:00:00Z" {
		t.Errorf("body = %s", w.Body)
	}
	user, _ := body["inviter"].(map[string]any)
	if keys(user) != "display_name,id,username" || user["username"] != "sam" {
		t.Errorf("inviter = %v", user)
	}
}

// Every error status of the spec that comes from the service.
func TestServiceErrors(t *testing.T) {
	errs := []struct {
		err    error
		status int
		code   apperr.Code
		fields []string
	}{
		{
			apperr.ValidationFailed("invalid request",
				apperr.Detail{Field: "identifier", Issue: "no registered user matches"}),
			400, apperr.CodeValidationFailed,
			[]string{"identifier"},
		},
		{apperr.InvalidCursor("the cursor is invalid"), 400, apperr.CodeInvalidCursor, nil},
		{apperr.Forbidden("only the project owner can do this"), 403, apperr.CodeForbidden, nil},
		{apperr.NotFound("project not found"), 404, apperr.CodeNotFound, nil},
		{apperr.Conflict("the invitation isn't pending"), 409, apperr.CodeConflict, nil},
		{apperr.Unavailable("try again later"), 503, apperr.CodeUnavailable, nil},
		{context.DeadlineExceeded, 503, apperr.CodeUnavailable, nil},
		{errors.New("secret cause"), 500, apperr.CodeInternal, nil},
	}
	for _, op := range operations {
		for _, tt := range errs {
			t.Run(op.name+" "+string(tt.code), func(t *testing.T) {
				f := newFixture(t)
				f.svc.err = tt.err
				w := f.call(op)
				wantError(t, w, tt.status, tt.code, tt.fields...)
				if strings.Contains(w.Body.String(), "secret cause") {
					t.Error("the cause is in the response")
				}
				if w.Header().Get("RateLimit-Limit") != "40" {
					t.Errorf("headers = %v", w.Header())
				}
			})
		}
	}
}

func TestAuthentication(t *testing.T) {
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			for name, header := range map[string]string{"missing": "", "invalid": "Bearer nonsense"} {
				w := f.do(op.method, op.path, op.body, "Authorization", header)
				wantError(t, w, 401, apperr.CodeUnauthenticated)
				if w.Header().Get("WWW-Authenticate") != "Bearer" || w.Header().Get("RateLimit-Limit") != "" {
					t.Errorf("%s token: headers = %v", name, w.Header())
				}
			}
			f.revocations.revoked = true
			wantError(t, f.call(op), 401, apperr.CodeUnauthenticated)
			f.revocations.revoked, f.revocations.err = false, errors.New("valkey is down")
			wantError(t, f.call(op), 503, apperr.CodeUnavailable)
			if f.svc.calls != 0 || len(f.limiter.keys) != 0 {
				t.Errorf("service calls = %d, limiter keys = %v", f.svc.calls, f.limiter.keys)
			}
		})
	}
}

func TestRateLimit(t *testing.T) {
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			f.limiter.result = ratelimit.Result{Evaluated: true, Limit: 40, RetryAfter: 1500 * time.Millisecond}
			w := f.call(op)
			wantError(t, w, 429, apperr.CodeRateLimited)
			h := w.Header()
			if h.Get("Retry-After") != "2" || h.Get("RateLimit-Limit") != "40" ||
				h.Get("RateLimit-Remaining") != "0" || h.Get("RateLimit-Reset") != "0" {
				t.Errorf("headers = %v", h)
			}
			if f.svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}

func TestLimitAndCursor(t *testing.T) {
	tests := []struct {
		query  string
		fields []string // nil means valid
		want   model.PageRequest
	}{
		{"", nil, model.PageRequest{Limit: 25}},
		{"?limit=1", nil, model.PageRequest{Limit: 1}},
		{"?limit=100", nil, model.PageRequest{Limit: 100}},
		{"?limit=0", []string{"limit"}, model.PageRequest{}},
		{"?limit=101", []string{"limit"}, model.PageRequest{}},
		{"?limit=-1", []string{"limit"}, model.PageRequest{}},
		{"?limit=", []string{"limit"}, model.PageRequest{}},
		{"?limit=ten", []string{"limit"}, model.PageRequest{}},
		{"?limit=2.5", []string{"limit"}, model.PageRequest{}},
		{"?limit=99999999999999999999", []string{"limit"}, model.PageRequest{}},
		{"?cursor=abc", nil, model.PageRequest{Cursor: "abc", Limit: 25}},
		{"?cursor=" + strings.Repeat("a", 2048), nil, model.PageRequest{Cursor: strings.Repeat("a", 2048), Limit: 25}},
		{"?cursor=" + strings.Repeat("a", 2049), []string{"cursor"}, model.PageRequest{}},
		{"?cursor=", []string{"cursor"}, model.PageRequest{}},
		{"?cursor=&limit=0", []string{"cursor", "limit"}, model.PageRequest{}},
	}
	for _, op := range operations {
		if op.itemKeys == "" {
			continue
		}
		for i, tt := range tests {
			t.Run(op.name+"/"+strconv.Itoa(i), func(t *testing.T) {
				f := newFixture(t)
				w := f.authorized(op.method, op.path+tt.query, "")
				if tt.fields != nil {
					wantError(t, w, 400, apperr.CodeValidationFailed, tt.fields...)
					if f.svc.calls != 0 {
						t.Error("the service was called")
					}
					return
				}
				if w.Code != 200 || f.svc.args[len(f.svc.args)-1] != tt.want {
					t.Errorf("status = %d, args = %+v", w.Code, f.svc.args)
				}
			})
		}
	}
}

func TestPathIDs(t *testing.T) {
	bad := map[string]string{
		"not a UUID": "1",
		"uppercase":  strings.ToUpper(memberID),
		"version 4":  "01932a6b-7c00-4000-8000-000000000001",
	}
	for _, op := range operations {
		for _, p := range []struct{ id, field string }{{projectID, "id"}, {memberID, "uid"}, {inviteID, "iid"}} {
			if !strings.Contains(op.path, p.id) {
				continue
			}
			for name, value := range bad {
				t.Run(op.name+"/"+p.field+"/"+name, func(t *testing.T) {
					f := newFixture(t)
					w := f.authorized(op.method, strings.Replace(op.path, p.id, value, 1), op.body)
					wantError(t, w, 400, apperr.CodeValidationFailed, p.field)
					if f.svc.calls != 0 {
						t.Error("the service was called")
					}
				})
			}
		}
	}
}

func TestBodyErrors(t *testing.T) {
	for _, op := range operations {
		if op.body == "" {
			continue
		}
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			send := func(body string) *httptest.ResponseRecorder { return f.authorized(op.method, op.path, body) }
			tooLarge := `{"x":"` + strings.Repeat("a", 64<<10) + `"}`
			wantError(t, send(tooLarge), 413, apperr.CodePayloadTooLarge)
			wantError(t, send(""), 400, apperr.CodeValidationFailed, "Content-Type")
			wantError(t, f.do(op.method, op.path, op.body,
				"Authorization", "Bearer "+f.token, "Content-Type", "text/plain"),
				400, apperr.CodeValidationFailed, "Content-Type")
			wantError(t, send("{"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, send("[]"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, send("null"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, send(op.body+"{}"), 400, apperr.CodeValidationFailed, "body")
			unknown := strings.Replace(op.body, "{", `{"owner_id":"x",`, 1)
			wantError(t, send(unknown), 400, apperr.CodeValidationFailed, "owner_id")
			if f.svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}

func TestValidation(t *testing.T) {
	object := func(field, value string) string {
		b, err := json.Marshal(map[string]string{field: value})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	a := func(n int) string { return strings.Repeat("é", n) }
	tests := []struct {
		operation, name, body string
		fields                []string // nil means valid
	}{
		{"createProject", "empty object", `{}`, []string{"name"}},
		{"createProject", "blank name", object("name", " \t\n\u00a0"), []string{"name"}},
		{"createProject", "name of 100 and spaces", object("name", "  "+a(100)+"  "), nil},
		{"createProject", "name of 101", object("name", a(101)), []string{"name"}},
		{"createProject", "description of 2000", `{"name":"a","description":"` + a(2000) + `"}`, nil},
		{"createProject", "description of 2001", `{"name":"a","description":"` + a(2001) + `"}`, []string{"description"}},
		{"createProject", "null name", `{"name":null}`, []string{"name"}},
		{"createProject", "null description", `{"name":"a","description":null}`, []string{"description"}},
		{"createProject", "number", `{"name":1}`, []string{"name"}},
		{"updateProject", "empty object", `{}`, []string{"body"}},
		{"updateProject", "only nulls", `{"name":null,"description":null}`, []string{"description", "name"}},
		{"updateProject", "blank name", object("name", "  "), []string{"name"}},
		{"updateProject", "name of 101", object("name", a(101)), []string{"name"}},
		{"updateProject", "description of 2001", object("description", a(2001)), []string{"description"}},
		{"updateProject", "empty description", object("description", ""), nil},
		{"createInvitation", "empty object", `{}`, []string{"identifier"}},
		{"createInvitation", "null", `{"identifier":null}`, []string{"identifier"}},
		{"createInvitation", "2 characters and spaces", object("identifier", "  ab  "), []string{"identifier"}},
		{"createInvitation", "3 characters", object("identifier", "abc"), nil},
		{"createInvitation", "254 characters", object("identifier", a(254)), nil},
		{"createInvitation", "255 characters", object("identifier", a(255)), []string{"identifier"}},
	}
	for _, tt := range tests {
		t.Run(tt.operation+"/"+tt.name, func(t *testing.T) {
			f := newFixture(t)
			op := operationNamed(t, tt.operation)
			w := f.authorized(op.method, op.path, tt.body)
			if tt.fields == nil {
				if w.Code != op.status {
					t.Errorf("status = %d, want %d (%s)", w.Code, op.status, w.Body)
				}
				return
			}
			wantError(t, w, 400, apperr.CodeValidationFailed, tt.fields...)
			if f.svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}

func TestTrimming(t *testing.T) {
	name, description := "Work", "  kept as sent  "
	for _, tt := range []struct {
		operation, body string
		want            any // the last argument of the service
	}{
		{
			"createProject", `{"name":" \n Work\u00a0","description":"  kept as sent  "}`,
			model.CreateProjectInput{Name: name, Description: description},
		},
		{
			"updateProject", `{"name":"\t Work  ","description":"  kept as sent  "}`,
			model.ProjectPatch{Name: &name, Description: &description},
		},
		{"createInvitation", `{"identifier":"  sam@example.com\n"}`, "sam@example.com"},
	} {
		f := newFixture(t)
		op := operationNamed(t, tt.operation)
		if w := f.authorized(op.method, op.path, tt.body); w.Code != op.status {
			t.Fatalf("%s: status = %d (%s)", tt.operation, w.Code, w.Body)
		}
		if got := f.svc.args[len(f.svc.args)-1]; !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: argument = %+v, want %+v", tt.operation, got, tt.want)
		}
	}
}

func TestDocs(t *testing.T) {
	f := newFixture(t)
	for path, want := range map[string]string{
		"/docs/todo/":          "swagger-ui",
		"/docs/todo/todo.yaml": "title: Todo service API",
		"/docs/todo/init.js":   "./todo.yaml",
	} {
		w := f.do("GET", path, "")
		body, _ := io.ReadAll(w.Body)
		if w.Code != 200 || !strings.Contains(string(body), want) {
			t.Errorf("GET %s: status = %d", path, w.Code)
		}
	}
	w := f.do("GET", "/docs/todo", "")
	if w.Code != 301 || w.Header().Get("Location") != "todo/" {
		t.Errorf("GET /docs/todo: status = %d, headers = %v", w.Code, w.Header())
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{
		"/nothing", "/healthz", "/metrics",
		// Later stages.
		projectPath + "/todos", projectPath + "/trash", projectPath + "/activity",
		"/api/v1/todos/" + inviteID, "/api/v1/todos/" + inviteID + "/subtasks",
		"/api/v1/subtasks/" + inviteID, "/api/v1/trash/projects",
	} {
		wantError(t, f.authorized("GET", path, ""), 404, apperr.CodeNotFound)
	}
	w := f.do("PUT", projectPath, "")
	wantError(t, w, 405, apperr.CodeMethodNotAllowed)
	if got := w.Header().Get("Allow"); got != "DELETE, GET, HEAD, PATCH" {
		t.Errorf("Allow = %q", got)
	}
}

func TestNewHandlerOptions(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := authn.NewVerifier(pub, authn.VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	valid := Options{Verifier: v, Revocations: &fakeRevocations{}, APILimiter: &fakeLimiter{}, RPS: 1, Burst: 1}
	for name, change := range map[string]func(*Options){
		"verifier":    func(o *Options) { o.Verifier = nil },
		"revocations": func(o *Options) { o.Revocations = nil },
		"limiter":     func(o *Options) { o.APILimiter = nil },
		"rps":         func(o *Options) { o.RPS = 0 },
		"burst":       func(o *Options) { o.Burst = 0 },
	} {
		opts := valid
		change(&opts)
		if _, err := NewHandler(endpoint.ProjectEndpoints{}, opts); err == nil {
			t.Errorf("no error without %s", name)
		}
	}
}
