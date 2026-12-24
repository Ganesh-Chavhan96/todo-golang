package authclient_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/authclient"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const token = "test-service-token"

// fakeUsers answers with err if it is set. It knows every ID that doesn't start
// with "unknown".
type fakeUsers struct {
	authv1.UnimplementedUserServiceServer

	err   error
	block bool          // wait until the call ends
	begun chan struct{} // receives when a blocked call starts

	mu      sync.Mutex
	auth    []string
	batches [][]string
}

func (f *fakeUsers) handle(ctx context.Context) error {
	md, _ := metadata.FromIncomingContext(ctx)
	f.mu.Lock()
	f.auth = append(f.auth, md.Get("authorization")...)
	f.mu.Unlock()
	if f.block {
		if f.begun != nil {
			f.begun <- struct{}{}
		}
		<-ctx.Done()
		return status.FromContextError(ctx.Err()).Err()
	}
	return f.err
}

func (f *fakeUsers) LookupUser(ctx context.Context, req *authv1.LookupUserRequest) (*authv1.LookupUserResponse, error) {
	if err := f.handle(ctx); err != nil {
		return nil, err
	}
	name := req.GetEmail() + req.GetUsername()
	return &authv1.LookupUserResponse{User: &authv1.User{Id: "id-1", Username: name, DisplayName: "Name"}}, nil
}

func (f *fakeUsers) BatchGetUsers(ctx context.Context, req *authv1.BatchGetUsersRequest) (*authv1.BatchGetUsersResponse, error) {
	if err := f.handle(ctx); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.batches = append(f.batches, req.GetUserIds())
	f.mu.Unlock()
	resp := &authv1.BatchGetUsersResponse{}
	for _, id := range req.GetUserIds() {
		if !strings.HasPrefix(id, "unknown") {
			resp.Users = append(resp.Users, &authv1.User{Id: id, Username: "u-" + id})
		}
	}
	return resp, nil
}

func newClient(t *testing.T, f *fakeUsers, cfg authclient.Config) *authclient.Client {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	authv1.RegisterUserServiceServer(server, f)
	served := make(chan error, 1)
	go func() { served <- server.Serve(lis) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-served; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("serve: %v", err)
		}
	})

	cfg.Token = token
	client, err := authclient.New("passthrough:///bufnet", cfg,
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return client
}

func wantUnavailable(t *testing.T, err error) {
	t.Helper()
	if e, ok := errors.AsType[*apperr.Error](err); !ok || e.Code != apperr.CodeUnavailable {
		t.Errorf("err = %v, want unavailable", err)
	}
}

func TestNewRejectsEmptyToken(t *testing.T) {
	if c, err := authclient.New("passthrough:///bufnet", authclient.Config{}); err == nil {
		_ = c.Close()
		t.Fatal("New with an empty token succeeded")
	}
}

func TestConfigRedactsToken(t *testing.T) {
	cfg := authclient.Config{Token: token, Timeout: time.Second}
	for _, v := range []any{cfg, &cfg, struct{ C authclient.Config }{cfg}} {
		var out bytes.Buffer
		fmt.Fprintf(&out, "%v %+v %#v %s\n", v, v, v, v)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "config", v)
		if strings.Contains(out.String(), token) {
			t.Errorf("%T shows the token: %s", v, out.String())
		}
	}
	if s := cfg.String(); !strings.Contains(s, "[REDACTED]") || !strings.Contains(s, "timeout=1s") {
		t.Errorf("String() = %s", s)
	}
}

// net/http reads the proxy variables once per process, so the call is made in a
// child process that starts with HTTPS_PROXY set.
func TestIgnoresProxy(t *testing.T) {
	if os.Getenv("AUTHCLIENT_PROXY_CHILD") != "" {
		// The host is not loopback, which is never proxied, and doesn't resolve.
		client, err := authclient.New("dns:///auth.invalid:9091",
			authclient.Config{Token: token, Timeout: time.Second})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer func() { _ = client.Close() }()
		_, err = client.Lookup(t.Context(), "", "ann")
		wantUnavailable(t, err)
		return
	}

	proxy, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var used atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := proxy.Accept()
			if err != nil {
				return
			}
			used.Store(true)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = proxy.Close()
		<-done
	})

	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestIgnoresProxy$") //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), "AUTHCLIENT_PROXY_CHILD=1",
		"HTTPS_PROXY=http://"+proxy.Addr().String(), "NO_PROXY=", "no_proxy=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v: %s", err, out)
	}
	if used.Load() {
		t.Error("the client connected to the proxy")
	}
}

