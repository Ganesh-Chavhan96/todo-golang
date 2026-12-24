package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var (
	// The clock is finer than the Store and not in UTC.
	clock = time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.FixedZone("x", 3600))
	now   = model.TruncateTime(clock)

	ann = model.UserSummary{ID: "ann", Username: "ann", DisplayName: "Ann"}
	sam = model.UserSummary{ID: "sam", Username: "sam", DisplayName: "Sam"}
)

type env struct {
	*Service
	store *fakeStore
	users *fakeUsers
	log   *bytes.Buffer
}

func invitation(id string, createdAt time.Time) model.InvitationRecord {
	return model.InvitationRecord{
		Invitation: model.Invitation{
			ID: id, ProjectID: "p1", InviterID: "ann", InviteeID: "sam",
			Status: model.InvitationPending, CreatedAt: createdAt, ExpiresAt: createdAt.Add(model.InviteTTL),
		},
		ProjectName: "Home",
	}
}

func newEnv(t *testing.T) env {
	t.Helper()
	codec, err := cursor.New([]config.CursorKey{{Version: "1", Key: []byte("test-key-test-key-test-key-12345")}})
	if err != nil {
		t.Fatal(err)
	}
	e := env{
		store: &fakeStore{
			fail:        map[string]error{},
			role:        model.RoleOwner,
			invitations: []model.InvitationRecord{invitation("i1", now)},
		},
		users: &fakeUsers{users: map[string]model.UserSummary{"ann": ann, "sam": sam}},
		log:   &bytes.Buffer{},
	}
	e.Service, err = New(Deps{
		Store: e.store, Users: e.users, Cursor: codec,
		Now:    func() time.Time { return clock },
		Logger: slog.New(slog.NewTextHandler(e.log, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// operations calls each method with valid input.
var operations = map[string]func(env) error{
	"ListProjects": func(e env) error {
		_, err := e.ListProjects(context.Background(), "ann", model.PageRequest{Limit: 25})
		return err
	},
	"CreateProject": func(e env) error {
		_, err := e.CreateProject(context.Background(), "ann", model.CreateProjectInput{Name: "Home"})
		return err
	},
	"GetProject": func(e env) error {
		_, err := e.GetProject(context.Background(), "ann", "p1")
		return err
	},
	"UpdateProject": func(e env) error {
		_, err := e.UpdateProject(context.Background(), "ann", "p1", model.ProjectPatch{})
		return err
	},
	"DeleteProject": func(e env) error { return e.DeleteProject(context.Background(), "ann", "p1") },
	"ListMembers": func(e env) error {
		_, err := e.ListMembers(context.Background(), "ann", "p1", model.PageRequest{Limit: 25})
		return err
	},
	"RemoveMember": func(e env) error { return e.RemoveMember(context.Background(), "ann", "p1", "sam") },
	"LeaveProject": func(e env) error { return e.LeaveProject(context.Background(), "sam", "p1") },
	"ListProjectInvitations": func(e env) error {
		_, err := e.ListProjectInvitations(context.Background(), "ann", "p1", model.PageRequest{Limit: 25})
		return err
	},
	"CreateInvitation": func(e env) error {
		_, err := e.CreateInvitation(context.Background(), "ann", "p1", "sam")
		return err
	},
	"CancelInvitation": func(e env) error { return e.CancelInvitation(context.Background(), "ann", "p1", "i1") },
	"ListMyInvitations": func(e env) error {
		_, err := e.ListMyInvitations(context.Background(), "sam", model.PageRequest{Limit: 25})
		return err
	},
	"AcceptInvitation": func(e env) error {
		_, err := e.AcceptInvitation(context.Background(), "sam", "i1")
		return err
	},
	"DeclineInvitation": func(e env) error {
		_, err := e.DeclineInvitation(context.Background(), "sam", "i1")
		return err
	},
}

func wantError(t *testing.T, err error, status int, code apperr.Code, message string) {
	t.Helper()
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok {
		t.Fatalf("error %v is not an *apperr.Error", err)
	}
	if e.Status != status || e.Code != code || e.Message != message {
		t.Fatalf("error = %d %s %q, want %d %s %q", e.Status, e.Code, e.Message, status, code, message)
	}
}

func TestNew(t *testing.T) {
	e := newEnv(t)
	for _, d := range []Deps{
		{Users: e.users, Cursor: e.cursor},
		{Store: e.store, Cursor: e.cursor},
		{Store: e.store, Users: e.users},
	} {
		if _, err := New(d); err == nil {
			t.Errorf("New(%+v) has no error", d)
		}
	}
	s, err := New(Deps{Store: e.store, Users: e.users, Cursor: e.cursor})
	if err != nil || s.now == nil || s.logger == nil {
		t.Fatalf("defaults: %v", err)
	}
}

func TestStoreErrors(t *testing.T) {
	conflict := func(r model.ConflictReason) error { return model.ConflictError{Reason: r} }
	type row struct {
		op, method string
		err        error
		status     int
		code       apperr.Code
		message    string
	}
	notFound := func(op, method, message string) row {
		return row{op, method, model.ErrNotFound, 404, apperr.CodeNotFound, message}
	}
	forbidden := func(op string) row {
		return row{op, op, model.ErrForbidden, 403, apperr.CodeForbidden, ownerOnly}
	}
	conflicted := func(op string, r model.ConflictReason, message string) row {
		return row{op, op, conflict(r), 409, apperr.CodeConflict, message}
	}
	rows := []row{
		notFound("GetProject", "Project", "project not found"),
		notFound("UpdateProject", "UpdateProject", "project not found"),
		notFound("DeleteProject", "TrashProject", "project not found"),
		notFound("ListMembers", "Project", "project not found"),
		notFound("RemoveMember", "RemoveMember", "not found"),
		notFound("LeaveProject", "LeaveProject", "project not found"),
		notFound("ListProjectInvitations", "Project", "project not found"),
		notFound("CreateInvitation", "Project", "project not found"),
		notFound("CreateInvitation", "CreateInvitation", "project not found"),
		notFound("CancelInvitation", "CancelInvitation", "invitation not found"),
		notFound("AcceptInvitation", "Invitation", "invitation not found"),
		notFound("AcceptInvitation", "AcceptInvitation", "invitation not found"),
		notFound("DeclineInvitation", "Invitation", "invitation not found"),
		notFound("DeclineInvitation", "DeclineInvitation", "invitation not found"),
		forbidden("UpdateProject"),
		{"DeleteProject", "TrashProject", model.ErrForbidden, 403, apperr.CodeForbidden, ownerOnly},
		forbidden("RemoveMember"),
		forbidden("CreateInvitation"),
		forbidden("CancelInvitation"),
		conflicted("CreateInvitation", model.ReasonAlreadyMember, "the user is already a member"),
		conflicted("CreateInvitation", model.ReasonInvitationPending, "the user already has a pending invitation"),
		conflicted("CancelInvitation", model.ReasonNotPending, "the invitation isn't pending"),
		conflicted("CancelInvitation", model.ReasonExpired, "the invitation has expired"),
		conflicted("AcceptInvitation", model.ReasonNotPending, "the invitation isn't pending"),
		conflicted("AcceptInvitation", model.ReasonExpired, "the invitation has expired"),
		conflicted("DeclineInvitation", model.ReasonNotPending, "the invitation isn't pending"),
		conflicted("DeclineInvitation", model.ReasonExpired, "the invitation has expired"),
		conflicted("LeaveProject", model.ReasonOwnerCannotLeave, "the owner can't leave the project"),
		conflicted("RemoveMember", model.ReasonOwnerCannotBeRemoved, "the owner can't be removed"),
	}
	for _, r := range rows {
		t.Run(r.op+"/"+r.method+"/"+r.err.Error(), func(t *testing.T) {
			e := newEnv(t)
			e.store.fail[r.method] = r.err
			wantError(t, operations[r.op](e), r.status, r.code, r.message)
		})
	}
}

// Every Store call of every method turns an unknown failure into a 500.
func TestStoreFailures(t *testing.T) {
	cause := errors.New("disk full")
	for name, op := range operations {
		ok := newEnv(t)
		if err := op(ok); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, method := range ok.store.calls {
			e := newEnv(t)
			e.store.fail[method] = cause
			err := op(e)
			wantError(t, err, 500, apperr.CodeInternal, "internal server error")
			if !errors.Is(err, cause) {
				t.Errorf("%s/%s: %v has no cause", name, method, err)
			}
		}
	}
}

func TestAuthOutage(t *testing.T) {
	down := apperr.Unavailable("try again later")
	for _, tc := range []struct{ op, call string }{
		{"ListMembers", "batch"},
		{"ListProjectInvitations", "batch"},
		{"ListMyInvitations", "batch"},
		{"CreateInvitation", "lookup"},
		{"CreateInvitation", "batch"},
		{"AcceptInvitation", "batch"},
		{"DeclineInvitation", "batch"},
	} {
		t.Run(tc.op+"/"+tc.call, func(t *testing.T) {
			e := newEnv(t)
			if tc.call == "lookup" {
				e.users.lookupErr = down
			} else {
				e.users.batchErr = down
			}
			// The outage is reported even if the write would be a conflict.
			e.store.fail["AcceptInvitation"] = model.ConflictError{Reason: model.ReasonExpired}
			if err := operations[tc.op](e); !errors.Is(err, down) {
				t.Fatalf("error = %v", err)
			}
			for _, write := range []string{"CreateInvitation", "AcceptInvitation", "DeclineInvitation"} {
				if slices.Contains(e.store.calls, write) {
					t.Errorf("Store.%s was called", write)
				}
			}
		})
	}
}

func TestCreateProject(t *testing.T) {
	e := newEnv(t)
	got, err := e.CreateProject(context.Background(), "ann", model.CreateProjectInput{Name: "Home", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	if id, err := uuid.Parse(got.ID); err != nil || id.Version() != 7 {
		t.Errorf("ID %q is not a UUIDv7", got.ID)
	}
	want := model.Project{ID: got.ID, OwnerID: "ann", Name: "Home", Description: "d", CreatedAt: now, UpdatedAt: now}
	if !reflect.DeepEqual(e.store.project, want) || !reflect.DeepEqual(got, model.ProjectView{Project: want, Role: model.RoleOwner}) {
		t.Errorf("got %+v, stored %+v", got, e.store.project)
	}
}

func TestProjectReadsAndWrites(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	got, err := e.GetProject(ctx, "ann", "p1")
	if err != nil || got.ID != "p1" || got.Role != model.RoleOwner {
		t.Errorf("GetProject = %+v, %v", got, err)
	}

	name := "New"
	patch := model.ProjectPatch{Name: &name}
	got, err = e.UpdateProject(ctx, "ann", "p1", patch)
	if err != nil || got.ID != "p1" || e.store.patch != patch {
		t.Errorf("UpdateProject = %+v, %v", got, err)
	}

	for op, ids := range map[string][]string{
		"UpdateProject":     {"p1", "ann"},
		"DeleteProject":     {"p1", "ann"},
		"RemoveMember":      {"p1", "ann", "sam"},
		"LeaveProject":      {"p1", "sam"},
		"CancelInvitation":  {"p1", "i1", "ann"},
		"AcceptInvitation":  {"i1", "sam"},
		"DeclineInvitation": {"i1", "sam"},
	} {
		e := newEnv(t)
		if err := operations[op](e); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if !slices.Equal(e.store.ids, ids) || e.store.now != now {
			t.Errorf("%s: Store got %v at %v, want %v at %v", op, e.store.ids, e.store.now, ids, now)
		}
	}
}

func TestCreateInvitation(t *testing.T) {
	for _, tc := range []struct{ identifier, email, username string }{
		{"Sam@Example.com", "Sam@Example.com", ""},
		{"sam", "", "sam"},
	} {
		e := newEnv(t)
		got, err := e.CreateInvitation(context.Background(), "ann", "p1", tc.identifier)
		if err != nil {
			t.Fatal(err)
		}
		if want := [][2]string{{tc.email, tc.username}}; !slices.Equal(e.users.lookups, want) {
			t.Errorf("Lookup calls = %v, want %v", e.users.lookups, want)
		}
		if id, err := uuid.Parse(got.ID); err != nil || id.Version() != 7 {
			t.Errorf("ID %q is not a UUIDv7", got.ID)
		}
		inv := model.Invitation{
			ID: got.ID, ProjectID: "p1", InviterID: "ann", InviteeID: "sam",
			Status: model.InvitationPending, CreatedAt: now, ExpiresAt: now.Add(model.InviteTTL),
		}
		want := model.InvitationView{Invitation: inv, ProjectName: "Home", Inviter: ann, Invitee: sam}
		if !reflect.DeepEqual(e.store.invite, inv) || !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, stored %+v", got, e.store.invite)
		}
	}
}

func TestCreateInvitationRefused(t *testing.T) {
	t.Run("collaborator", func(t *testing.T) {
		for _, op := range []string{"CreateInvitation", "ListProjectInvitations"} {
			e := newEnv(t)
			e.store.role = model.RoleCollaborator
			wantError(t, operations[op](e), 403, apperr.CodeForbidden, ownerOnly)
			if len(e.users.lookups)+len(e.users.batches) != 0 || !slices.Equal(e.store.calls, []string{"Project"}) {
				t.Errorf("%s: went on after the role check: %v", op, e.store.calls)
			}
		}
	})
	t.Run("non-member", func(t *testing.T) {
		e := newEnv(t)
		e.store.fail["Project"] = model.ErrNotFound
		wantError(t, operations["CreateInvitation"](e), 404, apperr.CodeNotFound, "project not found")
		if len(e.users.lookups)+len(e.users.batches) != 0 {
			t.Error("the directory was called")
		}
	})
	t.Run("unknown invitee", func(t *testing.T) {
		e := newEnv(t)
		e.users.lookupErr = model.ErrUserNotFound
		err := operations["CreateInvitation"](e)
		wantError(t, err, 400, apperr.CodeValidationFailed, "invalid request")
		got, _ := errors.AsType[*apperr.Error](err)
		want := []apperr.Detail{{Field: "identifier", Issue: "no registered user matches"}}
		if !slices.Equal(got.Details, want) {
			t.Errorf("details = %v", got.Details)
		}
		if slices.Contains(e.store.calls, "CreateInvitation") {
			t.Error("Store.CreateInvitation was called")
		}
	})
}

func TestRespond(t *testing.T) {
	ctx := context.Background()
	for status, respond := range map[model.InvitationStatus]func(env, string) (model.InvitationView, error){
		model.InvitationAccepted: func(e env, u string) (model.InvitationView, error) { return e.AcceptInvitation(ctx, u, "i1") },
		model.InvitationDeclined: func(e env, u string) (model.InvitationView, error) { return e.DeclineInvitation(ctx, u, "i1") },
	} {
		e := newEnv(t)
		got, err := respond(e, "sam")
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != status || got.RespondedAt == nil || *got.RespondedAt != now ||
			got.Inviter != ann || got.Invitee != sam || got.ProjectName != "Home" {
			t.Errorf("%s: got %+v", status, got)
		}

		e = newEnv(t)
		_, err = respond(e, "ann")
		wantError(t, err, 404, apperr.CodeNotFound, "invitation not found")
		if len(e.users.batches) != 0 || !slices.Equal(e.store.calls, []string{"Invitation"}) {
			t.Errorf("%s: went on for another user: %v", status, e.store.calls)
		}
	}
}

func TestListProjectsPages(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	got, err := e.ListProjects(ctx, "ann", model.PageRequest{Limit: 2})
	if err != nil || got.Items == nil || len(got.Items) != 0 || got.NextCursor != nil {
		t.Fatalf("empty = %+v, %v", got, err)
	}

	for _, id := range []string{"p3", "p2", "p1"} {
		e.store.projects = append(e.store.projects, model.ProjectView{Project: model.Project{ID: id}})
	}
	first, err := e.ListProjects(ctx, "ann", model.PageRequest{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.NextCursor == nil || e.store.limit != 2 {
		t.Fatalf("first = %+v, limit %d, %v", first, e.store.limit, err)
	}
	last, err := e.ListProjects(ctx, "ann", model.PageRequest{Cursor: *first.NextCursor, Limit: 2})
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != "p1" || last.NextCursor != nil {
		t.Fatalf("last = %+v, %v", last, err)
	}
	all, err := e.ListProjects(ctx, "ann", model.PageRequest{Limit: 3})
	if err != nil || len(all.Items) != 3 || all.NextCursor != nil {
		t.Fatalf("exactly full = %+v, %v", all, err)
	}
}

func TestListMembersPages(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.store.members = []model.Member{
		{UserID: "ann", Role: model.RoleOwner, JoinedAt: now},
		{UserID: "gone", Role: model.RoleCollaborator, JoinedAt: now.Add(time.Microsecond)},
		{UserID: "sam", Role: model.RoleCollaborator, JoinedAt: now.Add(time.Second)},
	}
	first, err := e.ListMembers(ctx, "ann", "p1", model.PageRequest{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	// A user that auth doesn't know keeps the ID only.
	want := []model.MemberView{
		{User: ann, Role: model.RoleOwner, JoinedAt: now},
		{User: model.UserSummary{ID: "gone"}, Role: model.RoleCollaborator, JoinedAt: now.Add(time.Microsecond)},
	}
	if !reflect.DeepEqual(first.Items, want) || first.NextCursor == nil || e.store.limit != 2 {
		t.Fatalf("first = %+v", first)
	}
	if !reflect.DeepEqual(e.users.batches, [][]string{{"ann", "gone"}}) {
		t.Errorf("BatchGet calls = %v", e.users.batches)
	}
	last, err := e.ListMembers(ctx, "ann", "p1", model.PageRequest{Cursor: *first.NextCursor, Limit: 2})
	if err != nil || len(last.Items) != 1 || last.Items[0].User != sam || last.NextCursor != nil {
		t.Fatalf("last = %+v, %v", last, err)
	}
}

func TestListInvitations(t *testing.T) {
	ctx := context.Background()
	for name, list := range map[string]func(env, model.PageRequest) (model.Page[model.InvitationView], error){
		"project": func(e env, p model.PageRequest) (model.Page[model.InvitationView], error) {
			return e.ListProjectInvitations(ctx, "ann", "p1", p)
		},
		"inbox": func(e env, p model.PageRequest) (model.Page[model.InvitationView], error) {
			return e.ListMyInvitations(ctx, "sam", p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			live := invitation("i3", now.Add(-model.InviteTTL+time.Microsecond))
			atExpiry := invitation("i2", now.Add(-model.InviteTTL))
			old := invitation("i1", now.Add(-2*model.InviteTTL))
			old.Status = model.InvitationDeclined
			e.store.invitations = []model.InvitationRecord{live, atExpiry, old}

			first, err := list(e, model.PageRequest{Limit: 2})
			if err != nil || len(first.Items) != 2 || first.NextCursor == nil || e.store.limit != 2 {
				t.Fatalf("first = %+v, %v", first, err)
			}
			if a, b := first.Items[0], first.Items[1]; a.Status != model.InvitationPending ||
				b.Status != model.InvitationExpired || a.Inviter != ann || a.Invitee != sam || a.ProjectName != "Home" {
				t.Errorf("items = %+v", first.Items)
			}
			if !reflect.DeepEqual(e.users.batches, [][]string{{"ann", "sam"}}) {
				t.Errorf("BatchGet calls = %v", e.users.batches)
			}
			last, err := list(e, model.PageRequest{Cursor: *first.NextCursor, Limit: 2})
			if err != nil || len(last.Items) != 1 || last.Items[0].Status != model.InvitationDeclined || last.NextCursor != nil {
				t.Fatalf("last = %+v, %v", last, err)
			}
		})
	}
}

func TestForeignCursor(t *testing.T) {
	ctx := context.Background()
	lists := map[string]func(e env, parent, cur string) (*string, error){
		"projects": func(e env, parent, cur string) (*string, error) {
			p, err := e.ListProjects(ctx, parent, model.PageRequest{Cursor: cur, Limit: 1})
			return p.NextCursor, err
		},
		"members": func(e env, parent, cur string) (*string, error) {
			p, err := e.ListMembers(ctx, "ann", parent, model.PageRequest{Cursor: cur, Limit: 1})
			return p.NextCursor, err
		},
		"project invitations": func(e env, parent, cur string) (*string, error) {
			p, err := e.ListProjectInvitations(ctx, "ann", parent, model.PageRequest{Cursor: cur, Limit: 1})
			return p.NextCursor, err
		},
		"inbox": func(e env, parent, cur string) (*string, error) {
			p, err := e.ListMyInvitations(ctx, parent, model.PageRequest{Cursor: cur, Limit: 1})
			return p.NextCursor, err
		},
	}
	e := newEnv(t)
	e.store.projects = make([]model.ProjectView, 2)
	e.store.members = make([]model.Member, 2)
	e.store.invitations = []model.InvitationRecord{invitation("i2", now), invitation("i1", now)}

	for from, issue := range lists {
		next, err := issue(e, "a", "")
		if err != nil || next == nil {
			t.Fatalf("%s: %v", from, err)
		}
		for to, use := range lists {
			for _, parent := range []string{"a", "b"} {
				if to == from && parent == "a" {
					continue
				}
				e.store.calls = nil
				_, err := use(e, parent, *next)
				wantError(t, err, 400, apperr.CodeInvalidCursor, "the cursor is invalid")
				if len(e.store.calls) != 0 {
					t.Errorf("%s cursor on %s: Store was read: %v", from, to, e.store.calls)
				}
			}
		}
	}
}

func TestNoPersonalDataInLogs(t *testing.T) {
	e := newEnv(t)
	e.users.users = map[string]model.UserSummary{"sam": sam}
	if _, err := e.CreateInvitation(context.Background(), "ann", "p1", "sam@example.com"); err != nil {
		t.Fatal(err)
	}
	if got := e.log.String(); !bytes.Contains(e.log.Bytes(), []byte("user_id=ann")) ||
		bytes.Contains(e.log.Bytes(), []byte("example.com")) {
		t.Errorf("log = %q", got)
	}
}
