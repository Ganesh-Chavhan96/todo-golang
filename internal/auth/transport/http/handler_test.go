package httptransport

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

const (
	userID       = "01928c7e-6b3a-7c21-9f4d-2a6b8e1c5d70"
	refreshValue = "dGhpcy1pcy1hbi1leGFtcGxlLXJlZnJlc2gtdG9rZW4"
)

var (
	testTime = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	testUser = model.User{
		ID: userID, Email: "asha@example.com", Username: "asha", PasswordHash: "hash-never-sent",
		DisplayName: "Asha Rao", CreatedAt: testTime, UpdatedAt: testTime,
	}
	testTokens = model.Tokens{
		AccessToken: "a.b.c", TokenType: "Bearer", ExpiresIn: 900,
		RefreshToken: refreshValue, RefreshExpiresIn: 604800,
	}
)

// fakeService records what it is called with and returns err from every method.
type fakeService struct {
	model.Service // the gRPC methods panic

	err   error
	limit ratelimit.Result
	jwks  authn.JWKSet
	calls int

	register  model.RegisterInput
	login     model.LoginInput
	update    model.UpdateProfileInput
	token     string
	userID    string
	principal authn.Principal
	passwords [2]string
}

func (s *fakeService) Register(_ context.Context, in model.RegisterInput) (model.User, error) {
	s.calls++
	s.register = in
	return testUser, s.err
}

func (s *fakeService) Login(_ context.Context, in model.LoginInput) (model.Tokens, ratelimit.Result, error) {
	s.calls++
	s.login = in
	return testTokens, s.limit, s.err
}

func (s *fakeService) Refresh(_ context.Context, token string) (model.Tokens, error) {
	s.calls++
	s.token = token
	return testTokens, s.err
}

func (s *fakeService) Logout(_ context.Context, p authn.Principal, token string) error {
	s.calls++
	s.principal, s.token = p, token
	return s.err
}

func (s *fakeService) Me(_ context.Context, id string) (model.User, error) {
	s.calls++
	s.userID = id
	return testUser, s.err
}

func (s *fakeService) UpdateMe(_ context.Context, id string, in model.UpdateProfileInput) (model.User, error) {
	s.calls++
	s.userID, s.update = id, in
	return testUser, s.err
}

func (s *fakeService) ChangePassword(_ context.Context, p authn.Principal, current, next string) error {
	s.calls++
	s.principal, s.passwords = p, [2]string{current, next}
	return s.err
}

