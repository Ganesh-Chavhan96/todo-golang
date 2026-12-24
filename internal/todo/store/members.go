package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func listMembersQuery(projectID string, after *model.MemberKey, limit int) (string, []any) {
	query := "SELECT project_id, user_id, role, joined_at FROM project_members WHERE project_id = ?"
	args := []any{projectID}
	if after != nil {
		query += " AND (joined_at, user_id) > (?, ?)"
		args = append(args, sqlitex.FormatTime(after.JoinedAt), after.UserID)
	}
	return query + " ORDER BY joined_at, user_id LIMIT ?", append(args, limit+1)
}

// ListMembers implements model.Store.
func (s *Store) ListMembers(ctx context.Context, projectID string, after *model.MemberKey, limit int) ([]model.Member, error) {
	query, args := listMembersQuery(projectID, after, limit)
	members, err := collect(ctx, s.db.Read, scanMember, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	return members, nil
}

func scanMember(row scanner) (model.Member, error) {
	var (
		m        model.Member
		joinedAt string
	)
	err := row.Scan(&m.ProjectID, &m.UserID, &m.Role, &joinedAt)
	if err != nil {
		return model.Member{}, err
	}
	if m.JoinedAt, err = parseTime("project_members.joined_at", joinedAt); err != nil {
		return model.Member{}, err
	}
	return m, nil
}

func insertMember(ctx context.Context, tx *sql.Tx, projectID, userID string, role model.Role, joinedAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO project_members (project_id, user_id, role, joined_at) VALUES (?, ?, ?, ?)",
		projectID, userID, string(role), sqlitex.FormatTime(joinedAt))
	return err
}

// memberRole returns the role of userID in the project, or model.ErrNotFound.
func memberRole(ctx context.Context, tx *sql.Tx, projectID, userID string) (model.Role, error) {
	var role model.Role
	err := tx.QueryRowContext(ctx,
		"SELECT role FROM project_members WHERE project_id = ? AND user_id = ?", projectID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", model.ErrNotFound
	}
	return role, err
}

// RemoveMember implements model.Store.
func (s *Store) RemoveMember(ctx context.Context, projectID, actorID, userID string, now time.Time) error {
	return s.write(ctx, "remove member", func(tx *sql.Tx) error {
		if _, err := ownedProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		role, err := memberRole(ctx, tx, projectID, userID)
		if err != nil {
			return err
		}
		if role == model.RoleOwner {
			return model.ConflictError{Reason: model.ReasonOwnerCannotBeRemoved}
		}
		if err := dropMember(ctx, tx, projectID, actorID, userID, now); err != nil {
			return err
		}
		return emit(ctx, tx, projectID, events.MemberRemoved, actorID, now,
			events.MemberRemovedData{UserID: userID})
	})
}

// LeaveProject implements model.Store.
func (s *Store) LeaveProject(ctx context.Context, projectID, actorID string, now time.Time) error {
	return s.write(ctx, "leave project", func(tx *sql.Tx) error {
		p, err := visibleProject(ctx, tx, projectID, actorID)
		if err != nil {
			return err
		}
		if p.Role == model.RoleOwner {
			return model.ConflictError{Reason: model.ReasonOwnerCannotLeave}
		}
		if err := dropMember(ctx, tx, projectID, actorID, actorID, now); err != nil {
			return err
		}
		return emit(ctx, tx, projectID, events.MemberLeft, actorID, now,
			events.MemberLeftData{UserID: actorID})
	})
}

type assignedTodo struct{ id, title string }

func scanAssignedTodo(row scanner) (assignedTodo, error) {
	var t assignedTodo
	err := row.Scan(&t.id, &t.title)
	return t, err
}

// dropMember unassigns every todo of userID in the project, including trashed
// ones, with one TodoAssigned each, and deletes the member row.
func dropMember(ctx context.Context, tx *sql.Tx, projectID, actorID, userID string, now time.Time) error {
	todos, err := collect(ctx, tx, scanAssignedTodo,
		"SELECT id, title FROM todos WHERE project_id = ? AND assignee_id = ? ORDER BY id", projectID, userID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todos SET assignee_id = NULL, version = version + 1, updated_at = ?
		 WHERE project_id = ? AND assignee_id = ?`,
		sqlitex.FormatTime(now), projectID, userID); err != nil {
		return err
	}
	for _, t := range todos {
		if err := emit(ctx, tx, projectID, events.TodoAssigned, actorID, now,
			events.TodoAssignedData{TodoID: t.id, Title: t.title, PreviousAssigneeID: &userID}); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx,
		"DELETE FROM project_members WHERE project_id = ? AND user_id = ?", projectID, userID)
	return err
}
