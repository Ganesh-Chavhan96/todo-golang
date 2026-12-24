// Package endpoint holds the go-kit endpoints of the auth service.
package endpoint

import (
	"context"

	kitendpoint "github.com/go-kit/kit/endpoint"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
)

// GetUserRequest asks for one user by ID.
type GetUserRequest struct{ ID string }

// GetUserResponse is the user of a GetUserRequest.
type GetUserResponse struct{ User model.User }

// LookupUserRequest asks for one user. Exactly one field is not empty.
type LookupUserRequest struct {
	Email    string
	Username string
}

// LookupUserResponse is the user of a LookupUserRequest.
type LookupUserResponse struct{ User model.User }

// BatchGetUsersRequest asks for the users with the IDs.
type BatchGetUsersRequest struct{ IDs []string }

// BatchGetUsersResponse holds the users that exist among the IDs.
type BatchGetUsersResponse struct{ Users []model.User }

// UserEndpoints are the endpoints of the user lookups. Each takes the request
// type of its name and returns the matching response type. The transport
// validates the requests.
type UserEndpoints struct {
	GetUser       kitendpoint.Endpoint
	LookupUser    kitendpoint.Endpoint
	BatchGetUsers kitendpoint.Endpoint
}

// MakeUserEndpoints adapts the user lookups of svc to go-kit.
func MakeUserEndpoints(svc model.Service) UserEndpoints {
	return UserEndpoints{
		GetUser: func(ctx context.Context, request any) (any, error) {
			u, err := svc.GetUser(ctx, request.(GetUserRequest).ID)
			if err != nil {
				return nil, err
			}
			return GetUserResponse{User: u}, nil
		},
		LookupUser: func(ctx context.Context, request any) (any, error) {
			req := request.(LookupUserRequest)
			u, err := svc.LookupUser(ctx, req.Email, req.Username)
			if err != nil {
				return nil, err
			}
			return LookupUserResponse{User: u}, nil
		},
		BatchGetUsers: func(ctx context.Context, request any) (any, error) {
			users, err := svc.BatchGetUsers(ctx, request.(BatchGetUsersRequest).IDs)
			if err != nil {
				return nil, err
			}
			return BatchGetUsersResponse{Users: users}, nil
		},
	}
}
