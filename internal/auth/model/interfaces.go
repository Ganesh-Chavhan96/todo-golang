package model

import (
	"context"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/authn"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/ratelimit"
)

// Store persists users and refresh tokens.
//
// Its methods return only the sentinel errors of this package, a ConflictError,
// or other errors, which are internal failures.
//
// The times it returns are in UTC at TimePrecision (microseconds), the
// precision of sqlitex.FormatTime. The caller passes times, including now,
// through TruncateTime, so a value used in a write equals what a later read
// returns.
type Store interface {
	// CreateUser inserts u. The caller sets every field, including ID (a
	// UUIDv7), CreatedAt and UpdatedAt, and has lowercased the email. If the
	// email or username is taken, ignoring case, it returns a ConflictError with
	// the field "email" or "username".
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
	// UpdateUser applies the non-nil fields of p, sets UpdatedAt = now and
	// returns the updated user. The caller has lowercased the email. It returns
	// ErrNotFound, or a ConflictError with the field "email" or "username".
	UpdateUser(ctx context.Context, id string, p UserPatch, now time.Time) (User, error)
	// SetPasswordRevokeOthers does this in one transaction: it sets the password
	// hash of the user and UpdatedAt = now, and sets RevokedAt = now on every
	// non-revoked token of the user whose FamilyID != keepFamily. It returns
	// ErrNotFound if there is no such user.
	//
	// Before the commit it calls revoke with the families of the user, other
	// than keepFamily, that got a token at or after issuedSince, revoked or not.
	// It doesn't call it if there are none. If revoke fails, nothing is changed
	// and the error matches the one of revoke. revoke runs inside the write
	// transaction, so it must do no I/O: the caller does that after the commit.
	SetPasswordRevokeOthers(ctx context.Context, userID, hash, keepFamily string, now, issuedSince time.Time,
		revoke func(ctx context.Context, familyIDs []string) error) error
	// InsertRefreshToken stores the first token of a family. The caller sets ID,
	// UserID, FamilyID, TokenHash, ExpiresAt and CreatedAt. RevokedAt and
	// ReplacedBy are nil.
	InsertRefreshToken(ctx context.Context, t RefreshToken) error
	// RotateRefreshToken replaces the token with the hash oldHash by next. The
	// caller sets ID, TokenHash, ExpiresAt and CreatedAt of next. Its UserID and
	// FamilyID are ignored and copied from the old token.
	//
	// It makes these checks in this order, in one transaction with the writes:
	//
	//  1. No token has oldHash: return ErrTokenInvalid.
	//  2. The old token is revoked (RevokedAt is set) or already replaced
	//     (ReplacedBy is set): set RevokedAt = now on every non-revoked token of
	//     its family, commit that, and return ErrTokenReuse. This applies even
	//     if the old token is also expired.
	//  3. The old token is expired (!now.Before(ExpiresAt)): return
	//     ErrTokenInvalid.
	//  4. Otherwise insert next, set only ReplacedBy on the old token, to the ID
	//     of next (its RevokedAt stays nil), and return next as stored.
	RotateRefreshToken(ctx context.Context, oldHash string, next RefreshToken, now time.Time) (RefreshToken, error)
	// RefreshTokenByHash returns the record, even if it is revoked, replaced or
	// expired. It returns ErrNotFound if there is none.
	RefreshTokenByHash(ctx context.Context, hash string) (RefreshToken, error)
	// RevokeFamily sets RevokedAt = now on every token of the family that isn't
	// revoked yet. An unknown family is not an error.
	RevokeFamily(ctx context.Context, familyID string, now time.Time) error
}

