// Package service implements the business logic of the todo service: projects,
// members and invitations (model.Service), todos, subtasks, the trash and the
// activity feed.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

const (
	projectNotFound    = "project not found"
	invitationNotFound = "invitation not found"
	// The Store can't say whether the project or the member is missing.
	memberNotFound  = "not found"
	ownerOnly       = "only the project owner can do this"
	todoNotFound    = "todo not found"
	subtaskNotFound = "subtask not found"
)

var conflictMessages = map[model.ConflictReason]string{
	model.ReasonAlreadyMember:        "the user is already a member",
	model.ReasonInvitationPending:    "the user already has a pending invitation",
	model.ReasonNotPending:           "the invitation isn't pending",
	model.ReasonExpired:              "the invitation has expired",
	model.ReasonOwnerCannotLeave:     "the owner can't leave the project",
	model.ReasonOwnerCannotBeRemoved: "the owner can't be removed",
	model.ReasonStaleVersion:         "the todo has changed; read it again and retry",
	model.ReasonProjectTrashed:       "the project is in the trash; restore the project instead",
}

// referenceIssues says what is wrong with the field of a model.ReferenceError.
var referenceIssues = map[string]string{
	model.FieldAssigneeID: "must be a member of the project",
	model.FieldBeforeID:   "must be another item in the target list",
	model.FieldAfterID:    "must be another item in the target list",
}

// Deps is what a Service needs.
type Deps struct {
	Store  model.Store
	Users  model.UserDirectory
	Cursor *cursor.Codec
	Now    func() time.Time // nil means time.Now
	Logger *slog.Logger     // nil means slog.Default()
}

// Service implements model.Service. It is safe for concurrent use.
type Service struct {
	store  model.Store
	users  model.UserDirectory
	cursor *cursor.Codec
	now    func() time.Time
	logger *slog.Logger
}

var _ model.Service = (*Service)(nil)

