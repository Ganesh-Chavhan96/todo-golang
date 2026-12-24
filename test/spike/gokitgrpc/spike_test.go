package gokitgrpc

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/kit/transport"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// TestMain fails the run if a test leaves a goroutine behind, such as one of a
// server or a connection that wasn't closed.
func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

var (
	currentToken  = strings.Repeat("c", minTokenLength)
	previousToken = strings.Repeat("p", minTokenLength)
)

var alice = User{
	ID:          "01890a5d-ac96-774b-bcce-b302099a8057",
	Email:       "alice@example.com",
	Username:    "alice",
	DisplayName: "Alice",
	CreatedAt:   time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
}

func newFake() *fakeService { return &fakeService{users: []User{alice}} }

// startServer serves svc over an in-memory listener until the test ends.
func startServer(t *testing.T, svc UserService, cfg ServerConfig) (*grpc.Server, *bufconn.Listener) {
	t.Helper()
	if cfg.Token == "" {
		cfg.Token = currentToken
	}
	// WaitForHandlers makes Stop return only when every handler, and with it
	// every server span, has ended.
	server, err := NewServer(svc, cfg, grpc.WaitForHandlers(true))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	listener := bufconn.Listen(1 << 20)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		// Serve reports ErrServerStopped if Stop won the race to start it.
		if err := <-served; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("Serve: %v", err)
		}
	})
	return server, listener
}

// newClient returns a client that dials listener.
func newClient(t *testing.T, listener *bufconn.Listener, cfg ClientConfig) *Client {
	t.Helper()
	// The passthrough scheme hands the target to the dialer as it is. The
	// default scheme of grpc.NewClient would try to resolve it with DNS.
	client, err := NewClient("passthrough:///bufnet", cfg,
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return client
}

// connect starts a server for svc and returns a client that has its token.
func connect(t *testing.T, svc UserService) *Client {
	t.Helper()
	_, listener := startServer(t, svc, ServerConfig{})
	return newClient(t, listener, ClientConfig{Token: currentToken})
}

// checkError verifies what a caller of the client sees: the HTTP status it
// would answer with, and the gRPC status kept as the cause.
func checkError(t *testing.T, err error, httpStatus int, code codes.Code) {
	t.Helper()
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok {
		t.Fatalf("error = %v, want an *apperr.Error", err)
	}
	if e.Status != httpStatus {
		t.Errorf("HTTP status = %d, want %d (error: %v)", e.Status, httpStatus, err)
	}
	if got := status.Code(e.Err); got != code {
		t.Errorf("gRPC code = %v, want %v (error: %v)", got, code, err)
	}
}

func checkUser(t *testing.T, got User, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("error = %v, want none", err)
	}
	if got != alice {
		t.Errorf("user = %+v, want %+v", got, alice)
	}
}

func TestGetUser(t *testing.T) {
	t.Parallel()
	got, err := connect(t, newFake()).GetUser(t.Context(), alice.ID)
	checkUser(t, got, err)
}

func TestLookupUser(t *testing.T) {
	t.Parallel()
	client := connect(t, newFake())
	for name, by := range map[string]Identifier{
		"email":    {Email: "Alice@Example.com"},
		"username": {Username: "ALICE"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := client.LookupUser(t.Context(), by)
			checkUser(t, got, err)
		})
	}
}

func TestNotFound(t *testing.T) {
	t.Parallel()
	client := connect(t, newFake())

	_, err := client.GetUser(t.Context(), "01890a5d-ac96-774b-bcce-000000000000")
	checkError(t, err, http.StatusNotFound, codes.NotFound)

	_, err = client.LookupUser(t.Context(), Identifier{Username: "bob"})
	checkError(t, err, http.StatusNotFound, codes.NotFound)
}

func TestInvalidRequest(t *testing.T) {
	t.Parallel()
	client := connect(t, newFake())

	_, err := client.GetUser(t.Context(), "")
	checkError(t, err, http.StatusBadRequest, codes.InvalidArgument)

	_, err = client.LookupUser(t.Context(), Identifier{})
	checkError(t, err, http.StatusBadRequest, codes.InvalidArgument)

	// The client refuses this one itself, so there is no gRPC status.
	_, err = client.LookupUser(t.Context(), Identifier{Email: alice.Email, Username: alice.Username})
	if e, ok := errors.AsType[*apperr.Error](err); !ok || e.Code != apperr.CodeValidationFailed {
		t.Errorf("error = %v, want validation_failed", err)
	}
}

