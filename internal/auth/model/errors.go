package model

import "errors"

// The errors of the Store. Match them with errors.Is. The Service maps them to
// *apperr.Error, as its doc comment says, so the transports never see them.
var (
	ErrNotFound     = errors.New("not found")
	ErrTokenInvalid = errors.New("refresh token is unknown or expired")
	ErrTokenReuse   = errors.New("refresh token was already used or revoked")
)

// ConflictError reports a value that another user has, ignoring case. It is
// returned as a value, so match it with errors.AsType[ConflictError].
type ConflictError struct {
	Field string // "email" or "username"
}

// Error implements error.
func (e ConflictError) Error() string { return e.Field + " is already taken" }
