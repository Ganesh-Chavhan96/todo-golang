package gokitgrpc

import (
	"context"
	"strings"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// fakeService is an in-memory UserService. It isn't changed after it is made,
// so calls can run concurrently.
type fakeService struct {
	users []User
	// before, if set, runs first in every call. Its error is the result.
	before func(context.Context) error
}

func (f *fakeService) GetUser(ctx context.Context, id string) (User, error) {
	return f.find(ctx, func(u User) bool { return u.ID == id })
}

func (f *fakeService) LookupUser(ctx context.Context, by Identifier) (User, error) {
	return f.find(ctx, func(u User) bool {
		if by.Email != "" {
			return strings.EqualFold(u.Email, by.Email)
		}
		return strings.EqualFold(u.Username, by.Username)
	})
}

func (f *fakeService) find(ctx context.Context, match func(User) bool) (User, error) {
	if f.before != nil {
		if err := f.before(ctx); err != nil {
			return User{}, err
		}
	}
	for _, u := range f.users {
		if match(u) {
			return u, nil
		}
	}
	return User{}, apperr.NotFound("user not found")
}
