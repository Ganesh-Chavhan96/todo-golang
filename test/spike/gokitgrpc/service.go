package gokitgrpc

import (
	"context"
	"time"

	"github.com/go-kit/kit/endpoint"
)

// User is the public profile of an account.
type User struct {
	ID          string
	Email       string
	Username    string
	DisplayName string
	CreatedAt   time.Time
}

// Identifier names a user by email or by username. Exactly one is set.
type Identifier struct {
	Email    string
	Username string
}

// UserService is the user lookup of the auth service. The server side calls an
// implementation of it, and Client implements it over gRPC, so a caller doesn't
// see the transport.
//
// Failures are *apperr.Error values.
type UserService interface {
	GetUser(ctx context.Context, id string) (User, error)
	LookupUser(ctx context.Context, by Identifier) (User, error)
}

// endpoints are the go-kit endpoints of a UserService. Endpoint middleware such
// as metrics or rate limiting wraps these, independently of the transport.
type endpoints struct {
	getUser    endpoint.Endpoint
	lookupUser endpoint.Endpoint
}

// makeEndpoints adapts svc to go-kit. A request is a string for getUser and an
// Identifier for lookupUser, and both respond with a User.
func makeEndpoints(svc UserService) endpoints {
	return endpoints{
		getUser: func(ctx context.Context, request any) (any, error) {
			return svc.GetUser(ctx, request.(string))
		},
		lookupUser: func(ctx context.Context, request any) (any, error) {
			return svc.LookupUser(ctx, request.(Identifier))
		},
	}
}
