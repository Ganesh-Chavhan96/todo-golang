package model

import (
	"context"
	"time"
)

// Store persists projects, members and invitations, and writes their events.
//
// Its methods return only ErrNotFound, ErrForbidden, a ConflictError, or other
// errors, which are internal failures.
//
// # Transactions
//
// Reads use the read pool and check no roles, except that Project checks
// membership. The Service checks access with Project before a list read.
//
// Each write method is one transaction on the writer connection (see
// sqlitex.WithTx). It reads membership, role and state inside that transaction,
// even if the Service has checked them already, and makes its checks in the
// order listed on the method. The change and its events (events.Insert, on the
// same transaction) commit together or not at all. A method that returns an
// error has changed nothing and written no event. No method calls the auth
// service.
//
// "Live and visible" below means: the project exists, its DeletedAt is nil, and
// the actor has a member row in it. If not, the method returns ErrNotFound,
// so a non-member can't tell a hidden project from a missing one.
//
// # Time
//
// The Store never reads the clock. The caller passes times, including now,
// through TruncateTime. The Store writes them with sqlitex.FormatTime and
// returns them in UTC, so a value used in a write equals what a later read
// returns. An event of a write has OccurredAt = now and ActorID = the actor.
//
// # Lists
//
// after is the key of the last item of the previous page, or nil for the first
// page. limit is the page size, at least 1. A list returns up to limit+1 rows,
// in the order of its key type, so that the caller can tell whether there is a
// next page. An empty result is not an error.
type Store interface {
	// ListProjects returns the live projects in which userID is a member, with
	// that user's Role and the Shared flag.
	ListProjects(ctx context.Context, userID string, after *ProjectKey, limit int) ([]ProjectView, error)
	// Project returns the project with the Role of userID and the Shared flag.
	// It returns ErrNotFound unless the project is live and visible to userID.
	Project(ctx context.Context, projectID, userID string) (ProjectView, error)
	// ListMembers returns the members of the project, including the owner. It
	// checks neither the project nor the caller.
	ListMembers(ctx context.Context, projectID string, after *MemberKey, limit int) ([]Member, error)
	// ListProjectInvitations returns the invitations of the project, of every
	// status. It checks neither the project nor the caller.
	ListProjectInvitations(ctx context.Context, projectID string, after *InvitationKey, limit int) ([]InvitationRecord, error)
	// ListUserInvitations returns the invitations sent to inviteeID, of every
	// status, including those of trashed projects.
	ListUserInvitations(ctx context.Context, inviteeID string, after *InvitationKey, limit int) ([]InvitationRecord, error)
	// Invitation returns the invitation, also when its project is trashed, or
	// ErrNotFound. It checks no caller.
	Invitation(ctx context.Context, invitationID string) (InvitationRecord, error)

	// CreateProject inserts p and the owner member row (user p.OwnerID, role
	// owner, JoinedAt p.CreatedAt) in one transaction. The actor is p.OwnerID.
	// The caller sets ID, OwnerID, Name, Description, CreatedAt and UpdatedAt;
	// DeletedAt and DeletedBy are nil. It emits ProjectCreated.
	CreateProject(ctx context.Context, p Project) error
	// UpdateProject applies the non-nil fields of patch, sets UpdatedAt = now
	// even if no value differs, emits ProjectUpdated and returns the project.
	//
	// Checks, in order: the project is live and visible to actorID, else
	// ErrNotFound; actorID is the owner, else ErrForbidden.
	UpdateProject(ctx context.Context, projectID, actorID string, patch ProjectPatch, now time.Time) (ProjectView, error)
	// TrashProject moves the project to the trash.
	//
	// Checks, in order: the project is live and visible to actorID, else
	// ErrNotFound; actorID is the owner, else ErrForbidden.
	//
	// Then, in the same transaction:
	//
	//  1. Set DeletedAt = now and DeletedBy = actorID on the project. Its
	//     UpdatedAt doesn't change.
	//  2. On each live todo of the project, set deleted_at = now, deleted_by =
	//     actorID and trashed_with_project = 1. Its version and updated_at don't
	//     change, and it gets no event. Todos already in the trash don't change.
	//  3. Set the status of each pending invitation with expires_at <= now to
	//     expired, with no event.
	//  4. Set the status of each remaining pending invitation to cancelled and
	//     responded_at = now, and emit one InviteCancelled for each.
	//  5. Emit ProjectTrashed.
	//
	// Members keep their rows.
	TrashProject(ctx context.Context, projectID, actorID string, now time.Time) error
	// RemoveMember removes the collaborator userID.
	//
	// Checks, in order: the project is live and visible to actorID, else
	// ErrNotFound; actorID is the owner, else ErrForbidden; userID is a member,
	// else ErrNotFound; userID isn't the owner, else ConflictError
	// ReasonOwnerCannotBeRemoved.
	//
	// Then, in the same transaction: on every todo of the project assigned to
	// userID, including trashed ones, set assignee_id = NULL, version =
	// version+1 and updated_at = now, and emit one TodoAssigned for each; delete
	// the member row; emit MemberRemoved.
	RemoveMember(ctx context.Context, projectID, actorID, userID string, now time.Time) error
	// LeaveProject removes actorID from the project.
	//
	// Checks, in order: the project is live and visible to actorID, else
	// ErrNotFound; actorID isn't the owner, else ConflictError
	// ReasonOwnerCannotLeave.
	//
	// Then it does what RemoveMember does for actorID, but emits MemberLeft
	// instead of MemberRemoved.
	LeaveProject(ctx context.Context, projectID, actorID string, now time.Time) error
	// CreateInvitation inserts inv and returns it as stored, with the project
	// name. The actor is inv.InviterID and now is inv.CreatedAt. The caller sets
	// ID, ProjectID, InviterID, InviteeID, Status (pending), CreatedAt and
	// ExpiresAt (CreatedAt+InviteTTL); RespondedAt is nil.
	//
	// Checks, in order: the project is live and visible to the inviter, else
	// ErrNotFound; the inviter is the owner, else ErrForbidden; the invitee
	// isn't a member, else ConflictError ReasonAlreadyMember. Then it sets the
	// status of each pending invitation of this project and invitee with
	// expires_at <= now to expired (responded_at stays NULL, no event). If a
	// pending one remains, it returns ConflictError ReasonInvitationPending.
	// Otherwise it inserts inv and emits MemberInvited.
	CreateInvitation(ctx context.Context, inv Invitation) (InvitationRecord, error)
	// CancelInvitation sets the status to cancelled and RespondedAt = now, and
	// emits InviteCancelled.
	//
	// Checks, in order: the project is live and visible to actorID, else
	// ErrNotFound; actorID is the owner, else ErrForbidden; the invitation
	// exists and belongs to projectID, else ErrNotFound; its effective status
	// isn't expired, else ConflictError ReasonExpired; it is pending, else
	// ConflictError ReasonNotPending.
	CancelInvitation(ctx context.Context, projectID, invitationID, actorID string, now time.Time) error
	// AcceptInvitation sets the status to accepted and RespondedAt = now, adds
	// actorID as a collaborator with JoinedAt = now, emits InviteAccepted and
	// returns the invitation.
	//
	// Checks, in order: the invitation exists and actorID is its invitee, else
	// ErrNotFound; its effective status isn't expired, else ConflictError
	// ReasonExpired; it is pending, else ConflictError ReasonNotPending. A
	// trashed project has no pending invitations (see TrashProject), so
	// accepting one of its invitations is a conflict. An expired invitation
	// isn't changed.
	AcceptInvitation(ctx context.Context, invitationID, actorID string, now time.Time) (InvitationRecord, error)
	// DeclineInvitation sets the status to declined and RespondedAt = now, emits
	// InviteDeclined and returns the invitation. Its checks are those of
	// AcceptInvitation.
	DeclineInvitation(ctx context.Context, invitationID, actorID string, now time.Time) (InvitationRecord, error)
}

