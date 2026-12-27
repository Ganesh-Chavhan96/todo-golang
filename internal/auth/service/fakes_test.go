package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/auth/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// fakeStore is an in-memory model.Store. fail holds the error that the method
// of that name returns.
type fakeStore struct {
	inTx   bool // while SetPasswordRevokeOthers is in its transaction
	users  map[string]model.User
	tokens map[string]model.RefreshToken // by hash
	fail   map[string]error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:  map[string]model.User{},
		tokens: map[string]model.RefreshToken{},
		fail:   map[string]error{},
	}
}

func (f *fakeStore) taken(id, email, username string) error {
	for _, u := range f.users {
		switch {
		case u.ID == id:
		case strings.EqualFold(u.Email, email):
			return model.ConflictError{Field: "email"}
		case strings.EqualFold(u.Username, username):
			return model.ConflictError{Field: "username"}
		}
	}
	return nil
}

func (f *fakeStore) CreateUser(_ context.Context, u model.User) error {
	if err := f.fail["CreateUser"]; err != nil {
		return err
	}
	if err := f.taken(u.ID, u.Email, u.Username); err != nil {
		return err
	}
	f.users[u.ID] = u
	return nil
}

func (f *fakeStore) find(method string, match func(model.User) bool) (model.User, error) {
	if err := f.fail[method]; err != nil {
		return model.User{}, err
	}
	for _, u := range f.users {
		if match(u) {
			return u, nil
		}
	}
	return model.User{}, model.ErrNotFound
}

func (f *fakeStore) UserByID(_ context.Context, id string) (model.User, error) {
	return f.find("UserByID", func(u model.User) bool { return u.ID == id })
}

func (f *fakeStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	// Exact, to check that the service lowercases.
	return f.find("UserByEmail", func(u model.User) bool { return u.Email == email })
}

func (f *fakeStore) UserByUsername(_ context.Context, name string) (model.User, error) {
	return f.find("UserByUsername", func(u model.User) bool { return strings.EqualFold(u.Username, name) })
}

func (f *fakeStore) UsersByIDs(_ context.Context, ids []string) ([]model.User, error) {
	if err := f.fail["UsersByIDs"]; err != nil {
		return nil, err
	}
	var out []model.User
	for _, id := range ids { // a repeated ID would return a user twice
		if u, ok := f.users[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (f *fakeStore) UpdateUser(_ context.Context, id string, p model.UserPatch, now time.Time) (model.User, error) {
	if err := f.fail["UpdateUser"]; err != nil {
		return model.User{}, err
	}
	u, ok := f.users[id]
	if !ok {
		return model.User{}, model.ErrNotFound
	}
	if p.Email != nil {
		u.Email = *p.Email
	}
	if p.Username != nil {
		u.Username = *p.Username
	}
	if p.DisplayName != nil {
		u.DisplayName = *p.DisplayName
	}
	if err := f.taken(id, u.Email, u.Username); err != nil {
		return model.User{}, err
	}
	u.UpdatedAt = now
	f.users[id] = u
	return u, nil
}

func (f *fakeStore) SetPasswordRevokeOthers(ctx context.Context, userID, hash, keep string, now, since time.Time,
	revoke func(context.Context, []string) error,
) error {
	if err := f.fail["SetPasswordRevokeOthers"]; err != nil {
		return err
	}
	u, ok := f.users[userID]
	if !ok {
		return model.ErrNotFound
	}
	var families []string
	for _, t := range f.tokens {
		if t.UserID == userID && t.FamilyID != keep && !t.CreatedAt.Before(since) &&
			!slices.Contains(families, t.FamilyID) {
			families = append(families, t.FamilyID)
		}
	}
	if len(families) > 0 {
		f.inTx = true
		defer func() { f.inTx = false }()
		if err := revoke(ctx, families); err != nil {
			return err
		}
	}
	u.PasswordHash, u.UpdatedAt = hash, now
	f.users[userID] = u
	f.revoke(now, func(t model.RefreshToken) bool { return t.UserID == userID && t.FamilyID != keep })
	return nil
}

func (f *fakeStore) InsertRefreshToken(_ context.Context, t model.RefreshToken) error {
	if err := f.fail["InsertRefreshToken"]; err != nil {
		return err
	}
	f.tokens[t.TokenHash] = t
	return nil
}

func (f *fakeStore) RotateRefreshToken(_ context.Context, oldHash string, next model.RefreshToken, now time.Time) (model.RefreshToken, error) {
	if err := f.fail["RotateRefreshToken"]; err != nil {
		return model.RefreshToken{}, err
	}
	old, ok := f.tokens[oldHash]
	switch {
	case !ok:
		return model.RefreshToken{}, model.ErrTokenInvalid
	case old.RevokedAt != nil || old.ReplacedBy != nil:
		f.revoke(now, func(t model.RefreshToken) bool { return t.FamilyID == old.FamilyID })
		return model.RefreshToken{}, model.ErrTokenReuse
	case !now.Before(old.ExpiresAt):
		return model.RefreshToken{}, model.ErrTokenInvalid
	}
	next.UserID, next.FamilyID = old.UserID, old.FamilyID
	f.tokens[next.TokenHash] = next
	old.ReplacedBy = &next.ID
	f.tokens[oldHash] = old
	return next, nil
}

func (f *fakeStore) RefreshTokenByHash(_ context.Context, hash string) (model.RefreshToken, error) {
	if err := f.fail["RefreshTokenByHash"]; err != nil {
		return model.RefreshToken{}, err
	}
	t, ok := f.tokens[hash]
	if !ok {
		return model.RefreshToken{}, model.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) RevokeFamily(_ context.Context, familyID string, now time.Time) error {
	if err := f.fail["RevokeFamily"]; err != nil {
		return err
	}
	f.revoke(now, func(t model.RefreshToken) bool { return t.FamilyID == familyID })
	return nil
}

func (f *fakeStore) revoke(now time.Time, match func(model.RefreshToken) bool) {
	for h, t := range f.tokens {
		if t.RevokedAt == nil && match(t) {
			t.RevokedAt = &now
			f.tokens[h] = t
		}
	}
}

type fakeRevoker struct {
	jtis     []string
	sessions []string
	ttl      time.Duration
	err      error
	calls    int    // of RevokeSessions
	onCall   func() // runs at the start of RevokeSessions, if set
}

func (f *fakeRevoker) RevokeSessions(_ context.Context, sessionIDs []string, ttl time.Duration) error {
	f.calls++
	if f.onCall != nil {
		f.onCall()
	}
	if f.err != nil {
		return f.err
	}
	f.sessions, f.ttl = append(f.sessions, sessionIDs...), ttl
	return nil
}

func (f *fakeRevoker) Revoke(_ context.Context, jti string, _ time.Time) error {
	if f.err != nil {
		return f.err
	}
	f.jtis = append(f.jtis, jti)
	return nil
}

// fakeLimiter returns the result set for the key, and otherwise allows with
// limit-1 tokens left.
type fakeLimiter struct {
	results map[string]ratelimit.Result
	keys    []string
	rules   []ratelimit.Rule
}

func (f *fakeLimiter) Allow(_ context.Context, key string, r ratelimit.Rule) ratelimit.Result {
	f.keys = append(f.keys, key)
	f.rules = append(f.rules, r)
	if res, ok := f.results[key]; ok {
		return res
	}
	return ratelimit.Result{Evaluated: true, Allowed: true, Limit: r.Rate, Remaining: r.Rate - 1}
}

func (f *fakeLimiter) reset() { f.keys, f.rules = nil, nil }
