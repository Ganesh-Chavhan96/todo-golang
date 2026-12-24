package model

import "errors"

// The sentinel errors of the Store and the UserDirectory. Match them with
// errors.Is. The Service maps them to *apperr.Error, as its doc comment says,
// so the transports never see them.
var (
	// ErrNotFound means that the thing doesn't exist, or that the actor may not
	// know that it exists.
	ErrNotFound = errors.New("not found")
	// ErrForbidden means that the actor is a member but lacks the role.
	ErrForbidden = errors.New("forbidden")
	// ErrUserNotFound is returned by the UserDirectory only.
	ErrUserNotFound = errors.New("user not found")
)

// ConflictReason says why the state doesn't allow a write.
type ConflictReason string

// The conflict reasons.
const (
	ReasonAlreadyMember        ConflictReason = "already_member"          // the invitee is a member
	ReasonInvitationPending    ConflictReason = "invitation_pending"      // an unexpired pending invitation exists
	ReasonNotPending           ConflictReason = "not_pending"             // accepted, declined or cancelled
	ReasonExpired              ConflictReason = "expired"                 // effective status is expired
	ReasonOwnerCannotLeave     ConflictReason = "owner_cannot_leave"      // the owner tried to leave
	ReasonOwnerCannotBeRemoved ConflictReason = "owner_cannot_be_removed" // the target of a removal is the owner
)

// ConflictError reports a state that doesn't allow a write. It is returned as a
// value, so match it with errors.AsType[ConflictError].
type ConflictError struct {
	Reason ConflictReason
}

// Error implements error.
func (e ConflictError) Error() string { return "conflict: " + string(e.Reason) }
