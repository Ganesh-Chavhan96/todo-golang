package grpc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

var (
	currentToken  = strings.Repeat("c", 43)
	previousToken = strings.Repeat("p", 43)
)

const (
	aliceID = "01890a5d-ac96-774b-bcce-b302099a8057"
	bobID   = "01890a5d-ac96-774b-bcce-b302099a8058"
)

var alice = model.User{
	ID:           aliceID,
	Email:        "alice@example.com",
	Username:     "alice",
	PasswordHash: "$argon2id$secret-hash",
	DisplayName:  "Alice",
	CreatedAt:    time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC),
	UpdatedAt:    time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
}

var bob = model.User{ID: bobID, Email: "bob@example.com", Username: "bob", DisplayName: "Bob", CreatedAt: alice.CreatedAt}

// fake is the Service. It records the arguments of the last lookup. The methods
// that the transport doesn't use panic.
type fake struct {
	model.Service

	// before runs first in every lookup, and its error is returned.
	before func(context.Context) error

	mu   sync.Mutex
	args []string
}

func (f *fake) record(ctx context.Context, args ...string) error {
	f.mu.Lock()
	f.args = args
	f.mu.Unlock()
	if f.before == nil {
		return nil
	}
	return f.before(ctx)
}

func (f *fake) lastArgs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.args
}

func (f *fake) GetUser(ctx context.Context, id string) (model.User, error) {
	return alice, f.record(ctx, id)
}

func (f *fake) LookupUser(ctx context.Context, email, username string) (model.User, error) {
	return alice, f.record(ctx, email, username)
}

func (f *fake) BatchGetUsers(ctx context.Context, ids []string) ([]model.User, error) {
	return []model.User{alice, bob}, f.record(ctx, ids...)
}

func newServer(t *testing.T, svc model.Service, cfg ServerConfig, opts ...grpc.ServerOption) *grpc.Server {
	t.Helper()
	if cfg.Token == "" {
		cfg.Token = currentToken
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	server, err := NewServer(endpoint.MakeUserEndpoints(svc), cfg, opts...)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
}

func dial(t *testing.T, lis *bufconn.Listener) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return conn
}

// connect serves svc until the test ends and returns a connection to it.
func connect(t *testing.T, svc model.Service, cfg ServerConfig) *grpc.ClientConn {
	t.Helper()
	return start(t, newServer(t, svc, cfg, grpc.WaitForHandlers(true)))
}

// start serves server until the test ends and returns a connection to it.
func start(t *testing.T, server *grpc.Server) *grpc.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, server, lis, 5*time.Second) }()
	// Cleanups run last first: the connection closes before the server stops.
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return dial(t, lis)
}

func withToken(ctx context.Context, token string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, authorizationKey, bearerPrefix+token)
}

func client(t *testing.T, svc model.Service) (authv1.UserServiceClient, context.Context) {
	t.Helper()
	return authv1.NewUserServiceClient(connect(t, svc, ServerConfig{})), withToken(t.Context(), currentToken)
}

func checkUser(t *testing.T, got *authv1.User, want model.User) {
	t.Helper()
	if got.GetId() != want.ID || got.GetEmail() != want.Email || got.GetUsername() != want.Username ||
		got.GetDisplayName() != want.DisplayName || !got.GetCreatedAt().AsTime().Equal(want.CreatedAt) {
		t.Errorf("user = %v, want %v", got, want.ID)
	}
	if strings.Contains(got.String(), "secret-hash") {
		t.Error("the response carries the password hash")
	}
}

func checkArgs(t *testing.T, svc *fake, want ...string) {
	t.Helper()
	if got := svc.lastArgs(); !slices.Equal(got, want) {
		t.Errorf("service arguments = %q, want %q", got, want)
	}
}

func checkCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Errorf("code = %v, want %v (error: %v)", got, want, err)
	}
}

