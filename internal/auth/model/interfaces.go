package model

import (
	"context"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// Store persists users and refresh tokens.
type Store interface {
	// CreateUser inserts u, whose email the caller has lowercased. If the email
	// or username is taken, ignoring case, it returns a ConflictError with the
	// field "email" or "username".
	CreateUser(ctx context.Context, u User) error
	// UserByID returns the user, or ErrNotFound.
	UserByID(ctx context.Context, id string) (User, error)
	// UserByEmail returns the user with the email, ignoring case, or
	// ErrNotFound.
	UserByEmail(ctx context.Context, email string) (User, error)
	// UserByUsername returns the user with the username, ignoring case, or
	// ErrNotFound.
	UserByUsername(ctx context.Context, username string) (User, error)
	// UsersByIDs returns the users that exist among ids, in no particular order.
	// Unknown IDs are omitted, and a repeated ID returns one user.
	UsersByIDs(ctx context.Context, ids []string) ([]User, error)
	// UpdateUser applies the non-nil fields of p, sets UpdatedAt to now and
	// returns the updated user. The caller has lowercased the email. It returns
	// ErrNotFound, or a ConflictError with the field "email" or "username".
	UpdateUser(ctx context.Context, id string, p UserPatch, now time.Time) (User, error)
	// SetPasswordRevokeOthers sets the password hash of the user and revokes all
	// of the user's refresh token families except keepFamily, in one
	// transaction. It returns ErrNotFound if there is no such user.
	SetPasswordRevokeOthers(ctx context.Context, userID, hash, keepFamily string, now time.Time) error
	// InsertRefreshToken stores the first token of a family.
	InsertRefreshToken(ctx context.Context, t RefreshToken) error
	// RotateRefreshToken replaces the token with the hash oldHash by next, in
	// one transaction. The store gives next the UserID and FamilyID of the old
	// token, sets ReplacedBy on the old one, and returns next as stored.
	//
	// If the old token is revoked or already replaced, it revokes the whole
	// family, commits that, and returns ErrTokenReuse. If it is unknown, or
	// expired at now, it returns ErrTokenInvalid.
	RotateRefreshToken(ctx context.Context, oldHash string, next RefreshToken, now time.Time) (RefreshToken, error)
	// RefreshTokenByHash returns the record, even if it is revoked, replaced or
	// expired. It returns ErrNotFound if there is none.
	RefreshTokenByHash(ctx context.Context, hash string) (RefreshToken, error)
	// RevokeFamily revokes every token of the family that isn't revoked yet. An
	// unknown family is not an error.
	RevokeFamily(ctx context.Context, familyID string, now time.Time) error
}

// Service is the business logic of the auth service. Its input has passed the
// checks of the request schemas.
type Service interface {
	// Register creates a user, storing the email lowercase. It issues no tokens.
	// A taken email or username returns a ConflictError with the field "email"
	// or "username".
	Register(ctx context.Context, in RegisterInput) (User, error)
	// Login starts a session. The Result is the state of the login rate limit
	// with the fewest remaining tokens, for the response headers, and is set on
	// errors too. An unknown account and a wrong password return the same
	// unauthenticated *apperr.Error, and a limited request a rate_limited one.
	Login(ctx context.Context, in LoginInput) (Tokens, ratelimit.Result, error)
	// Refresh rotates the refresh token and returns a new pair. It returns
	// ErrTokenInvalid for an unknown or expired token, and ErrTokenReuse for a
	// revoked or replaced one, after revoking its whole family.
	Refresh(ctx context.Context, refreshToken string) (Tokens, error)
	// Logout revokes the family of refreshToken and the access token of p. An
	// unknown, expired or revoked refresh token, or one of another user, is
	// ignored, and the access token is still revoked.
	Logout(ctx context.Context, p authn.Principal, refreshToken string) error
	// Me returns the signed-in user, or ErrNotFound.
	Me(ctx context.Context, userID string) (User, error)
	// UpdateMe changes the profile, storing the email lowercase. It returns
	// ErrNotFound, or a ConflictError with the field "email" or "username".
	UpdateMe(ctx context.Context, userID string, in UpdateProfileInput) (User, error)
	// ChangePassword sets the password and revokes all of the user's other
	// refresh token families, keeping the session of p. A wrong current password
	// returns a validation_failed *apperr.Error on current_password.
	ChangePassword(ctx context.Context, p authn.Principal, current, next string) error
	// JWKS returns the public keys that verify access tokens.
	JWKS() authn.JWKSet
	// GetUser returns the user, or ErrNotFound.
	GetUser(ctx context.Context, id string) (User, error)
	// LookupUser returns the user by email or username, ignoring case. Exactly
	// one of them is not empty. It returns ErrNotFound if there is none.
	LookupUser(ctx context.Context, email, username string) (User, error)
	// BatchGetUsers returns the users that exist among ids, in no particular
	// order. Unknown IDs are omitted.
	BatchGetUsers(ctx context.Context, ids []string) ([]User, error)
}
