// Package model holds the domain types of the todo service and the interfaces
// of its store, service and user directory.
package model

import "time"

// InviteTTL is how long an invitation can be answered. ExpiresAt is CreatedAt
// plus InviteTTL.
const InviteTTL = 7 * 24 * time.Hour

// Role is the role of a member in one project.
type Role string

// The roles. A project has exactly one owner.
const (
	RoleOwner        Role = "owner"
	RoleCollaborator Role = "collaborator"
)

// InvitationStatus is the status of an invitation.
type InvitationStatus string

// The invitation statuses.
const (
	InvitationPending   InvitationStatus = "pending"
	InvitationAccepted  InvitationStatus = "accepted"
	InvitationDeclined  InvitationStatus = "declined"
	InvitationCancelled InvitationStatus = "cancelled"
	InvitationExpired   InvitationStatus = "expired"
)

// Project is a stored project.
type Project struct {
	ID          string // UUIDv7
	OwnerID     string
	Name        string // trimmed
	Description string // "" if there is none
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time // nil while the project isn't in the trash
	DeletedBy   *string    // set exactly when DeletedAt is
}

// ProjectView is a live project as one member sees it.
type ProjectView struct {
	Project
	Role   Role // of the caller
	Shared bool // at least one collaborator is a member
}

// Member is a stored project membership.
type Member struct {
	ProjectID string
	UserID    string
	Role      Role
	JoinedAt  time.Time
}

// UserSummary is the public part of a user, which the auth service owns.
type UserSummary struct {
	ID          string
	Username    string
	DisplayName string
}

// MemberView is a member with the user's details.
type MemberView struct {
	User     UserSummary
	Role     Role
	JoinedAt time.Time
}

// Invitation is an invitation to join a project as a collaborator.
type Invitation struct {
	ID        string // UUIDv7
	ProjectID string
	InviterID string
	InviteeID string
	Status    InvitationStatus
	ExpiresAt time.Time
	CreatedAt time.Time
	// RespondedAt is set when the invitation is accepted, declined or
	// cancelled. It is nil while pending and stays nil when it expires.
	RespondedAt *time.Time
}

// EffectiveStatus returns the status of i at now: a pending invitation with
// ExpiresAt <= now is expired, and otherwise it is the stored status. Every
// check and every response uses this rule.
func (i Invitation) EffectiveStatus(now time.Time) InvitationStatus {
	if i.Status == InvitationPending && !now.Before(i.ExpiresAt) {
		return InvitationExpired
	}
	return i.Status
}

// InvitationRecord is an invitation as the Store returns it. Its Status is the
// stored one, which can still be pending after ExpiresAt.
type InvitationRecord struct {
	Invitation
	// ProjectName is the current name of the project, also when the project is
	// in the trash.
	ProjectName string
}

// InvitationView is an invitation as the Service returns it. Its Status is the
// effective one (see Invitation.EffectiveStatus). The fields InviterID and
// InviteeID equal Inviter.ID and Invitee.ID.
type InvitationView struct {
	Invitation
	ProjectName string
	Inviter     UserSummary
	Invitee     UserSummary
}

// ProjectPatch is a change to a project. A nil field doesn't change.
type ProjectPatch struct {
	Name        *string // trimmed
	Description *string
}

// CreateProjectInput is a ProjectCreate request.
type CreateProjectInput struct {
	Name        string // trimmed
	Description string // "" if it was omitted
}

// PageRequest asks for one page of a list.
type PageRequest struct {
	Cursor string // "" for the first page
	Limit  int    // 1 to 100; the transport applies the default of 25
}

// Page is one page of a list.
type Page[T any] struct {
	Items      []T     // never nil, so that it marshals to []
	NextCursor *string // nil on the last page
}

// ProjectKey is the position of a project in the project list, which is ordered
// by ID descending (newest first). The next page holds IDs below it.
type ProjectKey struct {
	ID string
}

// MemberKey is the position of a member in the member list, which is ordered by
// (JoinedAt, UserID) ascending. The next page holds rows above it.
type MemberKey struct {
	JoinedAt time.Time
	UserID   string
}

// InvitationKey is the position of an invitation in the project list and the
// inbox, both ordered by (CreatedAt, ID) descending. The next page holds rows
// below it.
type InvitationKey struct {
	CreatedAt time.Time
	ID        string
}

// The sort names of the cursors.
const (
	SortProjects    = "id_desc"
	SortMembers     = "joined_at_asc"
	SortInvitations = "created_at_desc"
)

// The endpoint names in cursor filters.
const (
	EndpointProjects           = "projects"
	EndpointMembers            = "members"
	EndpointProjectInvitations = "project_invitations"
	EndpointInbox              = "inbox"
)

// CursorFilter is the filter of every cursor, so that a cursor of one list
// isn't accepted by another.
type CursorFilter struct {
	Endpoint string `json:"endpoint"`
	// ParentID is the project ID for the member and project invitation lists,
	// and the caller's user ID for the project list and the inbox.
	ParentID string `json:"parent_id"`
}