func TestBatchGetUsersIsUnimplemented(t *testing.T) {
	t.Parallel()
	client := connect(t, newFake())

	ctx := metadata.AppendToOutgoingContext(t.Context(), authorizationKey, bearerPrefix+currentToken)
	_, err := authv1.NewUserServiceClient(client.conn).BatchGetUsers(ctx, &authv1.BatchGetUsersRequest{})
	if got := status.Code(err); got != codes.Unimplemented {
		t.Errorf("gRPC code = %v, want %v", got, codes.Unimplemented)
	}
}

func TestServiceToken(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		previous string
		token    string
		accepted bool
	}{
		{name: "current", token: currentToken, accepted: true},
		{name: "current during rotation", previous: previousToken, token: currentToken, accepted: true},
		{name: "previous during rotation", previous: previousToken, token: previousToken, accepted: true},
		{name: "previous after rotation", token: previousToken},
		{name: "missing", token: ""},
		{name: "missing during rotation", previous: previousToken, token: ""},
		{name: "wrong", token: strings.Repeat("w", minTokenLength)},
		{name: "prefix of the current token", token: currentToken[1:]},
		{name: "current token with a suffix", token: currentToken + "c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, listener := startServer(t, newFake(), ServerConfig{PreviousToken: tt.previous})
			client := newClient(t, listener, ClientConfig{Token: tt.token})

			got, err := client.GetUser(t.Context(), alice.ID)
			if tt.accepted {
				checkUser(t, got, err)
				return
			}
			// The caller's own credentials are fine, so this is a 503 and never
			// a 401.
			checkError(t, err, http.StatusServiceUnavailable, codes.Unauthenticated)
		})
	}
}

func TestAuthorizationMetadata(t *testing.T) {
	t.Parallel()
	_, listener := startServer(t, newFake(), ServerConfig{})
	// A client without a token adds no metadata, so each case sets its own.
	client := newClient(t, listener, ClientConfig{})
	raw := authv1.NewUserServiceClient(client.conn)

	for name, values := range map[string][]string{
		"no scheme":    {currentToken},
		"wrong scheme": {"Basic " + currentToken},
		"empty token":  {bearerPrefix},
		"two values":   {bearerPrefix + currentToken, bearerPrefix + currentToken},
	} {
		t.Run(name, func(t *testing.T) {
			md := metadata.MD{authorizationKey: values}
			ctx := metadata.NewOutgoingContext(t.Context(), md)
			_, err := raw.GetUser(ctx, &authv1.GetUserRequest{UserId: alice.ID})
			if got := status.Code(err); got != codes.Unauthenticated {
				t.Errorf("gRPC code = %v, want %v", got, codes.Unauthenticated)
			}
		})
	}
}

func TestNewServerRefusesShortTokens(t *testing.T) {
	t.Parallel()
	short := currentToken[1:]
	for name, cfg := range map[string]ServerConfig{
		"no token":             {},
		"short token":          {Token: short},
		"short previous token": {Token: currentToken, PreviousToken: short},
	} {
		if _, err := NewServer(newFake(), cfg); err == nil {
			t.Errorf("%s: NewServer succeeded, want an error", name)
		}
	}
}

func TestInternalErrorsDoNotLeak(t *testing.T) {
	t.Parallel()
	cause := errors.New("open /var/lib/auth/auth.db: disk I/O error")
	for name, tt := range map[string]struct {
		err     error
		code    codes.Code
		message string
	}{
		"plain error":    {cause, codes.Internal, "internal error"},
		"internal":       {apperr.Internal(cause), codes.Internal, "internal error"},
		"unavailable":    {&apperr.Error{Code: apperr.CodeUnavailable, Message: "try again later", Err: cause}, codes.Unavailable, "try again later"},
		"store deadline": {context.DeadlineExceeded, codes.DeadlineExceeded, "deadline exceeded"},
		"canceled":       {context.Canceled, codes.Canceled, "canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := newFake()
			svc.before = func(context.Context) error { return tt.err }
			handled := make(chan error, 1)
			_, listener := startServer(t, svc, ServerConfig{
				ErrorHandler: transport.ErrorHandlerFunc(func(_ context.Context, err error) { handled <- err }),
			})
			client := newClient(t, listener, ClientConfig{Token: currentToken})

			_, err := client.GetUser(t.Context(), alice.ID)
			checkError(t, err, http.StatusServiceUnavailable, tt.code)
			e, _ := errors.AsType[*apperr.Error](err) // checked above
			if got := status.Convert(e.Err).Message(); got != tt.message {
				t.Errorf("message on the wire = %q, want %q", got, tt.message)
			}

			// The server still gets the whole error, to log it. The handler is
			// called before the response is sent.
			select {
			case got := <-handled:
				if !errors.Is(got, tt.err) {
					t.Errorf("handled error = %v, want %v", got, tt.err)
				}
			default:
				t.Error("the error handler wasn't called")
			}
		})
	}
}