func TestGetUser(t *testing.T) {
	t.Parallel()
	svc := &fake{}
	users, ctx := client(t, svc)

	// An uppercase ID reaches the service in the canonical form.
	for _, id := range []string{aliceID, strings.ToUpper(aliceID)} {
		resp, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: id})
		if err != nil {
			t.Fatalf("GetUser: %v", err)
		}
		checkUser(t, resp.GetUser(), alice)
		checkArgs(t, svc, aliceID)
	}
}

func byEmail(v string) *authv1.LookupUserRequest {
	return &authv1.LookupUserRequest{Identifier: &authv1.LookupUserRequest_Email{Email: v}}
}

func byUsername(v string) *authv1.LookupUserRequest {
	return &authv1.LookupUserRequest{Identifier: &authv1.LookupUserRequest_Username{Username: v}}
}

func TestLookupUser(t *testing.T) {
	t.Parallel()
	svc := &fake{}
	users, ctx := client(t, svc)
	longEmail := strings.Repeat("é", maxEmailLength)

	for _, tt := range []struct {
		req             *authv1.LookupUserRequest
		email, username string
	}{
		{req: byEmail("Alice@Example.com"), email: "Alice@Example.com"},
		{req: byEmail(longEmail), email: longEmail},
		{req: byUsername("ALICE"), username: "ALICE"},
		{req: byUsername("a_1"), username: "a_1"},
		{req: byUsername(strings.Repeat("a", 32)), username: strings.Repeat("a", 32)},
	} {
		resp, err := users.LookupUser(ctx, tt.req)
		if err != nil {
			t.Fatalf("LookupUser(%v): %v", tt.req, err)
		}
		checkUser(t, resp.GetUser(), alice)
		checkArgs(t, svc, tt.email, tt.username)
	}
}

func TestBatchGetUsers(t *testing.T) {
	t.Parallel()
	svc := &fake{}
	users, ctx := client(t, svc)

	for name, ids := range map[string][]string{
		"one":        {aliceID},
		"duplicates": {aliceID, bobID, aliceID},
		"maximum":    slices.Repeat([]string{aliceID}, maxBatchSize),
	} {
		resp, err := users.BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{UserIds: ids})
		if err != nil {
			t.Fatalf("%s: BatchGetUsers: %v", name, err)
		}
		if len(resp.GetUsers()) != 2 {
			t.Fatalf("%s: users = %d, want 2", name, len(resp.GetUsers()))
		}
		checkUser(t, resp.GetUsers()[0], alice)
		checkUser(t, resp.GetUsers()[1], bob)
		checkArgs(t, svc, ids...)
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()
	svc := &fake{before: func(context.Context) error { return errors.New("the service was called") }}
	users, ctx := client(t, svc)

	for name, id := range map[string]string{
		"empty":      "",
		"not a UUID": "alice",
		"no hyphens": strings.ReplaceAll(aliceID, "-", ""),
		"braces":     "{" + aliceID + "}",
		"URN":        "urn:uuid:" + aliceID,
		"bad digit":  "z" + aliceID[1:],
	} {
		t.Run("GetUser "+name, func(t *testing.T) {
			_, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: id})
			checkCode(t, err, codes.InvalidArgument)
		})
		t.Run("BatchGetUsers "+name, func(t *testing.T) {
			_, err := users.BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{UserIds: []string{aliceID, id}})
			checkCode(t, err, codes.InvalidArgument)
		})
	}
	for name, req := range map[string]*authv1.LookupUserRequest{
		"neither":            {},
		"empty email":        byEmail(""),
		"empty username":     byUsername(""),
		"long email":         byEmail(strings.Repeat("a", maxEmailLength+1)),
		"short username":     byUsername("ab"),
		"long username":      byUsername(strings.Repeat("a", 33)),
		"username character": byUsername("al-ice"),
	} {
		t.Run("LookupUser "+name, func(t *testing.T) {
			_, err := users.LookupUser(ctx, req)
			checkCode(t, err, codes.InvalidArgument)
		})
	}
	for name, ids := range map[string][]string{
		"no IDs":       nil,
		"too many IDs": slices.Repeat([]string{aliceID}, maxBatchSize+1),
	} {
		t.Run("BatchGetUsers "+name, func(t *testing.T) {
			_, err := users.BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{UserIds: ids})
			checkCode(t, err, codes.InvalidArgument)
		})
	}
}

