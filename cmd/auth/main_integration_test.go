//go:build integration

package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/httpx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
)

const grpcToken = "integration-test-token-integration-test-token"

// buffer is a log destination that the servers write to while the test reads.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

type instance struct {
	url      string
	grpcAddr string
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// start runs the service until the test ends, and checks that it stops cleanly.
func start(t *testing.T, valkeyAddr string, overrides ...string) instance {
	t.Helper()
	dir := t.TempDir()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "jwt_private.pem")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}

	httpAddr, grpcAddr := freeAddr(t), freeAddr(t)
	vars := map[string]string{
		"HTTP_ADDR":            httpAddr,
		"GRPC_ADDR":            grpcAddr,
		"DB_PATH":              filepath.Join(dir, "auth.db"),
		"VALKEY_ADDR":          valkeyAddr,
		"JWT_PRIVATE_KEY_FILE": keyFile,
		"INTERNAL_GRPC_TOKEN":  grpcToken,
		// Other runs share the bucket of 127.0.0.1.
		"RL_LOGIN_IP_PER_MIN":    "1000000",
		"RL_REGISTER_IP_PER_MIN": "1000000",
		"RL_REFRESH_IP_PER_MIN":  "1000000",
	}

	for i := 0; i+1 < len(overrides); i += 2 {
		vars[overrides[i]] = overrides[i+1]
	}

	ctx, cancel := context.WithCancel(context.Background())
	logs := &buffer{}
	done := make(chan error, 1)
	go func() { done <- run(ctx, nil, env(vars), logs) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("run = %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Error("run didn't stop")
		}
		if t.Failed() {
			t.Log(logs.String())
		}
	})

	in := instance{url: "http://" + httpAddr, grpcAddr: grpcAddr}
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if err := run(ctx, []string{"healthcheck"}, env(vars), io.Discard); err == nil {
			return in
		}
		select {
		case err := <-done:
			done <- err
			t.Fatalf("run ended early: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the service didn't start")
		}
	}
}

// call sends a request, checks the status and returns the headers and the body.
func (in instance) call(t *testing.T, method, path, access string, body any, want int) (http.Header, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, in.url+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	var decoded map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("%s %s: body is not JSON: %s", method, path, raw)
		}
	}
	return resp.Header, decoded
}

func field(t *testing.T, body map[string]any, name string) string {
	t.Helper()
	v, ok := body[name].(string)
	if !ok || v == "" {
		t.Fatalf("no %q in the response", name)
	}
	return v
}

// register creates a user with a new name and returns its login body.
func (in instance) register(t *testing.T) map[string]string {
	t.Helper()
	name := "it_" + strings.ToLower(rand.Text()[:16])
	password := rand.Text()
	in.call(t, http.MethodPost, "/api/v1/auth/register", "",
		map[string]string{"email": name + "@example.com", "username": name, "password": password}, http.StatusCreated)
	return map[string]string{"identifier": name, "password": password}
}

