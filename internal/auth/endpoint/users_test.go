package endpoint

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
)

// lookups fakes the user lookups. The other methods of the Service panic.
type lookups struct {
	model.Service
	err error
	got []any
}

func (l *lookups) GetUser(_ context.Context, id string) (model.User, error) {
	l.got = []any{id}
	return model.User{ID: "u1"}, l.err
}

func (l *lookups) LookupUser(_ context.Context, email, username string) (model.User, error) {
	l.got = []any{email, username}
	return model.User{ID: "u1"}, l.err
}

func (l *lookups) BatchGetUsers(_ context.Context, ids []string) ([]model.User, error) {
	l.got = []any{ids}
	return []model.User{{ID: "u1"}}, l.err
}

func TestUserEndpoints(t *testing.T) {
	t.Parallel()
	user := model.User{ID: "u1"}
	tests := []struct {
		name     string
		call     func(UserEndpoints, context.Context) (any, error)
		args     []any
		response any
	}{
		{
			name: "GetUser",
			call: func(e UserEndpoints, ctx context.Context) (any, error) {
				return e.GetUser(ctx, GetUserRequest{ID: "a"})
			},
			args:     []any{"a"},
			response: GetUserResponse{User: user},
		},
		{
			name: "LookupUser",
			call: func(e UserEndpoints, ctx context.Context) (any, error) {
				return e.LookupUser(ctx, LookupUserRequest{Email: "e", Username: "n"})
			},
			args:     []any{"e", "n"},
			response: LookupUserResponse{User: user},
		},
		{
			name: "BatchGetUsers",
			call: func(e UserEndpoints, ctx context.Context) (any, error) {
				return e.BatchGetUsers(ctx, BatchGetUsersRequest{IDs: []string{"a", "b"}})
			},
			args:     []any{[]string{"a", "b"}},
			response: BatchGetUsersResponse{Users: []model.User{user}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := &lookups{}
			got, err := tt.call(MakeUserEndpoints(svc), t.Context())
			if err != nil || !reflect.DeepEqual(got, tt.response) {
				t.Errorf("response = %v, %v, want %v", got, err, tt.response)
			}
			if !reflect.DeepEqual(svc.got, tt.args) {
				t.Errorf("service arguments = %v, want %v", svc.got, tt.args)
			}

			failure := errors.New("boom")
			got, err = tt.call(MakeUserEndpoints(&lookups{err: failure}), t.Context())
			if got != nil || !errors.Is(err, failure) {
				t.Errorf("response = %v, %v, want nil and the service error", got, err)
			}
		})
	}
}
