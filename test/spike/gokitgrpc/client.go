package gokitgrpc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-kit/kit/endpoint"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// DefaultTimeout is the deadline of each call, from docs/design/grpc-auth.md.
const DefaultTimeout = 2 * time.Second

// ClientConfig configures NewClient.
type ClientConfig struct {
	// Token is sent as the service token. No metadata is sent when it is empty.
	Token string
	// Timeout is the deadline of each call. Zero means DefaultTimeout.
	Timeout time.Duration
	// Tracing overrides the global tracer provider and propagator.
	Tracing []otelgrpc.Option
}

// Client is a UserService that calls auth.v1.UserService over gRPC.
//
// Its errors are *apperr.Error values that the caller can write as its own
// response: not_found (404), validation_failed (400) or unavailable (503) for
// everything else, including a missed deadline and a rejected service token.
// The gRPC status is kept as the cause, for logs.
type Client struct {
	conn      *grpc.ClientConn
	endpoints endpoints
}

var _ UserService = (*Client)(nil)

// NewClient returns a client of the server at target, over plaintext. It doesn't
// connect: the first call does. Close the client when done.
func NewClient(target string, cfg ClientConfig, opts ...grpc.DialOption) (*Client, error) {
	opts = append([]grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(cfg.Tracing...)),
	}, opts...)
	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("create gRPC client: %w", err)
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	call := func(method string, enc kitgrpc.EncodeRequestFunc, dec kitgrpc.DecodeResponseFunc, reply any) endpoint.Endpoint {
		e := kitgrpc.NewClient(conn, authv1.UserService_ServiceDesc.ServiceName, method, enc, dec, reply,
			kitgrpc.ClientBefore(bearerToken(cfg.Token)),
		).Endpoint()
		return endpoint.Chain(translateErrors, withTimeout(timeout))(e)
	}

	return &Client{
		conn: conn,
		endpoints: endpoints{
			// The replies are pointers: a generated message must not be copied.
			getUser:    call("GetUser", encodeGetUserRequest, decodeGetUserResponse, &authv1.GetUserResponse{}),
			lookupUser: call("LookupUser", encodeLookupUserRequest, decodeLookupUserResponse, &authv1.LookupUserResponse{}),
		},
	}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// GetUser implements UserService.
func (c *Client) GetUser(ctx context.Context, id string) (User, error) {
	return invoke(ctx, c.endpoints.getUser, id)
}

// LookupUser implements UserService.
func (c *Client) LookupUser(ctx context.Context, by Identifier) (User, error) {
	return invoke(ctx, c.endpoints.lookupUser, by)
}

func invoke(ctx context.Context, e endpoint.Endpoint, request any) (User, error) {
	response, err := e(ctx, request)
	if err != nil {
		return User{}, err
	}
	return response.(User), nil
}

// bearerToken adds the service token. go-kit replaces the outgoing metadata of
// the context with what its ClientBefore functions build, so metadata that must
// reach the server has to be set here.
func bearerToken(token string) kitgrpc.ClientRequestFunc {
	return func(ctx context.Context, md *metadata.MD) context.Context {
		if token != "" {
			md.Set(authorizationKey, bearerPrefix+token)
		}
		return ctx
	}
}

// withTimeout bounds a call. go-kit's gRPC client sets no deadline of its own.
func withTimeout(timeout time.Duration) endpoint.Middleware {
	return func(next endpoint.Endpoint) endpoint.Endpoint {
		return func(ctx context.Context, request any) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return next(ctx, request)
		}
	}
}

// translateErrors turns the errors of a call into application errors.
func translateErrors(next endpoint.Endpoint) endpoint.Endpoint {
	return func(ctx context.Context, request any) (any, error) {
		response, err := next(ctx, request)
		if err != nil {
			return nil, fromStatus(err)
		}
		return response, nil
	}
}

func fromStatus(err error) *apperr.Error {
	// A request that couldn't be encoded never became a call.
	if e, ok := errors.AsType[*apperr.Error](err); ok {
		return e
	}
	var e *apperr.Error
	switch status.Code(err) {
	case codes.NotFound:
		e = apperr.NotFound("user not found")
	case codes.InvalidArgument:
		e = apperr.ValidationFailed("invalid user lookup")
	default:
		e = apperr.Unavailable("try again later")
	}
	e.Err = err
	return e
}

func encodeGetUserRequest(_ context.Context, request any) (any, error) {
	return &authv1.GetUserRequest{UserId: request.(string)}, nil
}

func encodeLookupUserRequest(_ context.Context, request any) (any, error) {
	by := request.(Identifier)
	req := &authv1.LookupUserRequest{}
	switch {
	case by.Email != "" && by.Username != "":
		// A oneof holds one member, so sending this would drop one silently.
		return nil, apperr.ValidationFailed("set email or username, not both")
	case by.Email != "":
		req.Identifier = &authv1.LookupUserRequest_Email{Email: by.Email}
	case by.Username != "":
		req.Identifier = &authv1.LookupUserRequest_Username{Username: by.Username}
	}
	// With neither set, the server rejects the request.
	return req, nil
}

func decodeGetUserResponse(_ context.Context, response any) (any, error) {
	return fromProto(response.(*authv1.GetUserResponse).GetUser())
}

func decodeLookupUserResponse(_ context.Context, response any) (any, error) {
	return fromProto(response.(*authv1.LookupUserResponse).GetUser())
}

func fromProto(u *authv1.User) (User, error) {
	if u == nil {
		return User{}, errors.New("response has no user")
	}
	return User{
		ID:          u.GetId(),
		Email:       u.GetEmail(),
		Username:    u.GetUsername(),
		DisplayName: u.GetDisplayName(),
		CreatedAt:   u.GetCreatedAt().AsTime(),
	}, nil
}
