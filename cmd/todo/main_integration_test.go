//go:build integration

package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authendpoint "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	authmodel "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	authservice "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/service"
	authstore "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store"
	authmigrations "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store/migrations"
	authgrpc "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/transport/grpc"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/valkeyx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/authclient"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	grpcToken         = "integration-test-token-integration-test-token"
	previousGRPCToken = "previous-test-token-previous-test-token-1234"
	wrongGRPCToken    = "wrong-test-token-wrong-test-token-123456789"
)

func valkeyAddr() string { return cmp.Or(os.Getenv("VALKEY_ADDR"), "localhost:6379") }

// authServer is a real auth service, served over gRPC in this process.
type authServer struct {
	addr      string
	svc       *authservice.Service
	publicKey ed25519.PublicKey
}

// startAuth runs the gRPC API of auth until the test ends. It accepts grpcToken
// and previousGRPCToken.
func startAuth(t *testing.T) authServer {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close auth database: %v", err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, authmigrations.FS); err != nil {
		t.Fatal(err)
	}
	vk, err := valkeyx.New(t.Context(), valkeyAddr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vk.Close)

	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := authn.NewSigner(privateKey, authn.SignerOptions{TTL: 15 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := authservice.New(authservice.Deps{
		Store:     authstore.New(db),
		Signer:    signer,
		PublicKey: publicKey,
		Revoker:   authn.NewValkeyRevocations(vk),
		Limiter:   ratelimit.New(vk),
		// Other runs share the bucket of 127.0.0.1.
		LoginAcctPerMin: 1000000,
		LoginIPPerMin:   1000000,
		RefreshTTL:      time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	server, err := authgrpc.NewServer(authendpoint.MakeUserEndpoints(svc), authgrpc.ServerConfig{
		Token:         grpcToken,
		PreviousToken: previousGRPCToken,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- authgrpc.Serve(ctx, server, listener, 5*time.Second) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serve auth gRPC = %v", err)
		}
	})
	return authServer{addr: listener.Addr().String(), svc: svc, publicKey: publicKey}
}

// register creates a user with a new name and returns it with an access token.
func (a authServer) register(t *testing.T) (authmodel.User, string) {
	t.Helper()
	name := "it_" + strings.ToLower(rand.Text()[:16])
	password := rand.Text()
	user, err := a.svc.Register(t.Context(),
		authmodel.RegisterInput{Email: name + "@example.com", Username: name, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	tokens, _, err := a.svc.Login(t.Context(),
		authmodel.LoginInput{Identifier: name, Password: password, ClientIP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	return user, tokens.AccessToken
}

func newAuthClient(t *testing.T, addr, token string) *authclient.Client {
	t.Helper()
	client, err := authclient.New(addr, authclient.Config{Token: token, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close auth client: %v", err)
		}
	})
	return client
}

func TestAuthClient(t *testing.T) {
	auth := startAuth(t)
	user, _ := auth.register(t)
	want := model.UserSummary{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName}

	for _, tt := range []struct {
		name  string
		token string
	}{
		{"current token", grpcToken},
		{"previous token", previousGRPCToken},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newAuthClient(t, auth.addr, tt.token)
			for _, id := range []struct{ email, username string }{
				{email: user.Email},
				{username: user.Username},
			} {
				got, err := client.Lookup(t.Context(), id.email, id.username)
				if err != nil || got != want {
					t.Errorf("Lookup(%q, %q) = %+v, %v, want %+v", id.email, id.username, got, err, want)
				}
			}
			users, err := client.BatchGet(t.Context(), []string{user.ID})
			if err != nil || users[user.ID] != want {
				t.Errorf("BatchGet = %+v, %v, want %+v", users, err, want)
			}
		})
	}

	t.Run("wrong token", func(t *testing.T) {
		_, err := newAuthClient(t, auth.addr, wrongGRPCToken).Lookup(t.Context(), "", user.Username)
		// The caller sees unavailable, and the cause keeps the status of auth.
		e, ok := errors.AsType[*apperr.Error](err)
		if !ok || e.Code != apperr.CodeUnavailable {
			t.Fatalf("Lookup = %v, want unavailable", err)
		}
		if code := status.Code(e.Err); code != codes.Unauthenticated {
			t.Errorf("cause = %v, want Unauthenticated", code)
		}
	})
}

// buffer is a log destination that the server writes to while the test reads.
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

type instance struct{ url string }

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// start runs the todo service against auth until the test ends, and checks that
// it stops cleanly.
func start(t *testing.T, auth authServer, valkeyAddr string) instance {
	t.Helper()
	dir := t.TempDir()
	der, err := x509.MarshalPKIXPublicKey(auth.publicKey)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "jwt_public.pem")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}

	httpAddr := freeAddr(t)
	vars := map[string]string{
		"HTTP_ADDR":            httpAddr,
		"DB_PATH":              filepath.Join(dir, "todo.db"),
		"VALKEY_ADDR":          valkeyAddr,
		"AUTH_GRPC_ADDR":       auth.addr,
		"JWT_PUBLIC_KEY_FILE":  keyFile,
		"INTERNAL_GRPC_TOKEN":  grpcToken,
		"CURSOR_HMAC_KEYS":     "v1:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
		"SQS_QUEUE_URL":        "http://localhost:9324/000000000000/todo-events.fifo",
		"AWS_ENDPOINT_URL_SQS": cmp.Or(os.Getenv("AWS_ENDPOINT_URL_SQS"), "http://localhost:9324"),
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

	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if err := run(ctx, []string{"healthcheck"}, env(vars), io.Discard); err == nil {
			return instance{url: "http://" + httpAddr}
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

// call sends a request, checks the status and returns the body.
func (in instance) call(t *testing.T, method, path, access string, body any, want int) string {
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
	return string(raw)
}

func TestService(t *testing.T) {
	auth := startAuth(t)
	in := start(t, auth, valkeyAddr())
	_, owner := auth.register(t)
	invitee, access := auth.register(t)

	in.call(t, http.MethodGet, "/healthz", "", nil, http.StatusOK)
	in.call(t, http.MethodGet, "/readyz", "", nil, http.StatusOK)
	in.call(t, http.MethodGet, "/metrics", "", nil, http.StatusOK)
	in.call(t, http.MethodGet, "/docs/todo/", "", nil, http.StatusOK)
	in.call(t, http.MethodGet, "/nowhere", "", nil, http.StatusNotFound)
	in.call(t, http.MethodGet, "/api/v1/projects", "", nil, http.StatusUnauthorized)
	in.call(t, http.MethodGet, "/api/v1/projects", owner, nil, http.StatusOK)

	var project struct {
		ID string `json:"id"`
	}
	created := in.call(t, http.MethodPost, "/api/v1/projects", owner,
		map[string]string{"name": "Integration"}, http.StatusCreated)
	if err := json.Unmarshal([]byte(created), &project); err != nil {
		t.Fatal(err)
	}

	// Inviting looks the user up in auth over gRPC.
	invitation := in.call(t, http.MethodPost, "/api/v1/projects/"+project.ID+"/invitations", owner,
		map[string]string{"identifier": invitee.Username}, http.StatusCreated)
	if !strings.Contains(invitation, invitee.ID) {
		t.Errorf("invitation = %s, want the invitee %s", invitation, invitee.ID)
	}
	if list := in.call(t, http.MethodGet, "/api/v1/invitations", access, nil, http.StatusOK); !strings.Contains(list, project.ID) {
		t.Errorf("invitations = %s, want one of project %s", list, project.ID)
	}
}

func TestServiceWithValkeyDown(t *testing.T) {
	auth := startAuth(t)
	// Nothing listens on a port that was just freed.
	in := start(t, auth, freeAddr(t))
	_, access := auth.register(t)

	body := in.call(t, http.MethodGet, "/readyz", "", nil, http.StatusServiceUnavailable)
	if !strings.Contains(body, `"field":"valkey"`) {
		t.Errorf("readyz = %s", body)
	}
	// Revocation checks fail closed.
	in.call(t, http.MethodGet, "/api/v1/projects", access, nil, http.StatusServiceUnavailable)
}
