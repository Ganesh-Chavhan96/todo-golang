package httptransport

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

func TestSuccessBodyValues(t *testing.T) {
	user := map[string]any{
		"id": userID, "email": "asha@example.com", "username": "asha", "display_name": "Asha Rao",
		"created_at": "2026-12-23T10:00:00Z", "updated_at": "2026-12-23T10:00:00Z",
	}
	tokens := map[string]any{
		"access_token": "a.b.c", "token_type": "Bearer", "expires_in": float64(900),
		"refresh_token": refreshValue, "refresh_expires_in": float64(604800),
	}
	for name, want := range map[string]map[string]any{
		"register": user, "me": user, "updateMe": user, "login": tokens, "refresh": tokens,
	} {
		f := newFixture(t)
		op := operationNamed(t, name)
		if got := decodeObject(t, f.call(op, op.body)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: body = %v, want %v", name, got, want)
		}
	}
	f := newFixture(t)
	k := f.svc.jwks.Keys[0]
	want := map[string]any{"keys": []any{map[string]any{
		"kty": "OKP", "crv": "Ed25519", "x": k.X, "kid": k.Kid, "use": "sig", "alg": "EdDSA",
	}}}
	got := decodeObject(t, f.do("GET", "/api/v1/auth/.well-known/jwks.json", "", "Authorization", "Bearer junk"))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("jwks = %v, want %v", got, want)
	}
}

func TestWrongContentType(t *testing.T) {
	for _, op := range operations {
		if op.body == "" {
			continue
		}
		f := newFixture(t)
		for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", "application/xml"} {
			header := []string{"Content-Type", ct}
			if op.protected {
				header = append(header, "Authorization", "Bearer "+f.token)
			}
			wantError(t, f.do(op.method, op.path, op.body, header...),
				400, apperr.CodeValidationFailed, "Content-Type")
		}
		if f.svc.calls != 0 {
			t.Errorf("%s: the service was called", op.name)
		}
	}
}

// Errors of an authenticated route keep the RateLimit-* headers, and a 503 of
// the service passes through on every operation.
func TestServiceUnavailableEverywhere(t *testing.T) {
	for _, op := range operations {
		f := newFixture(t)
		f.svc.err = apperr.Unavailable("try again later")
		w := f.call(op, op.body)
		wantError(t, w, 503, apperr.CodeUnavailable)
		want := ""
		if op.protected {
			want = "40"
		}
		if got := w.Header().Get("RateLimit-Limit"); got != want {
			t.Errorf("%s: RateLimit-Limit = %q, want %q", op.name, got, want)
		}
	}
}

func TestProtectedValidationErrorHasRateLimitHeaders(t *testing.T) {
	f := newFixture(t)
	w := f.call(operationNamed(t, "updateMe"), `{}`)
	wantError(t, w, 400, apperr.CodeValidationFailed, "body")
	if w.Header().Get("RateLimit-Remaining") != "39" {
		t.Errorf("headers = %v", w.Header())
	}
}

func TestMoreRejectedTokens(t *testing.T) {
	f := newFixture(t)
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(opts authn.SignerOptions) string {
		s, err := authn.NewSigner(priv, opts)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := s.Sign(userID, "session-1")
		if err != nil {
			t.Fatal(err)
		}
		return tok.Token
	}
	past := func() time.Time { return time.Now().Add(-time.Hour) }
	for name, header := range map[string]string{
		"other key":    "Bearer " + sign(authn.SignerOptions{TTL: time.Minute}),
		"expired":      "Bearer " + sign(authn.SignerOptions{TTL: time.Minute, Now: past}),
		"basic scheme": "Basic " + f.token,
		"bare token":   f.token,
	} {
		w := f.do("GET", "/api/v1/auth/me", "", "Authorization", header)
		if w.Code != 401 {
			t.Errorf("%s: status = %d", name, w.Code)
		}
	}
	if f.svc.calls != 0 {
		t.Error("the service was called")
	}
}