func (s *fakeService) JWKS() authn.JWKSet { return s.jwks }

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
	ipLimiter   *fakeLimiter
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
		svc:         &fakeService{jwks: authn.NewJWKSet(pub)},
		revocations: &fakeRevocations{},
		// Not evaluated, so that it sets no headers.
		ipLimiter: &fakeLimiter{result: ratelimit.Result{Allowed: true}},
		limiter: &fakeLimiter{result: ratelimit.Result{
			Evaluated: true, Allowed: true, Limit: 40, Remaining: 39, Reset: time.Second,
		}},
		token: signed.Token,
	}
	f.handler, err = NewHandler(endpoint.MakeAuthEndpoints(f.svc), Options{
		Verifier: verifier, Revocations: f.revocations, APILimiter: f.limiter, RPS: 20, Burst: 40,
		RegisterLimiter: f.ipLimiter, RefreshLimiter: f.ipLimiter,
		RegisterIPPerMin: 10, RefreshIPPerMin: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// operation is a route with a valid request and its success status.
type operation struct {
	name, method, path, body string
	protected                bool
	status                   int
}

var operations = []operation{
	{
		"register", "POST", "/api/v1/auth/register",
		`{"email":"asha@example.com","username":"asha","password":"correct-horse"}`, false, 201,
	},
	{"login", "POST", "/api/v1/auth/login", `{"identifier":"asha","password":"correct-horse"}`, false, 200},
	{"refresh", "POST", "/api/v1/auth/refresh", `{"refresh_token":"` + refreshValue + `"}`, false, 200},
	{"logout", "POST", "/api/v1/auth/logout", `{"refresh_token":"` + refreshValue + `"}`, true, 204},
	{"me", "GET", "/api/v1/auth/me", "", true, 200},
	{"updateMe", "PATCH", "/api/v1/auth/me", `{"display_name":"Asha R."}`, true, 200},
	{
		"changePassword", "POST", "/api/v1/auth/me/password",
		`{"current_password":"correct-horse","new_password":"staple-orbit"}`, true, 204,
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

// call sends op, with the access token if it is protected.
func (f *fixture) call(op operation, body string) *httptest.ResponseRecorder {
	if op.protected {
		return f.do(op.method, op.path, body, "Authorization", "Bearer "+f.token)
	}
	return f.do(op.method, op.path, body)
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

func keys(m map[string]any) string {
	var k []string
	for name := range m {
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
	const (
		userKeys  = "created_at,display_name,email,id,updated_at,username"
		tokenKeys = "access_token,expires_in,refresh_expires_in,refresh_token,token_type"
	)
	bodies := map[string]string{
		"register": userKeys, "me": userKeys, "updateMe": userKeys,
		"login": tokenKeys, "refresh": tokenKeys,
		"logout": "", "changePassword": "",
	}
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			w := f.call(op, op.body)
			if w.Code != op.status {
				t.Fatalf("status = %d, want %d (%s)", w.Code, op.status, w.Body)
			}
			if f.svc.calls != 1 {
				t.Errorf("service calls = %d", f.svc.calls)
			}
			if bodies[op.name] == "" {
				if w.Body.Len() != 0 {
					t.Errorf("body = %q, want none", w.Body)
				}
			} else if got := keys(decodeObject(t, w)); got != bodies[op.name] {
				t.Errorf("fields = %s, want %s", got, bodies[op.name])
			}
			if strings.Contains(w.Body.String(), testUser.PasswordHash) {
				t.Error("the password hash is in the response")
			}
			// Only protected routes are limited per user here.
			wantLimit := ""
			if op.protected {
				wantLimit = "40"
				if want := []string{ratelimit.APIUserKey(userID)}; !slices.Equal(f.limiter.keys, want) {
					t.Errorf("limiter keys = %v, want %v", f.limiter.keys, want)
				}
			}
			if got := w.Header().Get("RateLimit-Limit"); got != wantLimit {
				t.Errorf("RateLimit-Limit = %q, want %q", got, wantLimit)
			}
		})
	}
}

func TestInputs(t *testing.T) {
	f := newFixture(t)
	for _, op := range operations {
		if w := f.call(op, op.body); w.Code != op.status {
			t.Fatalf("%s: status = %d (%s)", op.name, w.Code, w.Body)
		}
	}
	s := f.svc
	if in := s.register; in.Email != "asha@example.com" || in.Username != "asha" ||
		in.Password != "correct-horse" || in.DisplayName != nil {
		t.Errorf("register: wrong input, display name %v", in.DisplayName)
	}
	// httptest requests come from 192.0.2.1.
	if in := s.login; in.Identifier != "asha" || in.Password != "correct-horse" || in.ClientIP != "192.0.2.1" {
		t.Errorf("login: identifier %q from %q", in.Identifier, in.ClientIP)
	}
	if s.token != refreshValue || s.userID != userID {
		t.Errorf("token = %q, userID = %q", s.token, s.userID)
	}
	if s.principal.UserID != userID || s.principal.SessionID != "session-1" || s.principal.JTI == "" {
		t.Errorf("principal = %+v", s.principal)
	}
	if s.passwords != [2]string{"correct-horse", "staple-orbit"} {
		t.Errorf("passwords = %v", s.passwords)
	}
	if in := s.update; in.Email != nil || in.Username != nil || in.DisplayName == nil || *in.DisplayName != "Asha R." {
		t.Errorf("update = %+v", in)
	}
}

// Every error status of the spec, passed through from the service.
func TestServiceErrors(t *testing.T) {
	conflict := apperr.Conflict("the account already exists")
	conflict.Details = []apperr.Detail{{Field: "username", Issue: "already taken"}}
	tests := []struct {
		operation string
		err       error
		status    int
		code      apperr.Code
		fields    []string
	}{
		{"register", conflict, 409, apperr.CodeConflict, []string{"username"}},
		{"updateMe", conflict, 409, apperr.CodeConflict, []string{"username"}},
		{"login", apperr.Unauthenticated("invalid credentials"), 401, apperr.CodeUnauthenticated, nil},
		{"refresh", apperr.Unauthenticated("invalid refresh token"), 401, apperr.CodeUnauthenticated, nil},
		{"me", apperr.Unauthenticated("authentication required"), 401, apperr.CodeUnauthenticated, nil},
		{
			"changePassword", apperr.ValidationFailed("the request is invalid",
				apperr.Detail{Field: "current_password", Issue: "is wrong"}),
			400, apperr.CodeValidationFailed,
			[]string{"current_password"},
		},
		{"login", apperr.RateLimited("too many requests"), 429, apperr.CodeRateLimited, nil},
		{"logout", apperr.Unavailable("try again later"), 503, apperr.CodeUnavailable, nil},
		{"register", apperr.Unavailable("try again later"), 503, apperr.CodeUnavailable, nil},
		{"refresh", context.DeadlineExceeded, 503, apperr.CodeUnavailable, nil},
	}
	for _, op := range operations {
		tests = append(tests, struct {
			operation string
			err       error
			status    int
			code      apperr.Code
			fields    []string
		}{op.name, errors.New("secret cause"), 500, apperr.CodeInternal, nil})
	}
	for _, tt := range tests {
		t.Run(tt.operation+" "+string(tt.code), func(t *testing.T) {
			f := newFixture(t)
			f.svc.err = tt.err
			op := operationNamed(t, tt.operation)
			w := f.call(op, op.body)
			wantError(t, w, tt.status, tt.code, tt.fields...)
			if strings.Contains(w.Body.String(), "secret cause") {
				t.Error("the cause is in the response")
			}
		})
	}
}

func TestAuthentication(t *testing.T) {
	for _, op := range operations {
		if !op.protected {
			continue
		}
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
			wantError(t, f.call(op, op.body), 401, apperr.CodeUnauthenticated)
			f.revocations.revoked, f.revocations.err = false, errors.New("valkey is down")
			wantError(t, f.call(op, op.body), 503, apperr.CodeUnavailable)
			if f.svc.calls != 0 || len(f.limiter.keys) != 0 {
				t.Errorf("service calls = %d, limiter keys = %v", f.svc.calls, f.limiter.keys)
			}
		})
	}
}

func TestAPIRateLimit(t *testing.T) {
	for _, op := range operations {
		if !op.protected {
			continue
		}
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			f.limiter.result = ratelimit.Result{Evaluated: true, Limit: 40, RetryAfter: 1500 * time.Millisecond}
			w := f.call(op, op.body)
			wantError(t, w, 429, apperr.CodeRateLimited)
			if w.Header().Get("Retry-After") != "2" || w.Header().Get("RateLimit-Remaining") != "0" {
				t.Errorf("headers = %v", w.Header())
			}
			if f.svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}

func TestLoginRateLimitHeaders(t *testing.T) {
	allowed := ratelimit.Result{Evaluated: true, Allowed: true, Limit: 5, Remaining: 3, Reset: 24 * time.Second}
	limited := ratelimit.Result{Evaluated: true, Limit: 5, Reset: time.Minute, RetryAfter: 12 * time.Second}
	tests := []struct {
		name                   string
		result                 ratelimit.Result
		err                    error
		status                 int
		limit, remaining, wait string
	}{
		{"200", allowed, nil, 200, "5", "3", ""},
		{"401", allowed, apperr.Unauthenticated("invalid credentials"), 401, "5", "3", ""},
		{"429", limited, apperr.RateLimited("too many requests"), 429, "5", "0", "12"},
		{"503", allowed, apperr.Unavailable("try again later"), 503, "5", "3", ""},
		{"fail open", ratelimit.Result{Allowed: true}, nil, 200, "", "", ""},
	}
	op := operationNamed(t, "login")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.limit, f.svc.err = tt.result, tt.err
			w := f.call(op, op.body)
			h := w.Header()
			if w.Code != tt.status || h.Get("RateLimit-Limit") != tt.limit ||
				h.Get("RateLimit-Remaining") != tt.remaining || h.Get("Retry-After") != tt.wait {
				t.Errorf("status = %d, headers = %v", w.Code, h)
			}
			if tt.err != nil && strings.Contains(w.Body.String(), refreshValue) {
				t.Error("tokens are in an error response")
			}
		})
	}
}