// calls makes each RPC once with a valid request.
func calls(users authv1.UserServiceClient) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"GetUser": func(ctx context.Context) error {
			_, err := users.GetUser(ctx, &authv1.GetUserRequest{UserId: aliceID})
			return err
		},
		"LookupUser": func(ctx context.Context) error {
			_, err := users.LookupUser(ctx, byUsername("alice"))
			return err
		},
		"BatchGetUsers": func(ctx context.Context) error {
			_, err := users.BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{UserIds: []string{aliceID}})
			return err
		},
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestErrorMapping(t *testing.T) {
	t.Parallel()
	cause := errors.New("open /var/lib/auth/auth.db: disk I/O error")
	unavailable := apperr.Unavailable("try again later")
	unavailable.Err = cause
	for name, tt := range map[string]struct {
		err     error
		code    codes.Code
		message string
		logged  bool
	}{
		"not_found":         {apperr.NotFound("user not found"), codes.NotFound, "user not found", false},
		"validation_failed": {apperr.ValidationFailed("bad input"), codes.InvalidArgument, "bad input", false},
		"unauthenticated":   {apperr.Unauthenticated("who are you"), codes.Unauthenticated, "who are you", false},
		"rate_limited":      {apperr.RateLimited("slow down"), codes.ResourceExhausted, "slow down", false},
		"unavailable":       {unavailable, codes.Unavailable, "try again later", true},
		"deadline":          {fmt.Errorf("query: %w", context.DeadlineExceeded), codes.DeadlineExceeded, "deadline exceeded", false},
		"internal deadline": {apperr.Internal(context.DeadlineExceeded), codes.DeadlineExceeded, "deadline exceeded", false},
		"canceled":          {fmt.Errorf("query: %w", context.Canceled), codes.Canceled, "canceled", false},
		"internal":          {apperr.Internal(cause), codes.Internal, "internal error", true},
		"other code":        {&apperr.Error{Code: apperr.CodeConflict, Message: cause.Error()}, codes.Internal, "internal error", true},
		"plain error":       {cause, codes.Internal, "internal error", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			logs := &syncBuffer{}
			svc := &fake{before: func(context.Context) error { return tt.err }}
			conn := connect(t, svc, ServerConfig{Logger: slog.New(slog.NewTextHandler(logs, nil))})
			for method, call := range calls(authv1.NewUserServiceClient(conn)) {
				err := call(withToken(t.Context(), currentToken))
				checkCode(t, err, tt.code)
				if got := status.Convert(err).Message(); got != tt.message {
					t.Errorf("%s: message = %q, want %q", method, got, tt.message)
				}
			}
			// The log is written before the response is sent.
			got := logs.String()
			if tt.logged != strings.Contains(got, "method=/auth.v1.UserService/GetUser") {
				t.Errorf("logged = %t, want %t: %s", !tt.logged, tt.logged, got)
			}
			if (name == "internal" || name == "plain error" || name == "unavailable") && !strings.Contains(got, cause.Error()) {
				t.Errorf("the log lacks the cause: %s", got)
			}
		})
	}
}

