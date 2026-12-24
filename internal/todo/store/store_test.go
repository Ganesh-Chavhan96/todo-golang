package store_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

// base has a zone and nanoseconds, which the store has to drop.
var base = time.Date(2026, 3, 1, 12, 0, 0, 123456789, time.FixedZone("IST", 19800))

func at(d time.Duration) time.Time { return model.TruncateTime(base.Add(d)) }

type fixture struct {
	t  *testing.T
	db *sqlitex.DB
	s  *store.Store
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return fixture{t: t, db: db, s: store.New(db)}
}

func (f fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Write.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

// str returns the one value that query selects, with NULL as "<null>".
func (f fixture) str(query string, args ...any) string {
	f.t.Helper()
	var v sql.NullString
	if err := f.db.Read.QueryRowContext(f.t.Context(), query, args...).Scan(&v); err != nil {
		f.t.Fatal(err)
	}
	if !v.Valid {
		return "<null>"
	}
	return v.String
}

func newProject(id, owner string, when time.Time) model.Project {
	return model.Project{
		ID: id, OwnerID: owner, Name: "Name " + id, Description: "About " + id,
		CreatedAt: when, UpdatedAt: when,
	}
}

func (f fixture) project(id, owner string) {
	f.t.Helper()
	if err := f.s.CreateProject(f.t.Context(), newProject(id, owner, at(0))); err != nil {
		f.t.Fatal(err)
	}
}

func newInvitation(id, projectID, inviter, invitee string, when time.Time) model.Invitation {
	return model.Invitation{
		ID: id, ProjectID: projectID, InviterID: inviter, InviteeID: invitee,
		Status: model.InvitationPending, CreatedAt: when, ExpiresAt: when.Add(model.InviteTTL),
	}
}

func (f fixture) invite(id, projectID, invitee string, when time.Time) {
	f.t.Helper()
	if _, err := f.s.CreateInvitation(f.t.Context(), newInvitation(id, projectID, "owner", invitee, when)); err != nil {
		f.t.Fatal(err)
	}
}

// member invites userID to the project of "owner" and accepts.
func (f fixture) member(projectID, userID string, when time.Time) {
	f.t.Helper()
	id := "join-" + projectID + "-" + userID
	f.invite(id, projectID, userID, when)
	if _, err := f.s.AcceptInvitation(f.t.Context(), id, userID, when); err != nil {
		f.t.Fatal(err)
	}
}

// todo seeds a todo row; S4 has no store method for it.
func (f fixture) todo(id, projectID, assignee string, trashed bool) {
	f.t.Helper()
	var deletedAt, deletedBy *string
	if trashed {
		when, by := sqlitex.FormatTime(at(0)), "owner"
		deletedAt, deletedBy = &when, &by
	}
	f.exec(`INSERT INTO todos (id, project_id, title, assignee_id, creator_id, position, created_at, updated_at, deleted_at, deleted_by)
		VALUES (?, ?, ?, NULLIF(?, ''), 'owner', 1024, ?, ?, ?, ?)`,
		id, projectID, "Title "+id, assignee, sqlitex.FormatTime(at(0)), sqlitex.FormatTime(at(0)), deletedAt, deletedBy)
}

type event struct {
	Type, ProjectID string
	ActorID         string
	OccurredAt      string
	Data            map[string]any
}

// events returns the events written after the first skip, in seq order.
func (f fixture) events(skip int) []event {
	f.t.Helper()
	rows, err := f.db.Read.QueryContext(f.t.Context(),
		"SELECT type, project_id, payload, created_at FROM outbox ORDER BY seq LIMIT -1 OFFSET ?", skip)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			f.t.Error(err)
		}
	}()
	out := []event{}
	for rows.Next() {
		var (
			e                  event
			payload, createdAt string
			p                  events.Payload
		)
		if err := rows.Scan(&e.Type, &e.ProjectID, &payload, &createdAt); err != nil {
			f.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			f.t.Fatal(err)
		}
		if err := json.Unmarshal(p.Data, &e.Data); err != nil {
			f.t.Fatal(err)
		}
		if p.OccurredAt != createdAt {
			f.t.Errorf("occurred_at %s, created_at %s", p.OccurredAt, createdAt)
		}
		e.ActorID, e.OccurredAt = p.ActorID, p.OccurredAt
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f fixture) eventCount() int { return len(f.events(0)) }

