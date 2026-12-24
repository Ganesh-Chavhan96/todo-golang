// Package grpc serves auth.v1.UserService, the internal user lookup API of the
// auth service. It validates the requests and maps errors to statuses.
package grpc

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"unicode/utf8"

	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/endpoint"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// internalMessage is all that a client learns about an internal failure.
const internalMessage = "internal error"

// The limits of auth.proto.
const (
	maxEmailLength = 254
	maxBatchSize   = 100
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

// ServerConfig configures NewServer.
type ServerConfig struct {
	// Token is the service token, and is required. PreviousToken is also
	// accepted while the token is rotated, and is ignored when empty. Package
	// config enforces their minimum length.
	Token         string `json:"-"`
	PreviousToken string `json:"-"`
	// Reflection registers gRPC server reflection, which needs the token too.
	// Set it only when ENV=dev.
	Reflection bool
	// Logger receives the causes of internal and unavailable errors, and the
	// recovered panics. Nil means slog.Default().
	Logger *slog.Logger
	// Tracing adds the otelgrpc stats handler, which uses the global tracer
	// provider and propagator.
	Tracing bool
}

// NewServer returns a gRPC server that serves eps as auth.v1.UserService. Every
// call, unary or streaming, needs the service token, and a panic while serving
// it becomes an Internal status.
func NewServer(eps endpoint.UserEndpoints, cfg ServerConfig, opts ...grpc.ServerOption) (*grpc.Server, error) {
	auth, err := newAuthenticator(cfg.Token, cfg.PreviousToken)
	if err != nil {
		return nil, err
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	// Recovery comes first, so that it's outermost and catches a panic anywhere
	// in the chain.
	rec := &recoverer{logger: logger}
	base := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(rec.unary, auth.unary),
		grpc.ChainStreamInterceptor(rec.stream, auth.stream),
	}
	if cfg.Tracing {
		// The stats handler starts the span before the interceptors run, so
		// rejected calls are traced too.
		base = append(base, grpc.StatsHandler(otelgrpc.NewServerHandler()))
	}
	server := grpc.NewServer(append(base, opts...)...)

	authv1.RegisterUserServiceServer(server, &userServer{
		logger:        logger,
		getUser:       kitgrpc.NewServer(eps.GetUser, decodeGetUser, encodeGetUser),
		lookupUser:    kitgrpc.NewServer(eps.LookupUser, decodeLookupUser, encodeLookupUser),
		batchGetUsers: kitgrpc.NewServer(eps.BatchGetUsers, decodeBatchGetUsers, encodeBatchGetUsers),
	})
	if cfg.Reflection {
		reflection.Register(server)
	}
	return server, nil
}

// userServer adapts one go-kit gRPC handler per method to the generated server
// interface.
type userServer struct {
	authv1.UnimplementedUserServiceServer

	logger        *slog.Logger
	getUser       kitgrpc.Handler
	lookupUser    kitgrpc.Handler
	batchGetUsers kitgrpc.Handler
}

// GetUser implements authv1.UserServiceServer.
func (s *userServer) GetUser(ctx context.Context, req *authv1.GetUserRequest) (*authv1.GetUserResponse, error) {
	return serve[*authv1.GetUserResponse](ctx, s.logger, s.getUser, req)
}

// LookupUser implements authv1.UserServiceServer.
func (s *userServer) LookupUser(ctx context.Context, req *authv1.LookupUserRequest) (*authv1.LookupUserResponse, error) {
	return serve[*authv1.LookupUserResponse](ctx, s.logger, s.lookupUser, req)
}

// BatchGetUsers implements authv1.UserServiceServer.
func (s *userServer) BatchGetUsers(ctx context.Context, req *authv1.BatchGetUsersRequest) (*authv1.BatchGetUsersResponse, error) {
	return serve[*authv1.BatchGetUsersResponse](ctx, s.logger, s.batchGetUsers, req)
}

func serve[T any](ctx context.Context, logger *slog.Logger, h kitgrpc.Handler, req any) (T, error) {
	_, resp, err := h.ServeGRPC(ctx, req)
	if err != nil {
		var zero T
		return zero, toStatus(ctx, logger, err)
	}
	return resp.(T), nil
}

// toStatus is the one place where errors become gRPC statuses. Only the Message
// of an *apperr.Error, which is written for clients, goes on the wire. A cause
// is only logged.
func toStatus(ctx context.Context, logger *slog.Logger, err error) error {
	method, _ := grpc.Method(ctx)
	if e, ok := errors.AsType[*apperr.Error](err); ok {
		switch e.Code {
		case apperr.CodeValidationFailed:
			return status.Error(codes.InvalidArgument, e.Message)
		case apperr.CodeNotFound:
			return status.Error(codes.NotFound, e.Message)
		case apperr.CodeUnauthenticated:
			return status.Error(codes.Unauthenticated, e.Message)
		case apperr.CodeRateLimited:
			return status.Error(codes.ResourceExhausted, e.Message)
		case apperr.CodeUnavailable:
			logger.WarnContext(ctx, "gRPC call unavailable", "method", method, "error", err.Error())
			return status.Error(codes.Unavailable, e.Message)
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	default:
		logger.ErrorContext(ctx, "gRPC call failed", "method", method, "error", err.Error())
		return status.Error(codes.Internal, internalMessage)
	}
}

// parseID returns id in the canonical, lowercase text form of a UUID.
// uuid.Parse alone also takes braces, a URN prefix and no hyphens.
func parseID(id string) (string, bool) {
	u, err := uuid.Parse(id)
	if err != nil || len(id) != len(u.String()) {
		return "", false
	}
	return u.String(), true
}

func invalid(field, issue string) error {
	return apperr.ValidationFailed(field+" "+issue, apperr.Detail{Field: field, Issue: issue})
}

func decodeGetUser(_ context.Context, request any) (any, error) {
	id, ok := parseID(request.(*authv1.GetUserRequest).GetUserId())
	if !ok {
		return nil, invalid("user_id", "must be a UUID")
	}
	return endpoint.GetUserRequest{ID: id}, nil
}

func decodeLookupUser(_ context.Context, request any) (any, error) {
	// The oneof holds at most one member, and the getter of the other returns "".
	req := request.(*authv1.LookupUserRequest)
	email, username := req.GetEmail(), req.GetUsername()
	switch {
	case email == "" && username == "":
		return nil, apperr.ValidationFailed("email or username is required")
	case utf8.RuneCountInString(email) > maxEmailLength:
		return nil, invalid("email", "must be at most 254 characters")
	case username != "" && !usernamePattern.MatchString(username):
		return nil, invalid("username", "must be 3 to 32 letters, digits or underscores")
	}
	return endpoint.LookupUserRequest{Email: email, Username: username}, nil
}

func decodeBatchGetUsers(_ context.Context, request any) (any, error) {
	ids := request.(*authv1.BatchGetUsersRequest).GetUserIds()
	if len(ids) == 0 || len(ids) > maxBatchSize {
		return nil, invalid("user_ids", "must have 1 to 100 entries")
	}
	parsed := make([]string, len(ids))
	for i, id := range ids {
		var ok bool
		if parsed[i], ok = parseID(id); !ok {
			return nil, invalid("user_ids", "must contain only UUIDs")
		}
	}
	return endpoint.BatchGetUsersRequest{IDs: parsed}, nil
}

func encodeGetUser(_ context.Context, response any) (any, error) {
	return &authv1.GetUserResponse{User: toProto(response.(endpoint.GetUserResponse).User)}, nil
}

func encodeLookupUser(_ context.Context, response any) (any, error) {
	return &authv1.LookupUserResponse{User: toProto(response.(endpoint.LookupUserResponse).User)}, nil
}

func encodeBatchGetUsers(_ context.Context, response any) (any, error) {
	users := response.(endpoint.BatchGetUsersResponse).Users
	out := make([]*authv1.User, len(users))
	for i, u := range users {
		out[i] = toProto(u)
	}
	return &authv1.BatchGetUsersResponse{Users: out}, nil
}

// toProto maps the public profile. The password hash has no field in the proto.
func toProto(u model.User) *authv1.User {
	return &authv1.User{
		Id:          u.ID,
		Email:       u.Email,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		CreatedAt:   timestamppb.New(u.CreatedAt),
	}
}