// The other deadline tests compare with DefaultTimeout, so only this one notices
// if it no longer matches docs/design/grpc-auth.md.
func TestDefaultTimeoutIsTwoSeconds(t *testing.T) {
	t.Parallel()
	if DefaultTimeout != 2*time.Second {
		t.Errorf("DefaultTimeout = %v, want 2s", DefaultTimeout)
	}
}

func TestDefaultDeadlineReachesTheServer(t *testing.T) {
	t.Parallel()
	remaining := make(chan time.Duration, 1)
	svc := newFake()
	svc.before = func(ctx context.Context) error {
		var left time.Duration // zero reports that there is no deadline
		if deadline, ok := ctx.Deadline(); ok {
			left = time.Until(deadline)
		}
		remaining <- left
		return nil
	}

	got, err := connect(t, svc).GetUser(t.Context(), alice.ID)
	checkUser(t, got, err)

	// gRPC rounds the timeout up when it encodes it, by less than 1%. The lower
	// bound leaves a second for the call to arrive.
	if left := <-remaining; left <= DefaultTimeout/2 || left > DefaultTimeout+DefaultTimeout/100 {
		t.Errorf("deadline seen by the server = %v from now, want about %v", left, DefaultTimeout)
	}
}

func TestDeadlineExceeded(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	svc := newFake()
	// The handler ignores its context, so only the client's own deadline can
	// end the call.
	svc.before = func(context.Context) error {
		<-release
		return nil
	}
	_, listener := startServer(t, svc, ServerConfig{})
	// Cleanups run last first: the handler is released before the server stops.
	t.Cleanup(func() { close(release) })
	client := newClient(t, listener, ClientConfig{Token: currentToken, Timeout: 50 * time.Millisecond})

	// The test context has no deadline that could end the call instead.
	_, err := client.GetUser(t.Context(), alice.ID)
	checkError(t, err, http.StatusServiceUnavailable, codes.DeadlineExceeded)
}

func TestUnreachableServer(t *testing.T) {
	t.Parallel()
	listener := bufconn.Listen(1 << 20)
	if err := listener.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// NewClient succeeds, because it doesn't connect.
	client := newClient(t, listener, ClientConfig{Token: currentToken})

	_, err := client.GetUser(t.Context(), alice.ID)
	checkError(t, err, http.StatusServiceUnavailable, codes.Unavailable)
}

func TestTracePropagation(t *testing.T) {
	t.Parallel()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
	// The services use the globals that platform/otel sets up. The test passes
	// its own, so that it can run in parallel with the others.
	tracing := []otelgrpc.Option{
		otelgrpc.WithTracerProvider(provider),
		otelgrpc.WithPropagators(propagation.TraceContext{}),
	}
	server, listener := startServer(t, newFake(), ServerConfig{Tracing: tracing})
	client := newClient(t, listener, ClientConfig{Token: currentToken, Tracing: tracing})

	got, err := client.GetUser(t.Context(), alice.ID)
	checkUser(t, got, err)
	server.Stop() // ends the server span

	spans := recorder.Ended()
	span := func(kind trace.SpanKind) sdktrace.ReadOnlySpan {
		i := slices.IndexFunc(spans, func(s sdktrace.ReadOnlySpan) bool { return s.SpanKind() == kind })
		if i < 0 {
			t.Fatalf("no %v span among %d spans", kind, len(spans))
		}
		return spans[i]
	}
	clientSpan, serverSpan := span(trace.SpanKindClient), span(trace.SpanKindServer)

	if len(spans) != 2 {
		t.Errorf("spans = %d, want 2", len(spans))
	}
	if got, want := serverSpan.Name(), "auth.v1.UserService/GetUser"; got != want {
		t.Errorf("server span name = %q, want %q", got, want)
	}
	if got, want := serverSpan.SpanContext().TraceID(), clientSpan.SpanContext().TraceID(); got != want {
		t.Errorf("server trace ID = %v, want %v", got, want)
	}
	if got, want := serverSpan.Parent().SpanID(), clientSpan.SpanContext().SpanID(); got != want {
		t.Errorf("parent of the server span = %v, want the client span %v", got, want)
	}
	if !serverSpan.Parent().IsRemote() {
		t.Error("the parent of the server span isn't remote, so it didn't come over the wire")
	}
}