// Service is the business logic for projects, members and invitations. It has
// one method for each REST operation of these.
//
// # Input
//
// The transport does all validation of the request shape, and the Service
// assumes validated input: userID is the caller's ID from the verified access
// token (authn.Principal.UserID), every other ID is a UUID in its canonical
// lowercase form, names are trimmed and within their limits, a ProjectPatch has
// at least one field, and PageRequest.Limit is 1 to 100.
//
// # Check order
//
// The order is: request shape (the transport, then the cursor in the Service),
// then membership (404), then role (403), then state (404 or 409). A list
// method decodes its cursor first, before it reads anything.
//
// The write methods of the Store recheck membership and role inside their
// transaction. A Service method reads access in advance only where this says
// so: before a list read, and before a call to the UserDirectory, so that a
// caller without access learns nothing from the auth service.
//
// # Users and transactions
//
// Calls to the UserDirectory are made before the write, never inside a
// transaction. So a 503 means that nothing has changed. If BatchGet omits an ID
// that is stored, the view has a UserSummary with that ID and empty Username
// and DisplayName; it isn't an error.
//
// # Ownership of fields and time
//
// The Service sets the ID of a new project or invitation (UUIDv7), its times,
// an invitation's status and ExpiresAt, and nothing is taken from the client
// for these. It has an injectable clock, Now func() time.Time (time.Now by
// default). Each method calls Now at most once, passes the result through
// TruncateTime and uses that one value for everything, including the Store
// calls and Invitation.EffectiveStatus.
//
// # Cursors
//
// The Service encodes and decodes cursors with cursor.Codec, using the Sort
// constants and a CursorFilter. The keys, in order, are: ProjectKey: ID.
// MemberKey: JoinedAt, UserID. InvitationKey: CreatedAt, ID. It asks the Store
// for PageRequest.Limit rows; if more than that come back, it drops the extra
// row and sets NextCursor from the last item kept.
//
// # Errors
//
// Every expected failure of a Service method is an *apperr.Error, and any other
// error is an internal one (500). The transport never matches the errors of the
// Store; Service maps them:
//
//	Failure                                      apperr code (status), message
//	ErrNotFound for a project                    not_found (404), "project not found"
//	ErrNotFound for a member in RemoveMember     not_found (404), "member not found"
//	ErrNotFound for an invitation                not_found (404), "invitation not found"
//	ErrForbidden                                 forbidden (403), "only the project owner can do this"
//	ReasonAlreadyMember                          conflict (409), "the user is already a member"
//	ReasonInvitationPending                      conflict (409), "the user already has a pending invitation"
//	ReasonNotPending                             conflict (409), "the invitation isn't pending"
//	ReasonExpired                                conflict (409), "the invitation has expired"
//	ReasonOwnerCannotLeave                       conflict (409), "the owner can't leave the project"
//	ReasonOwnerCannotBeRemoved                   conflict (409), "the owner can't be removed"
//	ErrUserNotFound in CreateInvitation          validation_failed (400), see CreateInvitation
//	A cursor that cursor.Codec rejects           invalid_cursor (400), as cursor returns it
//	The UserDirectory is unavailable             unavailable (503), as the directory returns it
//
// The Store returns one ErrNotFound. In RemoveMember, where it can mean the
// project or the member, the Service may use "not found" instead of telling
// them apart. A conflict has no details.
type Service interface {
	// ListProjects lists the caller's live projects, newest first. It needs no
	// user lookup.
	ListProjects(ctx context.Context, userID string, page PageRequest) (Page[ProjectView], error)
	// CreateProject creates a project owned by the caller and returns it with
	// Role owner and Shared false. Store: CreateProject.
	CreateProject(ctx context.Context, userID string, in CreateProjectInput) (ProjectView, error)
	// GetProject returns the project. A member of either role may call it, and
	// anyone else gets not_found. Store: Project.
	GetProject(ctx context.Context, userID, projectID string) (ProjectView, error)
	// UpdateProject changes the name or description. Owner only. Store:
	// UpdateProject.
	UpdateProject(ctx context.Context, userID, projectID string, in ProjectPatch) (ProjectView, error)
	// DeleteProject moves the project to the trash. Owner only. Store:
	// TrashProject.
	DeleteProject(ctx context.Context, userID, projectID string) error
	// ListMembers lists the members, oldest first. Any member may call it. It
	// decodes the cursor, checks access with Store.Project, calls
	// Store.ListMembers and then UserDirectory.BatchGet.
	ListMembers(ctx context.Context, userID, projectID string, page PageRequest) (Page[MemberView], error)
	// RemoveMember removes the collaborator memberID. Owner only; removing the
	// owner is a conflict. Store: RemoveMember.
	RemoveMember(ctx context.Context, userID, projectID, memberID string) error
	// LeaveProject removes the caller from the project. The owner gets a
	// conflict. Store: LeaveProject.
	LeaveProject(ctx context.Context, userID, projectID string) error
	// ListProjectInvitations lists the invitations of the project, newest
	// first. Owner only. It decodes the cursor, checks access with
	// Store.Project (not_found, then forbidden), calls
	// Store.ListProjectInvitations and then UserDirectory.BatchGet, and sets
	// each effective status.
	ListProjectInvitations(ctx context.Context, userID, projectID string, page PageRequest) (Page[InvitationView], error)
	// CreateInvitation invites a user. Owner only. identifier is an email if it
	// contains '@', and a username otherwise. In order:
	//
	//  1. Store.Project: not_found for a non-member, forbidden for a
	//     collaborator.
	//  2. UserDirectory.Lookup of the invitee. ErrUserNotFound is
	//     validation_failed with the message "invalid request" and one detail:
	//     Field "identifier", Issue "no registered user matches".
	//  3. UserDirectory.BatchGet of the inviter.
	//  4. Store.CreateInvitation, which rechecks access and returns the
	//     conflicts. Inviting oneself is ReasonAlreadyMember.
	CreateInvitation(ctx context.Context, userID, projectID, identifier string) (InvitationView, error)
	// CancelInvitation cancels a pending invitation of the project. Owner only.
	// An expired one is a conflict. Store: CancelInvitation.
	CancelInvitation(ctx context.Context, userID, projectID, invitationID string) error
	// ListMyInvitations is the caller's inbox, newest first, of every status.
	// It decodes the cursor, calls Store.ListUserInvitations and then
	// UserDirectory.BatchGet, and sets each effective status.
	ListMyInvitations(ctx context.Context, userID string, page PageRequest) (Page[InvitationView], error)
	// AcceptInvitation makes the invitee a collaborator. Anyone but the invitee
	// gets not_found, and an invitation that isn't pending, or has expired, is a
	// conflict. In order:
	//
	//  1. Store.Invitation: not_found if it is missing or the caller isn't the
	//     invitee.
	//  2. UserDirectory.BatchGet of the inviter and invitee, which never change.
	//     So an unavailable directory is reported before a state conflict.
	//  3. Store.AcceptInvitation, which checks again and returns the conflicts.
	AcceptInvitation(ctx context.Context, userID, invitationID string) (InvitationView, error)
	// DeclineInvitation declines the invitation, with the steps of
	// AcceptInvitation and Store.DeclineInvitation.
	DeclineInvitation(ctx context.Context, userID, invitationID string) (InvitationView, error)
}
