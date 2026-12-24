package gokitgrpc

import (
	"context"
	"errors"

	"github.com/go-kit/kit/transport"
	kitgrpc "github.com/go-kit/kit/transport/grpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/auth/v1"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// ServerConfig configures NewServer.
type ServerConfig struct {
	// Token is the service token. PreviousToken is also accepted while the
	// token is rotated, and is ignored when empty.
	Token         string
	PreviousToken string
	// ErrorHandler receives every error that an endpoint or codec returns,
	// with its cause, which callers never see. It may be nil.
	ErrorHandler transport.ErrorHandler
	// Tracing overrides the global tracer provider and propagator.
	Tracing []otelgrpc.Option
}

// NewServer returns a gRPC server that serves svc as auth.v1.UserService, with
// tracing and the service token check. BatchGetUsers answers UNIMPLEMENTED.
func NewServer(svc UserService, cfg ServerConfig, opts ...grpc.ServerOption) (*grpc.Server, error) {
	auth, err := authInterceptor(cfg.Token, cfg.PreviousToken)
	if err != nil {
		return nil, err
	}
	opts = append([]grpc.ServerOption{
		// The stats handler starts the span before the interceptors run, so
		// rejected calls are traced too.
		grpc.StatsHandler(otelgrpc.NewServerHandler(cfg.Tracing...)),
		grpc.ChainUnaryInterceptor(auth),
	}, opts...)
	server := grpc.NewServer(opts...)
	authv1.RegisterUserServiceServer(server, newUserServer(makeEndpoints(svc), cfg.ErrorHandler))
	return server, nil
}

// userServer adapts one go-kit gRPC handler per method to the generated server
// interface.
type userServer struct {
	authv1.UnimplementedUserServiceServer

	getUser    kitgrpc.Handler
	lookupUser kitgrpc.Handler
}

func newUserServer(e endpoints, errorHandler transport.ErrorHandler) *userServer {
	var opts []kitgrpc.ServerOption
	if errorHandler != nil {
		opts = append(opts, kitgrpc.ServerErrorHandler(errorHandler))
	}
	return &userServer{
		getUser:    kitgrpc.NewServer(e.getUser, decodeGetUserRequest, encodeGetUserResponse, opts...),
		lookupUser: kitgrpc.NewServer(e.lookupUser, decodeLookupUserRequest, encodeLookupUserResponse, opts...),
	}
}

// GetUser implements authv1.UserServiceServer.
func (s *userServer) GetUser(ctx context.Context, req *authv1.GetUserRequest) (*authv1.GetUserResponse, error) {
	_, resp, err := s.getUser.ServeGRPC(ctx, req)
	if err != nil {
		return nil, toStatus(err)
	}
	return resp.(*authv1.GetUserResponse), nil
}

// LookupUser implements authv1.UserServiceServer.
func (s *userServer) LookupUser(ctx context.Context, req *authv1.LookupUserRequest) (*authv1.LookupUserResponse, error) {
	_, resp, err := s.lookupUser.ServeGRPC(ctx, req)
	if err != nil {
		return nil, toStatus(err)
	}
	return resp.(*authv1.LookupUserResponse), nil
}

// toStatus is the one place where errors become gRPC statuses. Only the Message
// of an *apperr.Error, which is written for clients, goes on the wire. A cause
// never does.
func toStatus(err error) error {
	if e, ok := errors.AsType[*apperr.Error](err); ok {
		switch e.Code {
		case apperr.CodeValidationFailed:
			return status.Error(codes.InvalidArgument, e.Message)
		case apperr.CodeNotFound:
			return status.Error(codes.NotFound, e.Message)
		case apperr.CodeUnavailable:
			return status.Error(codes.Unavailable, e.Message)
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

func decodeGetUserRequest(_ context.Context, request any) (any, error) {
	id := request.(*authv1.GetUserRequest).GetUserId()
	if id == "" {
		return nil, apperr.ValidationFailed("user_id is required")
	}
	return id, nil
}

func decodeLookupUserRequest(_ context.Context, request any) (any, error) {
	req := request.(*authv1.LookupUserRequest)
	// The getters return "" for the member of the oneof that isn't set.
	by := Identifier{Email: req.GetEmail(), Username: req.GetUsername()}
	if by == (Identifier{}) {
		return nil, apperr.ValidationFailed("email or username is required")
	}
	return by, nil
}

func encodeGetUserResponse(_ context.Context, response any) (any, error) {
	return &authv1.GetUserResponse{User: toProto(response.(User))}, nil
}

func encodeLookupUserResponse(_ context.Context, response any) (any, error) {
	return &authv1.LookupUserResponse{User: toProto(response.(User))}, nil
}

func toProto(u User) *authv1.User {
	return &authv1.User{
		Id:          u.ID,
		Email:       u.Email,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		CreatedAt:   timestamppb.New(u.CreatedAt),
	}
}