// New returns a Service.
func New(d Deps) (*Service, error) {
	switch {
	case d.Store == nil:
		return nil, errors.New("new todo service: no Store")
	case d.Users == nil:
		return nil, errors.New("new todo service: no Users")
	case d.Cursor == nil:
		return nil, errors.New("new todo service: no Cursor")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{store: d.Store, users: d.Users, cursor: d.Cursor, now: d.Now, logger: d.Logger}, nil
}

// ListProjects implements model.Service.
func (s *Service) ListProjects(ctx context.Context, userID string, page model.PageRequest) (model.Page[model.ProjectView], error) {
	var none model.Page[model.ProjectView]
	filter := model.CursorFilter{Endpoint: model.EndpointProjects, ParentID: userID}
	var after *model.ProjectKey
	if page.Cursor != "" {
		after = &model.ProjectKey{}
		if err := s.cursor.Decode(page.Cursor, model.SortProjects, filter, &after.ID); err != nil {
			return none, err
		}
	}
	rows, err := s.store.ListProjects(ctx, userID, after, page.Limit)
	if err != nil {
		return none, storeError("list projects", projectNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortProjects, filter, func(p model.ProjectView) []any {
		return []any{p.ID}
	})
	if err != nil {
		return none, err
	}
	return model.Page[model.ProjectView]{Items: append([]model.ProjectView{}, rows...), NextCursor: next}, nil
}

// CreateProject implements model.Service.
func (s *Service) CreateProject(ctx context.Context, userID string, in model.CreateProjectInput) (model.ProjectView, error) {
	id, err := newID()
	if err != nil {
		return model.ProjectView{}, apperr.Internal(err)
	}
	now := s.time()
	p := model.Project{
		ID:          id,
		OwnerID:     userID,
		Name:        in.Name,
		Description: in.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.store.CreateProject(ctx, p); err != nil {
		return model.ProjectView{}, storeError("create project", projectNotFound, err)
	}
	return model.ProjectView{Project: p, Role: model.RoleOwner}, nil
}

// GetProject implements model.Service.
func (s *Service) GetProject(ctx context.Context, userID, projectID string) (model.ProjectView, error) {
	p, err := s.store.Project(ctx, projectID, userID)
	if err != nil {
		return model.ProjectView{}, storeError("get project", projectNotFound, err)
	}
	return p, nil
}

// UpdateProject implements model.Service.
func (s *Service) UpdateProject(ctx context.Context, userID, projectID string, in model.ProjectPatch) (model.ProjectView, error) {
	p, err := s.store.UpdateProject(ctx, projectID, userID, in, s.time())
	if err != nil {
		return model.ProjectView{}, storeError("update project", projectNotFound, err)
	}
	return p, nil
}

// DeleteProject implements model.Service.
func (s *Service) DeleteProject(ctx context.Context, userID, projectID string) error {
	if err := s.store.TrashProject(ctx, projectID, userID, s.time()); err != nil {
		return storeError("trash project", projectNotFound, err)
	}
	return nil
}

// ListMembers implements model.Service.
func (s *Service) ListMembers(ctx context.Context, userID, projectID string, page model.PageRequest) (model.Page[model.MemberView], error) {
	var none model.Page[model.MemberView]
	filter := model.CursorFilter{Endpoint: model.EndpointMembers, ParentID: projectID}
	var after *model.MemberKey
	if page.Cursor != "" {
		after = &model.MemberKey{}
		if err := s.cursor.Decode(page.Cursor, model.SortMembers, filter, &after.JoinedAt, &after.UserID); err != nil {
			return none, err
		}
	}
	if _, err := s.GetProject(ctx, userID, projectID); err != nil {
		return none, err
	}
	rows, err := s.store.ListMembers(ctx, projectID, after, page.Limit)
	if err != nil {
		return none, storeError("list members", projectNotFound, err)
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortMembers, filter, func(m model.Member) []any {
		return []any{m.JoinedAt, m.UserID}
	})
	if err != nil {
		return none, err
	}
	ids := make([]string, len(rows))
	for i, m := range rows {
		ids[i] = m.UserID
	}
	users, err := s.summaries(ctx, ids...)
	if err != nil {
		return none, err
	}
	items := make([]model.MemberView, len(rows))
	for i, m := range rows {
		items[i] = model.MemberView{User: users[m.UserID], Role: m.Role, JoinedAt: m.JoinedAt}
	}
	return model.Page[model.MemberView]{Items: items, NextCursor: next}, nil
}

// RemoveMember implements model.Service.
func (s *Service) RemoveMember(ctx context.Context, userID, projectID, memberID string) error {
	if err := s.store.RemoveMember(ctx, projectID, userID, memberID, s.time()); err != nil {
		return storeError("remove member", memberNotFound, err)
	}
	return nil
}

// LeaveProject implements model.Service.
func (s *Service) LeaveProject(ctx context.Context, userID, projectID string) error {
	if err := s.store.LeaveProject(ctx, projectID, userID, s.time()); err != nil {
		return storeError("leave project", projectNotFound, err)
	}
	return nil
}

// ListProjectInvitations implements model.Service.
func (s *Service) ListProjectInvitations(ctx context.Context, userID, projectID string, page model.PageRequest) (model.Page[model.InvitationView], error) {
	return s.listInvitations(ctx, model.EndpointProjectInvitations, projectID, page,
		func(after *model.InvitationKey) ([]model.InvitationRecord, error) {
			if err := s.requireOwner(ctx, projectID, userID); err != nil {
				return nil, err
			}
			rows, err := s.store.ListProjectInvitations(ctx, projectID, after, page.Limit)
			if err != nil {
				return nil, storeError("list project invitations", projectNotFound, err)
			}
			return rows, nil
		})
}

// CreateInvitation implements model.Service.
func (s *Service) CreateInvitation(ctx context.Context, userID, projectID, identifier string) (model.InvitationView, error) {
	var none model.InvitationView
	if err := s.requireOwner(ctx, projectID, userID); err != nil {
		return none, err
	}
	email, username := "", identifier
	if strings.Contains(identifier, "@") {
		email, username = identifier, ""
	}
	invitee, err := s.users.Lookup(ctx, email, username)
	if errors.Is(err, model.ErrUserNotFound) {
		return none, apperr.ValidationFailed("invalid request",
			apperr.Detail{Field: "identifier", Issue: "no registered user matches"})
	}
	if err != nil {
		return none, err
	}
	users, err := s.summaries(ctx, userID)
	if err != nil {
		return none, err
	}
	id, err := newID()
	if err != nil {
		return none, apperr.Internal(err)
	}
	now := s.time()
	rec, err := s.store.CreateInvitation(ctx, model.Invitation{
		ID:        id,
		ProjectID: projectID,
		InviterID: userID,
		InviteeID: invitee.ID,
		Status:    model.InvitationPending,
		CreatedAt: now,
		ExpiresAt: now.Add(model.InviteTTL),
	})
	if err != nil {
		return none, storeError("create invitation", projectNotFound, err)
	}
	return view(rec, users[userID], invitee, now), nil
}

// CancelInvitation implements model.Service.
func (s *Service) CancelInvitation(ctx context.Context, userID, projectID, invitationID string) error {
	if err := s.store.CancelInvitation(ctx, projectID, invitationID, userID, s.time()); err != nil {
		return storeError("cancel invitation", invitationNotFound, err)
	}
	return nil
}

// ListMyInvitations implements model.Service.
func (s *Service) ListMyInvitations(ctx context.Context, userID string, page model.PageRequest) (model.Page[model.InvitationView], error) {
	return s.listInvitations(ctx, model.EndpointInbox, userID, page,
		func(after *model.InvitationKey) ([]model.InvitationRecord, error) {
			rows, err := s.store.ListUserInvitations(ctx, userID, after, page.Limit)
			if err != nil {
				return nil, storeError("list user invitations", invitationNotFound, err)
			}
			return rows, nil
		})
}

// AcceptInvitation implements model.Service.
func (s *Service) AcceptInvitation(ctx context.Context, userID, invitationID string) (model.InvitationView, error) {
	return s.respond(ctx, "accept invitation", userID, invitationID, s.store.AcceptInvitation)
}

// DeclineInvitation implements model.Service.
func (s *Service) DeclineInvitation(ctx context.Context, userID, invitationID string) (model.InvitationView, error) {
	return s.respond(ctx, "decline invitation", userID, invitationID, s.store.DeclineInvitation)
}

// respond answers an invitation with write, which is a method of the Store.
func (s *Service) respond(ctx context.Context, op, userID, invitationID string,
	write func(ctx context.Context, invitationID, actorID string, now time.Time) (model.InvitationRecord, error),
) (model.InvitationView, error) {
	var none model.InvitationView
	rec, err := s.store.Invitation(ctx, invitationID)
	if err != nil {
		return none, storeError("get invitation", invitationNotFound, err)
	}
	if rec.InviteeID != userID {
		return none, apperr.NotFound(invitationNotFound)
	}
	users, err := s.summaries(ctx, rec.InviterID, rec.InviteeID)
	if err != nil {
		return none, err
	}
	now := s.time()
	rec, err = write(ctx, invitationID, userID, now)
	if err != nil {
		return none, storeError(op, invitationNotFound, err)
	}
	return view(rec, users[rec.InviterID], users[rec.InviteeID], now), nil
}

// listInvitations returns a page of the rows that list reads after the cursor.
func (s *Service) listInvitations(ctx context.Context, endpoint, parentID string, page model.PageRequest,
	list func(after *model.InvitationKey) ([]model.InvitationRecord, error),
) (model.Page[model.InvitationView], error) {
	var none model.Page[model.InvitationView]
	filter := model.CursorFilter{Endpoint: endpoint, ParentID: parentID}
	var after *model.InvitationKey
	if page.Cursor != "" {
		after = &model.InvitationKey{}
		if err := s.cursor.Decode(page.Cursor, model.SortInvitations, filter, &after.CreatedAt, &after.ID); err != nil {
			return none, err
		}
	}
	rows, err := list(after)
	if err != nil {
		return none, err
	}
	rows, next, err := cutPage(s.cursor, rows, page.Limit, model.SortInvitations, filter, func(r model.InvitationRecord) []any {
		return []any{r.CreatedAt, r.ID}
	})
	if err != nil {
		return none, err
	}
	ids := make([]string, 0, 2*len(rows))
	for _, r := range rows {
		ids = append(ids, r.InviterID, r.InviteeID)
	}
	users, err := s.summaries(ctx, ids...)
	if err != nil {
		return none, err
	}
	now := s.time()
	items := make([]model.InvitationView, len(rows))
	for i, r := range rows {
		items[i] = view(r, users[r.InviterID], users[r.InviteeID], now)
	}
	return model.Page[model.InvitationView]{Items: items, NextCursor: next}, nil
}

// cutPage drops the rows over limit. If there were any, it returns the cursor of
// the last row kept, whose sort key values keys returns.
func cutPage[T any](codec *cursor.Codec, rows []T, limit int, sort string, filter model.CursorFilter, keys func(T) []any) ([]T, *string, error) {
	if len(rows) <= limit {
		return rows, nil, nil
	}
	rows = rows[:limit]
	next, err := codec.Encode(sort, filter, keys(rows[limit-1]))
	if err != nil {
		return nil, nil, internal("encode cursor", err)
	}
	return rows, &next, nil
}

// requireOwner returns not_found unless the project is visible to userID, and
// forbidden unless userID owns it.
func (s *Service) requireOwner(ctx context.Context, projectID, userID string) error {
	p, err := s.GetProject(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if p.Role != model.RoleOwner {
		return apperr.Forbidden(ownerOnly)
	}
	return nil
}

// summaries returns a UserSummary for each of ids, from one BatchGet. A user
// that the directory doesn't know has only the ID.
func (s *Service) summaries(ctx context.Context, ids ...string) (map[string]model.UserSummary, error) {
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	found, err := s.users.BatchGet(ctx, unique)
	if err != nil {
		return nil, err
	}
	users := make(map[string]model.UserSummary, len(unique))
	for _, id := range unique {
		u, ok := found[id]
		if !ok {
			log.FromContext(ctx, s.logger).Warn("stored user is unknown to auth", slog.String("user_id", id))
			u = model.UserSummary{ID: id}
		}
		users[id] = u
	}
	return users, nil
}

// time is now as the Store keeps it.
func (s *Service) time() time.Time { return model.TruncateTime(s.now()) }

// view is rec as the Service returns it, with its effective status at now.
func view(rec model.InvitationRecord, inviter, invitee model.UserSummary, now time.Time) model.InvitationView {
	inv := rec.Invitation
	inv.Status = inv.EffectiveStatus(now)
	return model.InvitationView{Invitation: inv, ProjectName: rec.ProjectName, Inviter: inviter, Invitee: invitee}
}

func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("new ID: %w", err)
	}
	return id.String(), nil
}

// internal wraps the cause for the logs. Clients see a generic message.
func internal(op string, err error) *apperr.Error {
	return apperr.Internal(fmt.Errorf("%s: %w", op, err))
}

// storeError maps an error of the Store. notFound is the message for
// ErrNotFound.
func storeError(op, notFound string, err error) *apperr.Error {
	switch {
	case errors.Is(err, model.ErrNotFound):
		return apperr.NotFound(notFound)
	case errors.Is(err, model.ErrForbidden):
		return apperr.Forbidden(ownerOnly)
	}
	if c, ok := errors.AsType[model.ConflictError](err); ok {
		if msg, known := conflictMessages[c.Reason]; known {
			return apperr.Conflict(msg)
		}
	}
	if r, ok := errors.AsType[model.ReferenceError](err); ok {
		if issue, known := referenceIssues[r.Field]; known {
			return apperr.ValidationFailed("invalid request", apperr.Detail{Field: r.Field, Issue: issue})
		}
	}
	return internal(op, err)
}
