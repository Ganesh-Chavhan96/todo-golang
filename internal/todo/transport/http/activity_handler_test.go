package httptransport

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

type activityFake struct {
	page model.Page[model.Event]
	err  error
	got  []any
}

func (s *activityFake) ListActivity(_ context.Context, u, p string, r model.PageRequest) (model.Page[model.Event], error) {
	s.got = []any{u, p, r}
	return s.page, s.err
}

func newActivityFixture(t *testing.T, svc model.ActivityService) *fixture {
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
	f := &fixture{token: signed.Token}
	f.handler, err = NewHandler(endpoint.Endpoints{Activity: endpoint.MakeActivityEndpoints(svc)}, Options{
		Verifier: verifier, Revocations: &fakeRevocations{}, RPS: 20, Burst: 40,
		APILimiter: &fakeLimiter{result: ratelimit.Result{Evaluated: true, Allowed: true, Limit: 40}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestListActivity(t *testing.T) {
	const path = "/api/v1/projects/" + projectID + "/activity"
	next := "next-page"
	svc := &activityFake{page: model.Page[model.Event]{
		Items: []model.Event{{
			EventID: "e1", Type: "TodoCreated", Version: 1, ProjectID: projectID, ActorID: userID,
			OccurredAt: testTime, Seq: 7, Data: json.RawMessage(`{"title":"Read"}`),
		}},
		NextCursor: &next,
	}}
	f := newActivityFixture(t, svc)

	w := f.authorized(http.MethodGet, path+"?limit=2&cursor=abc", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", w.Code, w.Body)
	}
	body := decodeObject(t, w)
	if got := keys(body); got != pageKeys {
		t.Errorf("page keys = %s", got)
	}
	item := body["items"].([]any)[0]
	if got := keys(item); got != "actor_id,data,event_id,occurred_at,project_id,seq,type,version" {
		t.Errorf("item keys = %s", got)
	}
	want := []any{userID, projectID, model.PageRequest{Cursor: "abc", Limit: 2}}
	for i, v := range want {
		if svc.got[i] != v {
			t.Errorf("argument %d = %v, want %v", i, svc.got[i], v)
		}
	}

	// A non-member and a trashed project get the same answer from the service.
	svc.err = apperr.NotFound("project not found")
	wantError(t, f.authorized(http.MethodGet, path, ""), http.StatusNotFound, apperr.CodeNotFound)
	svc.err = apperr.InvalidCursor("the cursor is invalid")
	wantError(t, f.authorized(http.MethodGet, path+"?cursor=x", ""), http.StatusBadRequest, apperr.CodeInvalidCursor)

	wantError(t, f.authorized(http.MethodGet, path+"?limit=101", ""),
		http.StatusBadRequest, apperr.CodeValidationFailed, "limit")
	wantError(t, f.do(http.MethodGet, path, ""), http.StatusUnauthorized, apperr.CodeUnauthenticated)
}
