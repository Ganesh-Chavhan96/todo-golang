package service

import (
	"context"
	"slices"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// fakeStore returns canned data and records its calls. fail holds the error
// that the method of that name returns.
type fakeStore struct {
	fail  map[string]error
	calls []string

	role        model.Role
	projects    []model.ProjectView
	members     []model.Member
	invitations []model.InvitationRecord

	// Arguments of the last calls.
	ids     []string // of the last write
	now     time.Time
	limit   int
	project model.Project
	patch   model.ProjectPatch
	invite  model.Invitation
}

func (f *fakeStore) call(name string) error {
	f.calls = append(f.calls, name)
	return f.fail[name]
}

func (f *fakeStore) write(name string, now time.Time, ids ...string) error {
	f.now, f.ids = now, ids
	return f.call(name)
}

// page returns up to limit+1 rows after the one that isAfter matches.
func page[T any](rows []T, limit int, first bool, isAfter func(T) bool) []T {
	if !first {
		rows = rows[slices.IndexFunc(rows, isAfter)+1:]
	}
	return rows[:min(len(rows), limit+1)]
}

func (f *fakeStore) ListProjects(_ context.Context, _ string, after *model.ProjectKey, limit int) ([]model.ProjectView, error) {
	f.limit = limit
	if err := f.call("ListProjects"); err != nil {
		return nil, err
	}
	return page(f.projects, limit, after == nil, func(p model.ProjectView) bool { return p.ID == after.ID }), nil
}

func (f *fakeStore) Project(_ context.Context, projectID, _ string) (model.ProjectView, error) {
	if err := f.call("Project"); err != nil {
		return model.ProjectView{}, err
	}
	return model.ProjectView{Project: model.Project{ID: projectID}, Role: f.role}, nil
}

func (f *fakeStore) ListMembers(_ context.Context, _ string, after *model.MemberKey, limit int) ([]model.Member, error) {
	f.limit = limit
	if err := f.call("ListMembers"); err != nil {
		return nil, err
	}
	return page(f.members, limit, after == nil, func(m model.Member) bool {
		return m.UserID == after.UserID && m.JoinedAt.Equal(after.JoinedAt)
	}), nil
}

func (f *fakeStore) list(name string, after *model.InvitationKey, limit int) ([]model.InvitationRecord, error) {
	f.limit = limit
	if err := f.call(name); err != nil {
		return nil, err
	}
	return page(f.invitations, limit, after == nil, func(r model.InvitationRecord) bool {
		return r.ID == after.ID && r.CreatedAt.Equal(after.CreatedAt)
	}), nil
}

func (f *fakeStore) ListProjectInvitations(_ context.Context, _ string, after *model.InvitationKey, limit int) ([]model.InvitationRecord, error) {
	return f.list("ListProjectInvitations", after, limit)
}

func (f *fakeStore) ListUserInvitations(_ context.Context, _ string, after *model.InvitationKey, limit int) ([]model.InvitationRecord, error) {
	return f.list("ListUserInvitations", after, limit)
}

func (f *fakeStore) Invitation(context.Context, string) (model.InvitationRecord, error) {
	if err := f.call("Invitation"); err != nil {
		return model.InvitationRecord{}, err
	}
	return f.invitations[0], nil
}

func (f *fakeStore) CreateProject(_ context.Context, p model.Project) error {
	f.project = p
	return f.call("CreateProject")
}

func (f *fakeStore) UpdateProject(_ context.Context, projectID, actorID string, patch model.ProjectPatch, now time.Time) (model.ProjectView, error) {
	f.patch = patch
	if err := f.write("UpdateProject", now, projectID, actorID); err != nil {
		return model.ProjectView{}, err
	}
	return model.ProjectView{Project: model.Project{ID: projectID, UpdatedAt: now}, Role: model.RoleOwner}, nil
}

func (f *fakeStore) TrashProject(_ context.Context, projectID, actorID string, now time.Time) error {
	return f.write("TrashProject", now, projectID, actorID)
}

func (f *fakeStore) RemoveMember(_ context.Context, projectID, actorID, userID string, now time.Time) error {
	return f.write("RemoveMember", now, projectID, actorID, userID)
}

func (f *fakeStore) LeaveProject(_ context.Context, projectID, actorID string, now time.Time) error {
	return f.write("LeaveProject", now, projectID, actorID)
}

func (f *fakeStore) CreateInvitation(_ context.Context, inv model.Invitation) (model.InvitationRecord, error) {
	f.invite = inv
	if err := f.call("CreateInvitation"); err != nil {
		return model.InvitationRecord{}, err
	}
	return model.InvitationRecord{Invitation: inv, ProjectName: "Home"}, nil
}

func (f *fakeStore) CancelInvitation(_ context.Context, projectID, invitationID, actorID string, now time.Time) error {
	return f.write("CancelInvitation", now, projectID, invitationID, actorID)
}

func (f *fakeStore) respond(name string, status model.InvitationStatus, id, actorID string, now time.Time) (model.InvitationRecord, error) {
	if err := f.write(name, now, id, actorID); err != nil {
		return model.InvitationRecord{}, err
	}
	rec := f.invitations[0]
	rec.Status, rec.RespondedAt = status, &now
	return rec, nil
}

func (f *fakeStore) AcceptInvitation(_ context.Context, id, actorID string, now time.Time) (model.InvitationRecord, error) {
	return f.respond("AcceptInvitation", model.InvitationAccepted, id, actorID, now)
}

func (f *fakeStore) DeclineInvitation(_ context.Context, id, actorID string, now time.Time) (model.InvitationRecord, error) {
	return f.respond("DeclineInvitation", model.InvitationDeclined, id, actorID, now)
}

type fakeUsers struct {
	users               map[string]model.UserSummary
	lookupErr, batchErr error

	lookups [][2]string // email, username
	batches [][]string
}

func (f *fakeUsers) Lookup(_ context.Context, email, username string) (model.UserSummary, error) {
	f.lookups = append(f.lookups, [2]string{email, username})
	if f.lookupErr != nil {
		return model.UserSummary{}, f.lookupErr
	}
	return f.users["sam"], nil
}

func (f *fakeUsers) BatchGet(_ context.Context, ids []string) (map[string]model.UserSummary, error) {
	f.batches = append(f.batches, ids)
	if f.batchErr != nil {
		return nil, f.batchErr
	}
	found := map[string]model.UserSummary{}
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			found[id] = u
		}
	}
	return found, nil
}
