// Package authclient is the todo service's client of auth.v1.UserService. It
// implements model.UserDirectory.
package authclient

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	// defaultTimeout is the deadline of each call, from docs/design/grpc-auth.md.
	defaultTimeout = 2 * time.Second
	// maxBatchSize is the limit of BatchGetUsers in auth.proto.
	maxBatchSize = 100
)

// Config configures New.
type Config struct {
	// Token is the service token, and is required. It is never logged.
	Token string `json:"-"`
	// Timeout is the deadline of each call. Zero or less means 2 s.
	Timeout time.Duration
	// Tracing adds the otelgrpc stats handler, which uses the global tracer
	// provider and propagator.
	Tracing bool
	// Logger receives the rejections of the service token. Nil means
	// slog.Default().
	Logger *slog.Logger
}

// LogValue implements slog.LogValuer. A Config logs and prints without the token.
func (c Config) LogValue() slog.Value {
	token := ""
	if c.Token != "" {
		token = "[REDACTED]"
	}
	return slog.GroupValue(
		slog.String("token", token),
		slog.Duration("timeout", c.Timeout),
		slog.Bool("tracing", c.Tracing),
	)
}

// String implements fmt.Stringer.
func (c Config) String() string { return c.LogValue().String() }

// GoString implements fmt.GoStringer.
func (c Config) GoString() string { return c.String() }

// Client is a model.UserDirectory that calls the auth service over gRPC. Its
// errors are those of model.UserDirectory, except that a call whose context is
// canceled returns context.Canceled.
type Client struct {
	conn    *grpc.ClientConn
	users   authv1.UserServiceClient
	timeout time.Duration
	logger  *slog.Logger
}

var _ model.UserDirectory = (*Client)(nil)

// New returns a client of the server at target, over plaintext. It doesn't
// connect: the first call does. Close the client when done.
func New(target string, cfg Config, opts ...grpc.DialOption) (*Client, error) {
	if cfg.Token == "" {
		return nil, errors.New("auth client: the service token is empty")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	dial := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		// The call is plaintext and carries the service token, so it must not
		// go through a proxy from HTTPS_PROXY.
		grpc.WithNoProxy(),
		grpc.WithChainUnaryInterceptor(bearerToken(cfg.Token)),
	}
	if cfg.Tracing {
		dial = append(dial, grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	}
	conn, err := grpc.NewClient(target, append(dial, opts...)...)
	if err != nil {
		return nil, fmt.Errorf("auth client: %w", err)
	}

	return &Client{
		conn:    conn,
		users:   authv1.NewUserServiceClient(conn),
		timeout: cfg.Timeout,
		logger:  cfg.Logger,
	}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Lookup implements model.UserDirectory.
func (c *Client) Lookup(ctx context.Context, email, username string) (model.UserSummary, error) {
	req := &authv1.LookupUserRequest{}
	switch {
	case email != "" && username == "":
		req.Identifier = &authv1.LookupUserRequest_Email{Email: email}
	case username != "" && email == "":
		req.Identifier = &authv1.LookupUserRequest_Username{Username: username}
	default:
		return model.UserSummary{}, model.ErrUserNotFound
	}

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.users.LookupUser(callCtx, req)
	if err != nil {
		return model.UserSummary{}, c.callError(ctx, "LookupUser", err)
	}
	if resp.GetUser() == nil {
		return model.UserSummary{}, unavailable(errors.New("auth client: response has no user"))
	}
	return summary(resp.GetUser()), nil
}

// BatchGet implements model.UserDirectory.
func (c *Client) BatchGet(ctx context.Context, ids []string) (map[string]model.UserSummary, error) {
	unique := slices.Compact(slices.Sorted(slices.Values(ids)))
	users := make(map[string]model.UserSummary, len(unique))
	for chunk := range slices.Chunk(unique, maxBatchSize) {
		if err := c.batch(ctx, chunk, users); err != nil {
			return nil, err
		}
	}
	return users, nil
}

// batch adds the users that exist among ids to users.
func (c *Client) batch(ctx context.Context, ids []string, users map[string]model.UserSummary) error {
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.users.BatchGetUsers(callCtx, &authv1.BatchGetUsersRequest{UserIds: ids})
	if err != nil {
		return c.callError(ctx, "BatchGetUsers", err)
	}
	for _, u := range resp.GetUsers() {
		users[u.GetId()] = summary(u)
	}
	return nil
}

// callError turns the error of a call into an error of model.UserDirectory. ctx
// is the context of the caller, not the one with the deadline of the call.
func (c *Client) callError(ctx context.Context, method string, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	switch status.Code(err) {
	case codes.NotFound, codes.InvalidArgument:
		return model.ErrUserNotFound
	case codes.Unauthenticated:
		c.logger.ErrorContext(ctx, "auth rejected the service token: check INTERNAL_GRPC_TOKEN", "method", method)
	}
	// Everything else, including DeadlineExceeded: errors.Is doesn't match a
	// gRPC status with context.DeadlineExceeded, so it isn't left to callers.
	return unavailable(err)
}

func unavailable(cause error) *apperr.Error {
	e := apperr.Unavailable("try again later")
	e.Err = cause
	return e
}

// bearerToken adds the service token to each call. The token is kept here and
// not in Client, so that printing a Client doesn't show it.
func bearerToken(token string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func summary(u *authv1.User) model.UserSummary {
	return model.UserSummary{ID: u.GetId(), Username: u.GetUsername(), DisplayName: u.GetDisplayName()}
}