// Service is the business logic of the auth service.
//
// # Input
//
// The transports (REST and gRPC) do all request validation, and Service assumes
// validated input. They trim display_name before checking that it is non-blank
// and its length, and pass the trimmed value. The gRPC transport also checks
// that BatchGetUsers has 1 to 100 IDs, each a UUID, and that LookupUser has
// exactly one of email and username.
//
// Service lowercases the email in Register, UpdateMe and LookupUser, and the
// identifier in Login if it contains '@'. It also bounds how many argon2
// computations run at once.
//
// It takes now through TruncateTime before using it, so a time it returns from
// a write equals what a later read returns.
//
// # Errors
//
// Every expected failure of a Service method is an *apperr.Error, and any other
// error is an internal one (500). The transports never match the errors of the
// Store; Service maps them:
//
//	Failure                                           apperr code (status)
//	ErrTokenInvalid or ErrTokenReuse                  unauthenticated (401)
//	ConflictError                                     conflict (409), see below
//	ErrNotFound in Me, UpdateMe or ChangePassword     unauthenticated (401), the user is gone
//	ErrNotFound in GetUser or LookupUser              not_found (404, gRPC NOT_FOUND)
//	Wrong credentials in Login                        unauthenticated (401)
//	Rate limit exceeded                               rate_limited (429)
//	Wrong current password in ChangePassword          validation_failed (400) on current_password
//	Failed Valkey revocation write in Logout          unavailable (503), a SQLite failure is internal
//	or ChangePassword
//	Failed Valkey revocation write after reuse        unauthenticated (401), only logged
//	No argon2 slot before the deadline of ctx         unavailable (503)
//
// The details of a conflict are one apperr.Detail, whose Field is "email" or
// "username" and whose Issue is "already taken".
type Service interface {
	// Register creates a user, storing the email lowercase. A nil DisplayName
	// means the username. It issues no tokens. A taken email or username is a
	// conflict.
	Register(ctx context.Context, in RegisterInput) (User, error)
	// Login starts a session. The Result is the state of the login rate limit
	// with the fewest remaining tokens, for the response headers, and is set on
	// errors too. An unknown account and a wrong password return the same
	// unauthenticated error, with one generic message.
	Login(ctx context.Context, in LoginInput) (Tokens, ratelimit.Result, error)
	// Refresh rotates the refresh token and returns a new pair. An unknown,
	// expired, revoked or replaced token is unauthenticated. A revoked or
	// replaced one, even if also expired, first revokes its whole family (see
	// Store.RotateRefreshToken), and reuse also revokes the access tokens of
	// that family, only logging a failure to do so.
	Refresh(ctx context.Context, refreshToken string) (Tokens, error)
	// Logout revokes the session of p and the family of refreshToken, each with
	// its access tokens, and the access token of p. An unknown or expired
	// refresh token, or one of another user, is ignored, and the access token is
	// still revoked. An already revoked one still has the access tokens of its
	// family revoked. If the Valkey revocation write fails it returns
	// unavailable, and Logout is safe to retry. A SQLite failure is internal.
	Logout(ctx context.Context, p authn.Principal, refreshToken string) error
	// Me returns the signed-in user.
	Me(ctx context.Context, userID string) (User, error)
	// UpdateMe changes the profile, storing the email lowercase. A taken email
	// or username is a conflict.
	UpdateMe(ctx context.Context, userID string, in UpdateProfileInput) (User, error)
	// ChangePassword sets the password and revokes all of the user's other
	// refresh token families and the access tokens of those sessions, keeping
	// the session of p. The access token revocation is written after the commit.
	// If it still fails after retries it returns unavailable, but the password
	// and family revocation stay committed: retry with next as current.
	ChangePassword(ctx context.Context, p authn.Principal, current, next string) error
	// JWKS returns the public keys that verify access tokens.
	JWKS() authn.JWKSet
	// GetUser returns the user.
	GetUser(ctx context.Context, id string) (User, error)
	// LookupUser returns the user by email or username, ignoring case. Exactly
	// one of them is not empty.
	LookupUser(ctx context.Context, email, username string) (User, error)
	// BatchGetUsers returns the users that exist among ids, in no particular
	// order. Unknown IDs are omitted, and a repeated ID returns one user.
	BatchGetUsers(ctx context.Context, ids []string) ([]User, error)
}
