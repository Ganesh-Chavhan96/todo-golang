// Package model holds the domain types of the auth service and the interfaces
// of its store and service layers.
package model

import "time"

// User is an account.
type User struct {
	ID           string // UUIDv7
	Email        string // stored lowercase
	Username     string // unique ignoring case
	PasswordHash string `json:"-"`
	DisplayName  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// UserPatch is a change to a User. A nil field doesn't change.
type UserPatch struct {
	Email       *string
	Username    *string
	DisplayName *string
}

// RefreshToken is the stored record of a refresh token. The token itself isn't
// kept.
type RefreshToken struct {
	ID         string
	UserID     string
	FamilyID   string // the session, which is the sid claim of its access tokens
	TokenHash  string `json:"-"`
	ExpiresAt  time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time // nil while not revoked
	ReplacedBy *string    // ID of the token it was rotated to, or nil
}

// Tokens is a new token pair, the body of a TokenResponse.
type Tokens struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"` // "Bearer"
	ExpiresIn        int    `json:"expires_in"` // seconds
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int    `json:"refresh_expires_in"` // seconds
}

// RegisterInput is a RegisterRequest.
type RegisterInput struct {
	Email       string
	Username    string
	Password    string  `json:"-"`
	DisplayName *string // nil means omitted, and the username is used
}

// LoginInput is a LoginRequest and the address it came from.
type LoginInput struct {
	Identifier string // email or username, in any case
	Password   string `json:"-"`
	ClientIP   string
}

// UpdateProfileInput is an UpdateProfileRequest. A nil field doesn't change.
type UpdateProfileInput struct {
	Email       *string
	Username    *string
	DisplayName *string
}