func TestServiceToken(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		previous string
		values   []string
		accepted bool
	}{
		{name: "current", values: []string{bearerPrefix + currentToken}, accepted: true},
		{name: "current during rotation", previous: previousToken, values: []string{bearerPrefix + currentToken}, accepted: true},
		{name: "previous during rotation", previous: previousToken, values: []string{bearerPrefix + previousToken}, accepted: true},
		{name: "previous after rotation", values: []string{bearerPrefix + previousToken}},
		{name: "missing"},
		{name: "missing during rotation", previous: previousToken},
		{name: "wrong", values: []string{bearerPrefix + strings.Repeat("w", 43)}},
		{name: "empty", values: []string{bearerPrefix}},
		{name: "no scheme", values: []string{currentToken}},
		{name: "wrong scheme", values: []string{"Basic " + currentToken}},
		{name: "prefix of the token", values: []string{bearerPrefix + currentToken[1:]}},
		{name: "token with a suffix", values: []string{bearerPrefix + currentToken + "c"}},
		{name: "two values", values: []string{bearerPrefix + currentToken, bearerPrefix + currentToken}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			conn := connect(t, &fake{}, ServerConfig{PreviousToken: tt.previous})
			ctx := t.Context()
			if tt.values != nil {
				ctx = metadata.NewOutgoingContext(ctx, metadata.MD{authorizationKey: tt.values})
			}
			for method, call := range calls(authv1.NewUserServiceClient(conn)) {
				err := call(ctx)
				if tt.accepted {
					if err != nil {
						t.Errorf("%s: %v", method, err)
					}
					continue
				}
				checkCode(t, err, codes.Unauthenticated)
				if got := status.Convert(err).Message(); got != "a valid service token is required" {
					t.Errorf("%s: message = %q", method, got)
				}
			}
		})
	}
}

// listServices asks the reflection service for the names of the services.
func listServices(ctx context.Context, conn *grpc.ClientConn) (names []string, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := reflectionpb.NewServerReflectionClient(conn).ServerReflectionInfo(ctx)
	if err != nil {
		return nil, err
	}
	// A rejected stream can fail the send with io.EOF. Recv has the status.
	_ = stream.Send(&reflectionpb.ServerReflectionRequest{
		MessageRequest: &reflectionpb.ServerReflectionRequest_ListServices{},
	})
	resp, err := stream.Recv()
	if err != nil {
		return nil, err
	}
	for _, s := range resp.GetListServicesResponse().GetService() {
		names = append(names, s.GetName())
	}
	return names, stream.CloseSend()
}

func TestReflection(t *testing.T) {
	t.Parallel()
	t.Run("off by default", func(t *testing.T) {
		t.Parallel()
		conn := connect(t, &fake{}, ServerConfig{})
		_, err := listServices(withToken(t.Context(), currentToken), conn)
		checkCode(t, err, codes.Unimplemented)
	})
	t.Run("with the token", func(t *testing.T) {
		t.Parallel()
		conn := connect(t, &fake{}, ServerConfig{Reflection: true})
		names, err := listServices(withToken(t.Context(), currentToken), conn)
		if err != nil || !slices.Contains(names, "auth.v1.UserService") {
			t.Errorf("services = %v, %v, want auth.v1.UserService", names, err)
		}
	})
	t.Run("without the token", func(t *testing.T) {
		t.Parallel()
		conn := connect(t, &fake{}, ServerConfig{Reflection: true})
		for _, ctx := range []context.Context{t.Context(), withToken(t.Context(), strings.Repeat("w", 43))} {
			_, err := listServices(ctx, conn)
			checkCode(t, err, codes.Unauthenticated)
		}
	})
}

func TestNewServerRequiresAToken(t *testing.T) {
	t.Parallel()
	for name, cfg := range map[string]ServerConfig{
		"no token":            {},
		"only previous token": {PreviousToken: previousToken},
	} {
		if _, err := NewServer(endpoint.MakeUserEndpoints(&fake{}), cfg); err == nil {
			t.Errorf("%s: NewServer succeeded, want an error", name)
		}
	}
}

// TestTracing isn't parallel, because it sets the global tracer provider.
func TestTracing(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(noop.NewTracerProvider())
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})

	for _, tracing := range []bool{false, true} {
		t.Run(fmt.Sprint(tracing), func(t *testing.T) {
			conn := connect(t, &fake{}, ServerConfig{Tracing: tracing})
			// A rejected call is traced too.
			_, err := authv1.NewUserServiceClient(conn).GetUser(t.Context(), &authv1.GetUserRequest{})
			checkCode(t, err, codes.Unauthenticated)
		})
		// The subtest has stopped the server, which ends the spans.
		want := 0
		if tracing {
			want = 1
		}
		if got := len(recorder.Ended()); got != want {
			t.Errorf("tracing %t: spans = %d, want %d", tracing, got, want)
		}
	}
}