func valkeyAddr() string { return cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379") }

func TestService(t *testing.T) {
	in := start(t, valkeyAddr())

	in.call(t, http.MethodGet, "/healthz", "", nil, http.StatusOK)
	in.call(t, http.MethodGet, "/readyz", "", nil, http.StatusOK)
	_, body := in.call(t, http.MethodGet, "/nowhere", "", nil, http.StatusNotFound)
	if body["error"] == nil {
		t.Errorf("unknown path body = %v", body)
	}
	header, _ := in.call(t, http.MethodPost, "/healthz", "", nil, http.StatusMethodNotAllowed)
	if header.Get("Allow") == "" {
		t.Error("no Allow header")
	}
	in.call(t, http.MethodGet, "/api/v1/auth/login", "", nil, http.StatusMethodNotAllowed)

	login := in.register(t)
	header, tokens := in.call(t, http.MethodPost, "/api/v1/auth/login", "", login, http.StatusOK)
	for _, name := range []string{"RateLimit-Limit", "RateLimit-Remaining", "RateLimit-Reset"} {
		if header.Get(name) == "" {
			t.Errorf("login has no %s header", name)
		}
	}
	access, refresh := field(t, tokens, "access_token"), field(t, tokens, "refresh_token")
	_, me := in.call(t, http.MethodGet, "/api/v1/auth/me", access, nil, http.StatusOK)
	userID := field(t, me, "id")

	_, next := in.call(t, http.MethodPost, "/api/v1/auth/refresh", "",
		map[string]string{"refresh_token": refresh}, http.StatusOK)
	in.call(t, http.MethodPost, "/api/v1/auth/refresh", "",
		map[string]string{"refresh_token": refresh}, http.StatusUnauthorized)

	// The reuse ended that session, so sign in again.
	in.call(t, http.MethodGet, "/api/v1/auth/me", field(t, next, "access_token"), nil, http.StatusUnauthorized)
	_, next = in.call(t, http.MethodPost, "/api/v1/auth/login", "", login, http.StatusOK)

	access = field(t, next, "access_token")
	in.call(t, http.MethodPost, "/api/v1/auth/logout", access,
		map[string]string{"refresh_token": field(t, next, "refresh_token")}, http.StatusNoContent)
	in.call(t, http.MethodGet, "/api/v1/auth/me", access, nil, http.StatusUnauthorized)

	conn, err := grpc.NewClient(in.grpcAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := authv1.NewUserServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err = client.GetUser(ctx, &authv1.GetUserRequest{UserId: userID})
	if status.Code(err) != codes.Unauthenticated {
		t.Errorf("GetUser without a token = %v, want Unauthenticated", err)
	}
	resp, err := client.GetUser(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+grpcToken),
		&authv1.GetUserRequest{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.GetUser().GetId(); got != userID {
		t.Errorf("GetUser ID = %q, want %q", got, userID)
	}
}

// protectedBy is a handler behind the authentication of the todo service: it
// verifies with the public key alone and reads the revocations in Valkey.
func (in instance) protectedBy(t *testing.T) http.Handler {
	t.Helper()
	_, body := in.call(t, http.MethodGet, "/api/v1/auth/.well-known/jwks.json", "", nil, http.StatusOK)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var set authn.JWKSet
	if err := json.Unmarshal(raw, &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("JWKS = %s, %v", raw, err)
	}
	public, err := base64.RawURLEncoding.DecodeString(set.Keys[0].X)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := authn.NewVerifier(public, authn.VerifierOptions{})
	if err != nil {
		t.Fatal(err)
	}
	vk, err := valkeyx.New(t.Context(), valkeyAddr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vk.Close)
	return authn.Middleware(verifier, authn.NewValkeyRevocations(vk), httpx.WriteError)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
}

func status200(t *testing.T, h http.Handler, access string) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+access)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	in := start(t, valkeyAddr())
	elsewhere := in.protectedBy(t)
	login := in.register(t)
	signIn := func() (string, string) {
		_, tokens := in.call(t, http.MethodPost, "/api/v1/auth/login", "", login, http.StatusOK)
		return field(t, tokens, "access_token"), field(t, tokens, "refresh_token")
	}
	current, _ := signIn()
	other, otherRefresh := signIn()
	if got := status200(t, elsewhere, other); got != http.StatusOK {
		t.Fatalf("before the change = %d", got)
	}

	in.call(t, http.MethodPost, "/api/v1/auth/me/password", current,
		map[string]string{"current_password": login["password"], "new_password": rand.Text()}, http.StatusNoContent)

	in.call(t, http.MethodGet, "/api/v1/auth/me", other, nil, http.StatusUnauthorized)
	in.call(t, http.MethodPost, "/api/v1/auth/refresh", "",
		map[string]string{"refresh_token": otherRefresh}, http.StatusUnauthorized)
	in.call(t, http.MethodGet, "/api/v1/auth/me", current, nil, http.StatusOK)
	if got := status200(t, elsewhere, other); got != http.StatusUnauthorized {
		t.Errorf("another service, revoked session = %d, want 401", got)
	}
	if got := status200(t, elsewhere, current); got != http.StatusOK {
		t.Errorf("another service, current session = %d, want 200", got)
	}
}

func TestLogoutAndReuseRevokeTheSession(t *testing.T) {
	in := start(t, valkeyAddr())
	elsewhere := in.protectedBy(t)
	login := in.register(t)
	// rotated returns an earlier access token of a new session, and the current
	// one with its refresh token, and the replaced refresh token.
	rotated := func() (earlier, access, refresh, replaced string) {
		_, first := in.call(t, http.MethodPost, "/api/v1/auth/login", "", login, http.StatusOK)
		replaced = field(t, first, "refresh_token")
		_, next := in.call(t, http.MethodPost, "/api/v1/auth/refresh", "",
			map[string]string{"refresh_token": replaced}, http.StatusOK)
		earlier = field(t, first, "access_token")
		if got := status200(t, elsewhere, earlier); got != http.StatusOK {
			t.Fatalf("a new session = %d", got)
		}
		return earlier, field(t, next, "access_token"), field(t, next, "refresh_token"), replaced
	}

	earlier, access, refresh, _ := rotated()
	in.call(t, http.MethodPost, "/api/v1/auth/logout", access,
		map[string]string{"refresh_token": refresh}, http.StatusNoContent)
	if got := status200(t, elsewhere, earlier); got != http.StatusUnauthorized {
		t.Errorf("another service, after logout = %d, want 401", got)
	}

	// The refresh token in the body belongs to another session than the access token.
	_, access, _, _ = rotated()
	_, otherAccess, otherRefresh, _ := rotated()
	in.call(t, http.MethodPost, "/api/v1/auth/logout", access,
		map[string]string{"refresh_token": otherRefresh}, http.StatusNoContent)
	if got := status200(t, elsewhere, otherAccess); got != http.StatusUnauthorized {
		t.Errorf("another service, other session after logout = %d, want 401", got)
	}

	earlier, access, _, replaced := rotated()
	in.call(t, http.MethodPost, "/api/v1/auth/refresh", "",
		map[string]string{"refresh_token": replaced}, http.StatusUnauthorized)
	for _, token := range []string{earlier, access} {
		if got := status200(t, elsewhere, token); got != http.StatusUnauthorized {
			t.Errorf("another service, after reuse = %d, want 401", got)
		}
	}
}

func TestRegisterAndRefreshRateLimits(t *testing.T) {
	in := start(t, valkeyAddr(),
		"RL_REGISTER_IP_PER_MIN", "1", "RL_REFRESH_IP_PER_MIN", "1", "TRUSTED_PROXIES", "127.0.0.0/8")
	// An address of its own, so that no other run has used its buckets.
	var b [2]byte
	_, _ = rand.Read(b[:])
	address := fmt.Sprintf("10.%d.%d.1", b[0], b[1])
	post := func(path, body string) (int, string) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, in.url+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", address)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Retry-After")
	}

	for _, path := range []string{"/api/v1/auth/register", "/api/v1/auth/refresh"} {
		if got, _ := post(path, "{}"); got != http.StatusBadRequest {
			t.Errorf("%s first = %d, want 400", path, got)
		}
		got, retryAfter := post(path, "{}")
		if got != http.StatusTooManyRequests || retryAfter == "" {
			t.Errorf("%s second = %d, Retry-After %q", path, got, retryAfter)
		}
	}
}

func TestServiceWithValkeyDown(t *testing.T) {
	// Nothing listens on a port that was just freed.
	in := start(t, freeAddr(t))

	_, body := in.call(t, http.MethodGet, "/readyz", "", nil, http.StatusServiceUnavailable)
	if raw, _ := json.Marshal(body); !strings.Contains(string(raw), `"field":"valkey"`) {
		t.Errorf("readyz = %s", raw)
	}

	// Rate limits fail open, so a user can still log in.
	_, tokens := in.call(t, http.MethodPost, "/api/v1/auth/login", "", in.register(t), http.StatusOK)
	in.call(t, http.MethodPost, "/api/v1/auth/logout", field(t, tokens, "access_token"),
		map[string]string{"refresh_token": field(t, tokens, "refresh_token")}, http.StatusServiceUnavailable)
}