func ev(typ events.Type, projectID, actor string, when time.Time, data map[string]any) event {
	return event{string(typ), projectID, actor, sqlitex.FormatTime(when), data}
}

func (f fixture) wantEvents(skip int, want ...event) {
	f.t.Helper()
	if got := f.events(skip); !reflect.DeepEqual(got, append([]event{}, want...)) {
		f.t.Errorf("events\n got %+v\nwant %+v", got, want)
	}
}

// wantErr checks that call fails with want and writes no event.
func (f fixture) wantErr(want error, call func() error) {
	f.t.Helper()
	before := f.eventCount()
	err := call()
	if conflict, ok := errors.AsType[model.ConflictError](want); ok {
		got, ok := errors.AsType[model.ConflictError](err)
		if !ok || got != conflict {
			f.t.Errorf("error %v, want %v", err, want)
		}
	} else if !errors.Is(err, want) {
		f.t.Errorf("error %v, want %v", err, want)
	}
	if after := f.eventCount(); after != before {
		f.t.Errorf("a failed write added %d events", after-before)
	}
}

func conflict(r model.ConflictReason) error { return model.ConflictError{Reason: r} }

func TestCreateAndUpdateProject(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := newProject("p1", "owner", base)
	p.CreatedAt, p.UpdatedAt = at(0), at(0)
	if err := f.s.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	want := model.ProjectView{Project: p, Role: model.RoleOwner}
	got, err := f.s.Project(ctx, "p1", "owner")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	members, err := f.s.ListMembers(ctx, "p1", nil, 10)
	wantMembers := []model.Member{{ProjectID: "p1", UserID: "owner", Role: model.RoleOwner, JoinedAt: at(0)}}
	if err != nil || !reflect.DeepEqual(members, wantMembers) {
		t.Fatalf("members %+v, %v", members, err)
	}
	f.wantEvents(0, ev(events.ProjectCreated, "p1", "owner", at(0),
		map[string]any{"name": "Name p1", "description": "About p1"}))

	f.member("p1", "bob", at(time.Second))
	n := f.eventCount()
	name := "New"
	got, err = f.s.UpdateProject(ctx, "p1", "owner", model.ProjectPatch{Name: &name}, at(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	want.Name, want.UpdatedAt, want.Shared = "New", at(time.Minute), true
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	f.wantEvents(n, ev(events.ProjectUpdated, "p1", "owner", at(time.Minute),
		map[string]any{"name": "New", "description": "About p1"}))

	update := func(projectID, actor string) func() error {
		return func() error {
			_, err := f.s.UpdateProject(ctx, projectID, actor, model.ProjectPatch{Name: &name}, at(time.Hour))
			return err
		}
	}
	f.wantErr(model.ErrNotFound, update("p1", "eve"))
	f.wantErr(model.ErrNotFound, update("nope", "owner"))
	f.wantErr(model.ErrForbidden, update("p1", "bob"))
	_, err = f.s.Project(ctx, "p1", "eve")
	if !errors.Is(err, model.ErrNotFound) {
		t.Errorf("Project of a non-member: %v", err)
	}
}

func TestSecondOwnerCannotExist(t *testing.T) {
	f := newFixture(t)
	f.project("p1", "owner")
	_, err := f.db.Write.ExecContext(t.Context(),
		"INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES ('p1', 'eve', 'owner', ?)",
		sqlitex.FormatTime(at(0)))
	if err == nil {
		t.Fatal("a second owner was inserted")
	}
}

func TestInvitations(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.project("p1", "owner")
	f.project("p2", "owner")

	n := f.eventCount()
	inv := newInvitation("i1", "p1", "owner", "bob", at(0))
	got, err := f.s.CreateInvitation(ctx, inv)
	want := model.InvitationRecord{Invitation: inv, ProjectName: "Name p1"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	if read, err := f.s.Invitation(ctx, "i1"); err != nil || !reflect.DeepEqual(read, want) {
		t.Errorf("read %+v, %v", read, err)
	}
	expires := sqlitex.FormatTime(inv.ExpiresAt)
	f.wantEvents(n, ev(events.MemberInvited, "p1", "owner", at(0),
		map[string]any{"invitation_id": "i1", "invitee_id": "bob", "expires_at": expires}))

	create := func(projectID, inviter, invitee string) func() error {
		return func() error {
			_, err := f.s.CreateInvitation(ctx, newInvitation("x", projectID, inviter, invitee, at(time.Second)))
			return err
		}
	}
	f.wantErr(model.ErrNotFound, create("p1", "eve", "carol"))
	f.wantErr(conflict(model.ReasonAlreadyMember), create("p1", "owner", "owner"))
	f.wantErr(conflict(model.ReasonInvitationPending), create("p1", "owner", "bob"))

	accept := func(id, actor string, when time.Time) func() error {
		return func() error { _, err := f.s.AcceptInvitation(ctx, id, actor, when); return err }
	}
	decline := func(id, actor string, when time.Time) func() error {
		return func() error { _, err := f.s.DeclineInvitation(ctx, id, actor, when); return err }
	}
	cancel := func(projectID, id, actor string, when time.Time) func() error {
		return func() error { return f.s.CancelInvitation(ctx, projectID, id, actor, when) }
	}
	f.wantErr(model.ErrNotFound, accept("i1", "eve", at(time.Second)))
	f.wantErr(model.ErrNotFound, decline("i1", "owner", at(time.Second)))
	f.wantErr(model.ErrNotFound, accept("nope", "bob", at(time.Second)))
	f.wantErr(model.ErrNotFound, cancel("p1", "i1", "eve", at(time.Second)))
	f.wantErr(model.ErrNotFound, cancel("p2", "i1", "owner", at(time.Second)))
	f.wantErr(model.ErrNotFound, cancel("p1", "nope", "owner", at(time.Second)))
	// An invitation is expired from ExpiresAt on.
	f.wantErr(conflict(model.ReasonExpired), accept("i1", "bob", inv.ExpiresAt))
	f.wantErr(conflict(model.ReasonExpired), decline("i1", "bob", inv.ExpiresAt))
	f.wantErr(conflict(model.ReasonExpired), cancel("p1", "i1", "owner", inv.ExpiresAt))

	n = f.eventCount()
	accepted, err := f.s.AcceptInvitation(ctx, "i1", "bob", at(time.Minute))
	responded := at(time.Minute)
	want.Status, want.RespondedAt = model.InvitationAccepted, &responded
	if err != nil || !reflect.DeepEqual(accepted, want) {
		t.Fatalf("accepted %+v, %v; want %+v", accepted, err, want)
	}
	if read, err := f.s.Invitation(ctx, "i1"); err != nil || !reflect.DeepEqual(read, want) {
		t.Errorf("read %+v, %v", read, err)
	}
	if p, err := f.s.Project(ctx, "p1", "bob"); err != nil || p.Role != model.RoleCollaborator || !p.Shared {
		t.Errorf("project of the invitee %+v, %v", p, err)
	}
	f.wantEvents(n, ev(events.InviteAccepted, "p1", "bob", at(time.Minute),
		map[string]any{"invitation_id": "i1", "invitee_id": "bob"}))

	f.wantErr(conflict(model.ReasonNotPending), accept("i1", "bob", at(time.Hour)))
	f.wantErr(conflict(model.ReasonNotPending), decline("i1", "bob", at(time.Hour)))
	f.wantErr(conflict(model.ReasonNotPending), cancel("p1", "i1", "owner", at(time.Hour)))
	f.wantErr(model.ErrForbidden, create("p1", "bob", "carol"))
	f.wantErr(model.ErrForbidden, cancel("p1", "i1", "bob", at(time.Hour)))
	f.wantErr(conflict(model.ReasonAlreadyMember), create("p1", "owner", "bob"))

	f.invite("i2", "p1", "carol", at(0))
	n = f.eventCount()
	declined, err := f.s.DeclineInvitation(ctx, "i2", "carol", at(time.Minute))
	if err != nil || declined.Status != model.InvitationDeclined || declined.RespondedAt == nil {
		t.Fatalf("declined %+v, %v", declined, err)
	}
	f.wantEvents(n, ev(events.InviteDeclined, "p1", "carol", at(time.Minute),
		map[string]any{"invitation_id": "i2", "invitee_id": "carol"}))

	f.invite("i3", "p1", "carol", at(time.Hour))
	n = f.eventCount()
	if err := f.s.CancelInvitation(ctx, "p1", "i3", "owner", at(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.wantEvents(n, ev(events.InviteCancelled, "p1", "owner", at(2*time.Hour),
		map[string]any{"invitation_id": "i3", "invitee_id": "carol"}))
	if got := f.str("SELECT status || ' ' || responded_at FROM invitations WHERE id = 'i3'"); got != "cancelled "+sqlitex.FormatTime(at(2*time.Hour)) {
		t.Errorf("cancelled invitation: %s", got)
	}
}

func TestReinviteAfterExpiry(t *testing.T) {
	f := newFixture(t)
	f.project("p1", "owner")
	f.invite("i1", "p1", "bob", at(0))
	n := f.eventCount()
	f.invite("i2", "p1", "bob", at(model.InviteTTL))
	old, err := f.s.Invitation(t.Context(), "i1")
	if err != nil || old.Status != model.InvitationExpired || old.RespondedAt != nil {
		t.Errorf("old invitation %+v, %v", old, err)
	}
	if got := f.events(n); len(got) != 1 || got[0].Type != string(events.MemberInvited) {
		t.Errorf("events %+v", got)
	}
	f.wantErr(conflict(model.ReasonExpired), func() error {
		_, err := f.s.AcceptInvitation(t.Context(), "i1", "bob", at(model.InviteTTL))
		return err
	})
}

func TestTrashProject(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.project("p1", "owner")
	f.member("p1", "bob", at(0))
	f.invite("stale", "p1", "old", at(-model.InviteTTL))
	f.invite("late", "p1", "dan", at(time.Second))
	f.invite("early", "p1", "carol", at(0))
	f.todo("live", "p1", "bob", false)
	f.todo("gone", "p1", "", true)

	trash := func(actor string) func() error {
		return func() error { return f.s.TrashProject(ctx, "p1", actor, at(time.Hour)) }
	}
	f.wantErr(model.ErrNotFound, trash("eve"))
	f.wantErr(model.ErrForbidden, trash("bob"))

	// A failure at the last event rolls back the whole change.
	f.exec(`CREATE TRIGGER fail BEFORE INSERT ON outbox WHEN NEW.type = 'ProjectTrashed'
		BEGIN SELECT RAISE(ABORT, 'boom'); END`)
	n := f.eventCount()
	if err := trash("owner")(); err == nil {
		t.Fatal("no error")
	}
	if f.eventCount() != n {
		t.Error("a rolled back write left outbox rows")
	}
	if got := f.str("SELECT group_concat(status) FROM invitations WHERE id IN ('stale', 'late', 'early')"); got != "pending,pending,pending" {
		t.Errorf("invitations after rollback: %s", got)
	}
	f.exec("DROP TRIGGER fail")

	if err := trash("owner")(); err != nil {
		t.Fatal(err)
	}
	f.wantEvents(n,
		ev(events.InviteCancelled, "p1", "owner", at(time.Hour), map[string]any{"invitation_id": "early", "invitee_id": "carol"}),
		ev(events.InviteCancelled, "p1", "owner", at(time.Hour), map[string]any{"invitation_id": "late", "invitee_id": "dan"}),
		ev(events.ProjectTrashed, "p1", "owner", at(time.Hour), map[string]any{"name": "Name p1"}))

	now := sqlitex.FormatTime(at(time.Hour))
	for query, want := range map[string]string{
		"SELECT deleted_at || deleted_by || updated_at FROM projects":                                     now + "owner" + sqlitex.FormatTime(at(0)),
		"SELECT status || ifnull(responded_at, '-') FROM invitations WHERE id = 'stale'":                  "expired-",
		"SELECT status || responded_at FROM invitations WHERE id = 'early'":                               "cancelled" + now,
		"SELECT deleted_at || deleted_by || trashed_with_project || version FROM todos WHERE id = 'live'": now + "owner11",
		"SELECT updated_at || assignee_id FROM todos WHERE id = 'live'":                                   sqlitex.FormatTime(at(0)) + "bob",
		"SELECT deleted_at || trashed_with_project FROM todos WHERE id = 'gone'":                          sqlitex.FormatTime(at(0)) + "0",
		"SELECT count(*) FROM project_members":                                                            "2",
	} {
		if got := f.str(query); got != want {
			t.Errorf("%s = %s, want %s", query, got, want)
		}
	}

	// A trashed project is invisible, except through its invitations.
	f.wantErr(model.ErrNotFound, trash("owner"))
	f.wantErr(model.ErrNotFound, func() error { _, err := f.s.Project(ctx, "p1", "owner"); return err })
	f.wantErr(model.ErrNotFound, func() error { return f.s.LeaveProject(ctx, "p1", "bob", at(time.Hour)) })
	f.wantErr(model.ErrNotFound, func() error { return f.s.RemoveMember(ctx, "p1", "owner", "bob", at(time.Hour)) })
	f.wantErr(model.ErrNotFound, func() error { return f.s.CancelInvitation(ctx, "p1", "early", "owner", at(time.Hour)) })
	f.wantErr(model.ErrNotFound, func() error {
		_, err := f.s.CreateInvitation(ctx, newInvitation("x", "p1", "owner", "eve", at(time.Hour)))
		return err
	})
	f.wantErr(conflict(model.ReasonNotPending), func() error {
		_, err := f.s.AcceptInvitation(ctx, "early", "carol", at(time.Hour))
		return err
	})
	if list, err := f.s.ListProjects(ctx, "owner", nil, 10); err != nil || len(list) != 0 {
		t.Errorf("list %+v, %v", list, err)
	}
	inbox, err := f.s.ListUserInvitations(ctx, "carol", nil, 10)
	if err != nil || len(inbox) != 1 || inbox[0].ProjectName != "Name p1" {
		t.Errorf("inbox %+v, %v", inbox, err)
	}
}

func TestRemoveAndLeave(t *testing.T) {
	for _, leave := range []bool{false, true} {
		name, actor, typ := "remove", "owner", events.MemberRemoved
		if leave {
			name, actor, typ = "leave", "bob", events.MemberLeft
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			f.project("p1", "owner")
			f.project("p2", "owner")
			f.member("p1", "bob", at(0))
			f.member("p1", "carol", at(0))
			f.member("p2", "bob", at(0))
			f.todo("t1", "p1", "bob", false)
			f.todo("t2", "p1", "bob", true)
			f.todo("t3", "p1", "carol", false)
			f.todo("t4", "p2", "bob", false)

			f.wantErr(model.ErrNotFound, func() error { return f.s.RemoveMember(ctx, "p1", "eve", "bob", at(time.Hour)) })
			f.wantErr(model.ErrForbidden, func() error { return f.s.RemoveMember(ctx, "p1", "carol", "bob", at(time.Hour)) })
			f.wantErr(model.ErrNotFound, func() error { return f.s.RemoveMember(ctx, "p1", "owner", "eve", at(time.Hour)) })
			f.wantErr(conflict(model.ReasonOwnerCannotBeRemoved), func() error {
				return f.s.RemoveMember(ctx, "p1", "owner", "owner", at(time.Hour))
			})
			f.wantErr(model.ErrNotFound, func() error { return f.s.LeaveProject(ctx, "p1", "eve", at(time.Hour)) })
			f.wantErr(conflict(model.ReasonOwnerCannotLeave), func() error {
				return f.s.LeaveProject(ctx, "p1", "owner", at(time.Hour))
			})

			n := f.eventCount()
			var err error
			if leave {
				err = f.s.LeaveProject(ctx, "p1", "bob", at(time.Hour))
			} else {
				err = f.s.RemoveMember(ctx, "p1", "owner", "bob", at(time.Hour))
			}
			if err != nil {
				t.Fatal(err)
			}
			assigned := func(id string) event {
				return ev(events.TodoAssigned, "p1", actor, at(time.Hour), map[string]any{
					"todo_id": id, "title": "Title " + id, "assignee_id": nil, "previous_assignee_id": "bob",
				})
			}
			f.wantEvents(n, assigned("t1"), assigned("t2"),
				ev(typ, "p1", actor, at(time.Hour), map[string]any{"user_id": "bob"}))

			unassigned := "-2" + sqlitex.FormatTime(at(time.Hour))
			untouched := "1" + sqlitex.FormatTime(at(0))
			for id, want := range map[string]string{
				"t1": unassigned, "t2": unassigned, "t3": "carol" + untouched, "t4": "bob" + untouched,
			} {
				got := f.str("SELECT ifnull(assignee_id, '-') || version || updated_at FROM todos WHERE id = ?", id)
				if got != want {
					t.Errorf("todo %s = %s, want %s", id, got, want)
				}
			}
			if _, err := f.s.Project(ctx, "p1", "bob"); !errors.Is(err, model.ErrNotFound) {
				t.Errorf("Project after %s: %v", name, err)
			}
		})
	}
}

// pages reads every page of a list and returns the IDs in order.
func pages[T, K any](t *testing.T, list func(*K, int) ([]T, error), key func(T) K, id func(T) string) []string {
	t.Helper()
	const limit = 2
	var (
		after *K
		ids   []string
	)
	for {
		items, err := list(after, limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) > limit+1 {
			t.Fatalf("%d rows for limit %d", len(items), limit)
		}
		more := len(items) > limit
		if more {
			items = items[:limit]
		}
		for _, item := range items {
			ids = append(ids, id(item))
		}
		if !more {
			return ids
		}
		k := key(items[len(items)-1])
		after = &k
	}
}

func TestPagination(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	for _, id := range []string{"p3", "p1", "p5", "p2", "p4"} {
		f.project(id, "owner")
	}
	got := pages(t,
		func(k *model.ProjectKey, n int) ([]model.ProjectView, error) {
			return f.s.ListProjects(ctx, "owner", k, n)
		},
		func(p model.ProjectView) model.ProjectKey { return model.ProjectKey{ID: p.ID} },
		func(p model.ProjectView) string { return p.ID })
	if want := []string{"p5", "p4", "p3", "p2", "p1"}; !slices.Equal(got, want) {
		t.Errorf("projects %v, want %v", got, want)
	}

	// Equal times, so that the ID decides.
	for _, u := range []string{"d", "b", "c", "a"} {
		f.member("p1", u, at(0))
	}
	got = pages(t,
		func(k *model.MemberKey, n int) ([]model.Member, error) { return f.s.ListMembers(ctx, "p1", k, n) },
		func(m model.Member) model.MemberKey {
			return model.MemberKey{JoinedAt: m.JoinedAt, UserID: m.UserID}
		},
		func(m model.Member) string { return m.UserID })
	if want := []string{"a", "b", "c", "d", "owner"}; !slices.Equal(got, want) {
		t.Errorf("members %v, want %v", got, want)
	}

	invitationKey := func(i model.InvitationRecord) model.InvitationKey {
		return model.InvitationKey{CreatedAt: i.CreatedAt, ID: i.ID}
	}
	invitationID := func(i model.InvitationRecord) string { return i.ID }
	f.invite("i-new", "p2", "zed", at(time.Second))
	for _, p := range []string{"p5", "p3", "p4", "p1"} {
		f.invite("i-"+p, p, "zed", at(0))
	}
	got = pages(t,
		func(k *model.InvitationKey, n int) ([]model.InvitationRecord, error) {
			return f.s.ListUserInvitations(ctx, "zed", k, n)
		}, invitationKey, invitationID)
	if want := []string{"i-new", "i-p5", "i-p4", "i-p3", "i-p1"}; !slices.Equal(got, want) {
		t.Errorf("inbox %v, want %v", got, want)
	}

	got = pages(t,
		func(k *model.InvitationKey, n int) ([]model.InvitationRecord, error) {
			return f.s.ListProjectInvitations(ctx, "p1", k, n)
		}, invitationKey, invitationID)
	if want := []string{"join-p1-d", "join-p1-c", "join-p1-b", "join-p1-a", "i-p1"}; !slices.Equal(got, want) {
		t.Errorf("project invitations %v, want %v", got, want)
	}
}

func TestListQueriesUseIndexes(t *testing.T) {
	f := newFixture(t)
	projects := &model.ProjectKey{ID: "p"}
	members := &model.MemberKey{JoinedAt: at(0), UserID: "u"}
	invitations := &model.InvitationKey{CreatedAt: at(0), ID: "i"}
	type q struct {
		sql  string
		args []any
	}
	query := func(sql string, args []any) q { return q{sql, args} }
	for name, query := range map[string]q{
		"projects first":            query(store.ListProjectsQuery("u", nil, 2)),
		"projects next":             query(store.ListProjectsQuery("u", projects, 2)),
		"members first":             query(store.ListMembersQuery("p", nil, 2)),
		"members next":              query(store.ListMembersQuery("p", members, 2)),
		"project invitations first": query(store.ListProjectInvitationsQuery("p", nil, 2)),
		"project invitations next":  query(store.ListProjectInvitationsQuery("p", invitations, 2)),
		"inbox first":               query(store.ListUserInvitationsQuery("u", nil, 2)),
		"inbox next":                query(store.ListUserInvitationsQuery("u", invitations, 2)),
	} {
		plan := ""
		rows, err := f.db.Read.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query.sql, query.args...)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var (
				id, parent, unused int
				detail             string
			)
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan += "\n" + detail
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(plan, "SCAN") || strings.Contains(plan, "TEMP B-TREE") || !strings.Contains(plan, "INDEX") {
			t.Errorf("%s: %s", name, plan)
		}
	}
}
