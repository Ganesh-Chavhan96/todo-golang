package model

import "context"

// UserDirectory reads user details from the auth service. The implementation is
// the auth gRPC client, which gives each call a deadline of 2 s. It is safe for
// concurrent use.
//
// The only errors are ErrUserNotFound and an *apperr.Error with the code
// unavailable. Every failure of a call, including a timeout, is unavailable.
// Invalid input is ErrUserNotFound.
//
// Never call it inside a write transaction: there is one writer connection, and
// a slow call would block every write.
type UserDirectory interface {
	// Lookup returns the user with the email or the username, ignoring case.
	// Exactly one of the two is not empty. It returns ErrUserNotFound if no
	// user matches.
	Lookup(ctx context.Context, email, username string) (UserSummary, error)
	// BatchGet returns the users that exist among ids, keyed by ID. It removes
	// duplicates and calls auth in chunks of 100. Unknown IDs are missing from
	// the map. With no IDs it makes no call and returns an empty map. If any
	// chunk fails, it returns the error and no users.
	BatchGet(ctx context.Context, ids []string) (map[string]UserSummary, error)
}