func TestBodyErrors(t *testing.T) {
	for _, op := range operations {
		if op.body == "" {
			continue
		}
		t.Run(op.name, func(t *testing.T) {
			f := newFixture(t)
			tooLarge := `{"x":"` + strings.Repeat("a", 64<<10) + `"}`
			wantError(t, f.call(op, tooLarge), 413, apperr.CodePayloadTooLarge)
			wantError(t, f.call(op, ""), 400, apperr.CodeValidationFailed, "Content-Type")
			wantError(t, f.call(op, "{"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, f.call(op, "[]"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, f.call(op, "null"), 400, apperr.CodeValidationFailed, "body")
			wantError(t, f.call(op, op.body+"{}"), 400, apperr.CodeValidationFailed, "body")
			unknown := strings.Replace(op.body, "{", `{"role":"admin",`, 1)
			wantError(t, f.call(op, unknown), 400, apperr.CodeValidationFailed, "role")
			if f.svc.calls != 0 {
				t.Error("the service was called")
			}
		})
	}
}

// encoding/json matches keys ignoring case, so a case-variant key is accepted
// although the spec doesn't allow it. This is a known gap, issue #76; this test
// records the current behaviour.
func TestCaseVariantKeyIsAccepted(t *testing.T) {
	f := newFixture(t)
	op := operationNamed(t, "updateMe")
	w := f.call(op, `{"Display_Name":"Asha"}`)
	if w.Code != 200 || f.svc.update.DisplayName == nil || *f.svc.update.DisplayName != "Asha" {
		t.Errorf("status = %d, update = %+v", w.Code, f.svc.update)
	}
}

func TestValidation(t *testing.T) {
	quote := func(s string) string {
		b, _ := json.Marshal(s)
		return string(b)
	}
	register := func(email, username, password string) string {
		return `{"email":` + quote(email) + `,"username":` + quote(username) + `,"password":` + quote(password) + `}`
	}
	const email, username, password = "a@b.co", "asha", "password"
	long := strings.Repeat("a", 249)
	token := func(s string) string { return `{"refresh_token":` + quote(s) + `}` }
	login := func(identifier, password string) string {
		return `{"identifier":` + quote(identifier) + `,"password":` + quote(password) + `}`
	}
	change := func(current, next string) string {
		return `{"current_password":` + quote(current) + `,"new_password":` + quote(next) + `}`
	}
	tests := []struct {
		operation, name, body string
		fields                []string // nil means valid
	}{
		{"register", "empty object", `{}`, []string{"email", "username", "password"}},
		{"register", "bad email", register("not-an-email", username, password), []string{"email"}},
		{"register", "email with a no-break space", register("a\u00a0b@c.de", username, password), []string{"email"}},
		{"register", "email of 254", register(long+"@b.co", username, password), nil},
		{"register", "email of 255", register(long+"a@b.co", username, password), []string{"email"}},
		{"register", "username of 2", register(email, "ab", password), []string{"username"}},
		{"register", "username of 32", register(email, strings.Repeat("a", 32), password), nil},
		{"register", "username of 33", register(email, strings.Repeat("a", 33), password), []string{"username"}},
		{"register", "username with a dash", register(email, "a-sha", password), []string{"username"}},
		{"register", "username with a newline", register(email, "asha\n", password), []string{"username"}},
		{"register", "password of 7", register(email, username, "1234567"), []string{"password"}},
		{"register", "password of 8 characters", register(email, username, strings.Repeat("é", 8)), nil},
		{"register", "password of 128", register(email, username, strings.Repeat("é", 128)), nil},
		{"register", "password of 129", register(email, username, strings.Repeat("a", 129)), []string{"password"}},
		{"register", "password with a control character", register(email, username, "pass\tword"), []string{"password"}},
		{"register", "number", `{"email":1}`, []string{"email"}},
		{
			"register", "null display name",
			`{"email":"a@b.co","username":"asha","password":"password","display_name":null}`,
			[]string{"display_name"},
		},
		{
			"register", "blank display name",
			`{"email":"a@b.co","username":"asha","password":"password","display_name":"  \t "}`,
			[]string{"display_name"},
		},
		{"login", "email identifier", login("A@B.co", "x"), nil},
		{"login", "empty", login("", ""), []string{"identifier", "password"}},
		{"login", "bad identifier", login("a b", "x"), []string{"identifier"}},
		{"login", "long password", login("asha", strings.Repeat("a", 129)), []string{"password"}},
		{"refresh", "empty object", `{}`, []string{"refresh_token"}},
		{"refresh", "42 characters", token(refreshValue[1:]), []string{"refresh_token"}},
		{"refresh", "44 characters", token(refreshValue + "a"), []string{"refresh_token"}},
		{"refresh", "bad character", token("+" + refreshValue[1:]), []string{"refresh_token"}},
		{"logout", "malformed token", token("nonsense"), []string{"refresh_token"}},
		{"updateMe", "empty object", `{}`, []string{"body"}},
		{"updateMe", "only nulls", `{"username":null,"email":null}`, []string{"email", "username"}},
		{"updateMe", "all fields", `{"email":"a@b.co","username":"asha","display_name":"A"}`, nil},
		{
			"updateMe", "empty values", `{"email":"","username":"","display_name":""}`,
			[]string{"email", "username", "display_name"},
		},
		{
			"updateMe", "display name of 64 and spaces",
			`{"display_name":"  ` + strings.Repeat("é", 64) + `  "}`, nil,
		},
		{
			"updateMe", "display name of 65", `{"display_name":"` + strings.Repeat("a", 65) + `"}`,
			[]string{"display_name"},
		},
		{"changePassword", "empty object", `{}`, []string{"current_password", "new_password"}},
		{"changePassword", "short new password", change("x", "short"), []string{"new_password"}},
		{
			"changePassword", "long current password", change(strings.Repeat("a", 129), "password"),
			[]string{"current_password"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.operation+"/"+tt.name, func(t *testing.T) {
			f := newFixture(t)
			op := operationNamed(t, tt.operation)
			w := f.call(op, tt.body)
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

func TestDisplayNameIsTrimmed(t *testing.T) {
	f := newFixture(t)
	for _, tt := range []struct {
		operation, body string
		got             func() *string
	}{
		{
			"register", `{"email":"a@b.co","username":"asha","password":"password","display_name":" \n Asha Rao\u00a0"}`,
			func() *string { return f.svc.register.DisplayName },
		},
		{
			"updateMe", `{"display_name":"\t Asha Rao  "}`,
			func() *string { return f.svc.update.DisplayName },
		},
	} {
		op := operationNamed(t, tt.operation)
		if w := f.call(op, tt.body); w.Code != op.status {
			t.Fatalf("%s: status = %d (%s)", tt.operation, w.Code, w.Body)
		}
		if got := tt.got(); got == nil || *got != "Asha Rao" {
			t.Errorf("%s: display name = %v", tt.operation, got)
		}
	}
}

func TestJWKS(t *testing.T) {
	f := newFixture(t)
	w := f.do("GET", "/api/v1/auth/.well-known/jwks.json", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("status = %d, headers = %v", w.Code, w.Header())
	}
	var got authn.JWKSet
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Keys, f.svc.jwks.Keys) {
		t.Errorf("keys = %+v, want %+v", got.Keys, f.svc.jwks.Keys)
	}
	if len(f.limiter.keys) != 0 {
		t.Error("JWKS is limited per user")
	}
}

func TestDocs(t *testing.T) {
	f := newFixture(t)
	for path, want := range map[string]string{
		"/docs/auth/":          "swagger-ui",
		"/docs/auth/auth.yaml": "Todo-Golang auth API",
	} {
		w := f.do("GET", path, "")
		body, _ := io.ReadAll(w.Body)
		if w.Code != 200 || !strings.Contains(string(body), want) {
			t.Errorf("GET %s: status = %d", path, w.Code)
		}
	}
	w := f.do("GET", "/docs/auth", "")
	if w.Code != 301 || w.Header().Get("Location") != "auth/" {
		t.Errorf("GET /docs/auth: status = %d, headers = %v", w.Code, w.Header())
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/nothing", "/api/v1/auth/nothing", "/healthz", "/metrics"} {
		wantError(t, f.do("GET", path, ""), 404, apperr.CodeNotFound)
	}
	w := f.do("DELETE", "/api/v1/auth/me", "")
	wantError(t, w, 405, apperr.CodeMethodNotAllowed)
	if got := w.Header().Get("Allow"); got != "GET, HEAD, PATCH" {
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
	valid := Options{
		Verifier: v, Revocations: &fakeRevocations{}, APILimiter: &fakeLimiter{}, RPS: 1, Burst: 1,
		RegisterLimiter: &fakeLimiter{}, RefreshLimiter: &fakeLimiter{},
		RegisterIPPerMin: 1, RefreshIPPerMin: 1,
	}
	for name, change := range map[string]func(*Options){
		"verifier":         func(o *Options) { o.Verifier = nil },
		"revocations":      func(o *Options) { o.Revocations = nil },
		"register limiter": func(o *Options) { o.RegisterLimiter = nil },
		"refresh limiter":  func(o *Options) { o.RefreshLimiter = nil },
		"register rate":    func(o *Options) { o.RegisterIPPerMin = 0 },
		"refresh rate":     func(o *Options) { o.RefreshIPPerMin = 0 },
		"limiter":          func(o *Options) { o.APILimiter = nil },
		"rps":              func(o *Options) { o.RPS = 0 },
		"burst":            func(o *Options) { o.Burst = 0 },
	} {
		opts := valid
		change(&opts)
		if _, err := NewHandler(endpoint.AuthEndpoints{}, opts); err == nil {
			t.Errorf("no error without %s", name)
		}
	}
}