func TestMoreBoundaries(t *testing.T) {
	reg := func(username, password, displayName string) string {
		return `{"email":"a@b.co","username":"` + username + `","password":"` + password +
			`","display_name":"` + displayName + `"}`
	}
	login := func(identifier, password string) string {
		return `{"identifier":"` + identifier + `","password":"` + password + `"}`
	}
	a := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		operation, body string
		fields          []string
	}{
		{"register", reg("abc", a(8), "A"), nil},
		{"register", reg("asha", a(8), a(64)), nil},
		{"register", reg("asha", a(8), a(65)), []string{"display_name"}},
		{"register", reg("asha", a(8), ""), []string{"display_name"}},
		{"register", reg("asha", `pass\u007fword`, "A"), []string{"password"}},
		{"register", reg("asha", `pass\u0000word`, "A"), []string{"password"}},
		{"login", login("ab", "x"), []string{"identifier"}},
		{"login", login("abc", "x"), nil},
		{"login", login(a(32), "x"), nil},
		{"login", login(a(33), "x"), []string{"identifier"}},
		{"login", login(a(249)+"@b.co", a(128)), nil},
		{"login", login(a(250)+"@b.co", "x"), []string{"identifier"}},
		{"updateMe", `{"email":"a@b"}`, []string{"email"}},
		{"updateMe", `{"username":"ab"}`, []string{"username"}},
		{"changePassword", `{"current_password":"` + a(128) + `","new_password":"` + a(128) + `"}`, nil},
		{"changePassword", `{"current_password":"x","new_password":"` + a(129) + `"}`, []string{"new_password"}},
	}
	for _, tt := range tests {
		f := newFixture(t)
		op := operationNamed(t, tt.operation)
		w := f.call(op, tt.body)
		if tt.fields != nil {
			wantError(t, w, 400, apperr.CodeValidationFailed, tt.fields...)
		} else if w.Code != op.status {
			t.Errorf("%s %s: status = %d (%s)", tt.operation, tt.body, w.Code, w.Body)
		}
	}
}

func TestLoginClientIPBehindTrustedProxy(t *testing.T) {
	metrics, err := httpx.NewMetrics(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		trusted []netip.Prefix
		want    string
	}{
		{nil, "192.0.2.1"},
		{[]netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}, "203.0.113.9"},
	} {
		f := newFixture(t)
		h := httpx.AccessLog(slog.New(slog.DiscardHandler), metrics, tt.trusted)(f.handler)
		op := operationNamed(t, "login")
		r := httptest.NewRequest(op.method, op.path, strings.NewReader(op.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if f.svc.login.ClientIP != tt.want {
			t.Errorf("ClientIP = %q, want %q", f.svc.login.ClientIP, tt.want)
		}
	}
}

func TestLoginValidationErrorHasNoRateLimitHeaders(t *testing.T) {
	f := newFixture(t)
	f.svc.limit = ratelimit.Result{Evaluated: true, Allowed: true, Limit: 5}
	w := f.call(operationNamed(t, "login"), `{}`)
	wantError(t, w, 400, apperr.CodeValidationFailed, "identifier", "password")
	if w.Header().Get("RateLimit-Limit") != "" || len(f.limiter.keys) != 0 {
		t.Errorf("headers = %v", w.Header())
	}
}

func TestDocsServeTheSpecAndAssets(t *testing.T) {
	f := newFixture(t)
	if w := f.do("GET", "/docs/auth/auth.yaml", ""); w.Body.String() != string(openapi.AuthYAML) {
		t.Error("the served spec isn't api/openapi/auth.yaml")
	}
	if w := f.do("GET", "/docs/auth/swagger-ui-bundle.js", ""); w.Code != http.StatusOK || w.Body.Len() == 0 {
		t.Errorf("bundle: status = %d", w.Code)
	}
	wantError(t, f.do("POST", "/docs/auth/", ""), 405, apperr.CodeMethodNotAllowed)
	wantError(t, f.do("GET", "/api/v1/auth/login", ""), 405, apperr.CodeMethodNotAllowed)
}