func TestLookup(t *testing.T) {
	f := &fakeUsers{}
	client := newClient(t, f, authclient.Config{Tracing: true})

	for _, in := range []struct{ email, username string }{{email: "a@b.co"}, {username: "ann"}} {
		got, err := client.Lookup(t.Context(), in.email, in.username)
		want := model.UserSummary{ID: "id-1", Username: in.email + in.username, DisplayName: "Name"}
		if err != nil || got != want {
			t.Errorf("Lookup(%q, %q) = %+v, %v; want %+v", in.email, in.username, got, err, want)
		}
	}
	if want := []string{"Bearer " + token, "Bearer " + token}; !slices.Equal(f.auth, want) {
		t.Errorf("authorization = %q, want %q", f.auth, want)
	}
	for _, in := range []struct{ email, username string }{{}, {"a@b.co", "ann"}} {
		if _, err := client.Lookup(t.Context(), in.email, in.username); !errors.Is(err, model.ErrUserNotFound) {
			t.Errorf("Lookup(%q, %q) err = %v, want ErrUserNotFound", in.email, in.username, err)
		}
	}
	if len(f.auth) != 2 {
		t.Errorf("an invalid lookup made a call: %d calls", len(f.auth))
	}
}

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		code     codes.Code
		notFound bool
		logged   bool
	}{
		{code: codes.NotFound, notFound: true},
		{code: codes.InvalidArgument, notFound: true},
		{code: codes.DeadlineExceeded},
		{code: codes.Unavailable},
		{code: codes.Unauthenticated, logged: true},
		{code: codes.Internal},
		{code: codes.ResourceExhausted},
		{code: codes.Canceled},
		{code: codes.PermissionDenied},
		{code: codes.Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.code.String(), func(t *testing.T) {
			var logs bytes.Buffer
			client := newClient(t, &fakeUsers{err: status.Error(tt.code, "boom")},
				authclient.Config{Logger: slog.New(slog.NewTextHandler(&logs, nil))})

			_, lookupErr := client.Lookup(t.Context(), "", "ann")
			users, batchErr := client.BatchGet(t.Context(), []string{"1"})
			if users != nil {
				t.Errorf("BatchGet users = %v, want nil", users)
			}
			for _, err := range []error{lookupErr, batchErr} {
				if !tt.notFound {
					wantUnavailable(t, err)
				} else if !errors.Is(err, model.ErrUserNotFound) {
					t.Errorf("err = %v, want ErrUserNotFound", err)
				}
			}
			if got := strings.Contains(logs.String(), "level=ERROR"); got != tt.logged {
				t.Errorf("logged = %v, want %v: %s", got, tt.logged, logs.String())
			}
			if strings.Contains(logs.String(), token) {
				t.Error("the token was logged")
			}
		})
	}
}

func TestBatchGet(t *testing.T) {
	f := &fakeUsers{}
	client := newClient(t, f, authclient.Config{})

	users, err := client.BatchGet(t.Context(), nil)
	if err != nil || users == nil || len(users) != 0 || len(f.auth) != 0 {
		t.Fatalf("BatchGet(nil) = %v, %v with %d calls; want an empty map and no call", users, err, len(f.auth))
	}

	ids := []string{"unknown"}
	for i := range 249 {
		ids = append(ids, fmt.Sprint(i))
	}
	users, err = client.BatchGet(t.Context(), append(ids, ids...))
	if err != nil {
		t.Fatalf("BatchGet: %v", err)
	}
	if len(users) != 249 || users["248"].Username != "u-248" {
		t.Errorf("got %d users, want 249", len(users))
	}
	if _, ok := users["unknown"]; ok {
		t.Error("an unknown ID is in the map")
	}
	var sizes []int
	for _, b := range f.batches {
		sizes = append(sizes, len(b))
	}
	if !slices.Equal(sizes, []int{100, 100, 50}) {
		t.Errorf("batch sizes = %v, want [100 100 50]", sizes)
	}
}

func TestTimeout(t *testing.T) {
	client := newClient(t, &fakeUsers{block: true}, authclient.Config{Timeout: 50 * time.Millisecond})

	_, err := client.Lookup(t.Context(), "", "ann")
	wantUnavailable(t, err)
	_, err = client.BatchGet(t.Context(), []string{"1"})
	wantUnavailable(t, err)
}

func TestCallerCancel(t *testing.T) {
	f := &fakeUsers{block: true, begun: make(chan struct{}, 1)}
	client := newClient(t, f, authclient.Config{Timeout: time.Minute})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		<-f.begun
		cancel()
	}()

	if _, err := client.Lookup(ctx, "", "ann"); !errors.Is(err, context.Canceled) {
		t.Errorf("Lookup err = %v, want context.Canceled", err)
	}
	if _, err := client.BatchGet(ctx, []string{"1"}); !errors.Is(err, context.Canceled) {
		t.Errorf("BatchGet err = %v, want context.Canceled", err)
	}
}
