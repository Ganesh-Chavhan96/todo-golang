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

// selectInvitation selects invitations with the name of their project, trashed
// or not. CROSS JOIN makes SQLite start from the invitations.
const selectInvitation = `SELECT i.id, i.project_id, i.inviter_id, i.invitee_id, i.status,
	i.expires_at, i.created_at, i.responded_at, p.name
	FROM invitations i CROSS JOIN projects p ON p.id = i.project_id`

func listProjectInvitationsQuery(projectID string, after *model.InvitationKey, limit int) (string, []any) {
	return invitationPage(" WHERE i.project_id = ?", projectID, after, limit)
}

func listUserInvitationsQuery(inviteeID string, after *model.InvitationKey, limit int) (string, []any) {
	return invitationPage(" WHERE i.invitee_id = ?", inviteeID, after, limit)
}

// invitationPage returns the query of one page of the invitations that where,
// with its argument id, selects.
func invitationPage(where, id string, after *model.InvitationKey, limit int) (string, []any) {
	query, args := selectInvitation+where, []any{id}
	if after != nil {
		query += " AND (i.created_at, i.id) < (?, ?)"
		args = append(args, sqlitex.FormatTime(after.CreatedAt), after.ID)
	}
	return query + " ORDER BY i.created_at DESC, i.id DESC LIMIT ?", append(args, limit+1)
}

// ListProjectInvitations implements model.Store.
func (s *Store) ListProjectInvitations(ctx context.Context, projectID string, after *model.InvitationKey, limit int) ([]model.InvitationRecord, error) {
	query, args := listProjectInvitationsQuery(projectID, after, limit)
	invitations, err := collect(ctx, s.db.Read, scanInvitation, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list project invitations: %w", err)
	}
	return invitations, nil
}

// ListUserInvitations implements model.Store.
func (s *Store) ListUserInvitations(ctx context.Context, inviteeID string, after *model.InvitationKey, limit int) ([]model.InvitationRecord, error) {
	query, args := listUserInvitationsQuery(inviteeID, after, limit)
	invitations, err := collect(ctx, s.db.Read, scanInvitation, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list user invitations: %w", err)
	}
	return invitations, nil
}

// Invitation implements model.Store.
func (s *Store) Invitation(ctx context.Context, invitationID string) (model.InvitationRecord, error) {
	inv, err := invitationRecord(s.db.Read.QueryRowContext(ctx, selectInvitation+" WHERE i.id = ?", invitationID))
	if err != nil {
		return model.InvitationRecord{}, fmt.Errorf("invitation: %w", err)
	}
	return inv, nil
}

// invitationRecord reads the one invitation of row, or returns
// model.ErrNotFound.
func invitationRecord(row *sql.Row) (model.InvitationRecord, error) {
	inv, err := scanInvitation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.InvitationRecord{}, model.ErrNotFound
	}
	return inv, err
}

func scanInvitation(row scanner) (model.InvitationRecord, error) {
	var (
		inv                  model.InvitationRecord
		expiresAt, createdAt string
		respondedAt          sql.NullString
	)
	err := row.Scan(&inv.ID, &inv.ProjectID, &inv.InviterID, &inv.InviteeID, &inv.Status,
		&expiresAt, &createdAt, &respondedAt, &inv.ProjectName)
	if err != nil {
		return model.InvitationRecord{}, err
	}
	if inv.ExpiresAt, err = parseTime("invitations.expires_at", expiresAt); err != nil {
		return model.InvitationRecord{}, err
	}
	if inv.CreatedAt, err = parseTime("invitations.created_at", createdAt); err != nil {
		return model.InvitationRecord{}, err
	}
	if inv.RespondedAt, err = parseNullTime("invitations.responded_at", respondedAt); err != nil {
		return model.InvitationRecord{}, err
	}
	return inv, nil
}

// CreateInvitation implements model.Store.
func (s *Store) CreateInvitation(ctx context.Context, inv model.Invitation) (model.InvitationRecord, error) {
	inv.CreatedAt, inv.ExpiresAt = model.TruncateTime(inv.CreatedAt), model.TruncateTime(inv.ExpiresAt)
	record := model.InvitationRecord{Invitation: inv}
	err := s.write(ctx, "create invitation", func(tx *sql.Tx) error {
		p, err := ownedProject(ctx, tx, inv.ProjectID, inv.InviterID)
		if err != nil {
			return err
		}
		record.ProjectName = p.Name
		_, err = memberRole(ctx, tx, inv.ProjectID, inv.InviteeID)
		if err == nil {
			return model.ConflictError{Reason: model.ReasonAlreadyMember}
		}
		if !errors.Is(err, model.ErrNotFound) {
			return err
		}
		createdAt := sqlitex.FormatTime(inv.CreatedAt)
		if _, err := tx.ExecContext(ctx,
			`UPDATE invitations SET status = 'expired'
			 WHERE project_id = ? AND invitee_id = ? AND status = 'pending' AND expires_at <= ?`,
			inv.ProjectID, inv.InviteeID, createdAt); err != nil {
			return err
		}
		var pending bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM invitations
			 WHERE project_id = ? AND invitee_id = ? AND status = 'pending')`,
			inv.ProjectID, inv.InviteeID).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return model.ConflictError{Reason: model.ReasonInvitationPending}
		}
		expiresAt := sqlitex.FormatTime(inv.ExpiresAt)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO invitations (id, project_id, inviter_id, invitee_id, status, expires_at, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			inv.ID, inv.ProjectID, inv.InviterID, inv.InviteeID, string(inv.Status), expiresAt, createdAt); err != nil {
			return err
		}
		return emit(ctx, tx, inv.ProjectID, events.MemberInvited, inv.InviterID, inv.CreatedAt,
			events.MemberInvitedData{InvitationID: inv.ID, InviteeID: inv.InviteeID, ExpiresAt: expiresAt})
	})
	if err != nil {
		return model.InvitationRecord{}, err
	}
	return record, nil
}

// CancelInvitation implements model.Store.
func (s *Store) CancelInvitation(ctx context.Context, projectID, invitationID, actorID string, now time.Time) error {
	return s.write(ctx, "cancel invitation", func(tx *sql.Tx) error {
		if _, err := ownedProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		inv, err := invitationRecord(tx.QueryRowContext(ctx,
			selectInvitation+" WHERE i.id = ? AND i.project_id = ?", invitationID, projectID))
		if err != nil {
			return err
		}
		if err := answerable(inv.Invitation, now); err != nil {
			return err
		}
		return cancelInvitation(ctx, tx, projectID, invitationID, inv.InviteeID, actorID, now)
	})
}

// answerable returns a model.ConflictError unless inv is pending at now.
func answerable(inv model.Invitation, now time.Time) error {
	switch inv.EffectiveStatus(now) {
	case model.InvitationPending:
		return nil
	case model.InvitationExpired:
		return model.ConflictError{Reason: model.ReasonExpired}
	default:
		return model.ConflictError{Reason: model.ReasonNotPending}
	}
}

func setResponse(ctx context.Context, tx *sql.Tx, invitationID string, status model.InvitationStatus, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE invitations SET status = ?, responded_at = ? WHERE id = ?",
		string(status), sqlitex.FormatTime(now), invitationID)
	return err
}

func cancelInvitation(ctx context.Context, tx *sql.Tx, projectID, invitationID, inviteeID, actorID string, now time.Time) error {
	if err := setResponse(ctx, tx, invitationID, model.InvitationCancelled, now); err != nil {
		return err
	}
	return emit(ctx, tx, projectID, events.InviteCancelled, actorID, now,
		events.InviteCancelledData{InvitationID: invitationID, InviteeID: inviteeID})
}

type pendingInvitation struct{ id, inviteeID string }

func scanPendingInvitation(row scanner) (pendingInvitation, error) {
	var p pendingInvitation
	err := row.Scan(&p.id, &p.inviteeID)
	return p, err
}

// cancelPending expires the stale pending invitations of the project and then
// cancels the others, with one InviteCancelled each.
func cancelPending(ctx context.Context, tx *sql.Tx, projectID, actorID string, now time.Time) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE invitations SET status = 'expired'
		 WHERE project_id = ? AND status = 'pending' AND expires_at <= ?`,
		projectID, sqlitex.FormatTime(now)); err != nil {
		return err
	}
	pending, err := collect(ctx, tx, scanPendingInvitation,
		`SELECT id, invitee_id FROM invitations
		 WHERE project_id = ? AND status = 'pending' ORDER BY created_at, id`, projectID)
	if err != nil {
		return err
	}
	for _, p := range pending {
		if err := cancelInvitation(ctx, tx, projectID, p.id, p.inviteeID, actorID, now); err != nil {
			return err
		}
	}
	return nil
}

// AcceptInvitation implements model.Store.
func (s *Store) AcceptInvitation(ctx context.Context, invitationID, actorID string, now time.Time) (model.InvitationRecord, error) {
	return s.respond(ctx, "accept invitation", invitationID, actorID, model.InvitationAccepted, now,
		func(tx *sql.Tx, inv model.InvitationRecord) error {
			if err := insertMember(ctx, tx, inv.ProjectID, actorID, model.RoleCollaborator, now); err != nil {
				return err
			}
			return emit(ctx, tx, inv.ProjectID, events.InviteAccepted, actorID, now,
				events.InviteAcceptedData{InvitationID: inv.ID, InviteeID: actorID})
		})
}

// DeclineInvitation implements model.Store.
func (s *Store) DeclineInvitation(ctx context.Context, invitationID, actorID string, now time.Time) (model.InvitationRecord, error) {
	return s.respond(ctx, "decline invitation", invitationID, actorID, model.InvitationDeclined, now,
		func(tx *sql.Tx, inv model.InvitationRecord) error {
			return emit(ctx, tx, inv.ProjectID, events.InviteDeclined, actorID, now,
				events.InviteDeclinedData{InvitationID: inv.ID, InviteeID: actorID})
		})
}

// respond sets the status of an invitation that its invitee actorID may still
// answer, and then runs then in the same transaction.
func (s *Store) respond(ctx context.Context, op, invitationID, actorID string, status model.InvitationStatus, now time.Time,
	then func(*sql.Tx, model.InvitationRecord) error,
) (model.InvitationRecord, error) {
	var inv model.InvitationRecord
	err := s.write(ctx, op, func(tx *sql.Tx) error {
		var err error
		inv, err = invitationRecord(tx.QueryRowContext(ctx, selectInvitation+" WHERE i.id = ?", invitationID))
		if err != nil {
			return err
		}
		if inv.InviteeID != actorID {
			return model.ErrNotFound
		}
		if err := answerable(inv.Invitation, now); err != nil {
			return err
		}
		if err := setResponse(ctx, tx, invitationID, status, now); err != nil {
			return err
		}
		respondedAt := model.TruncateTime(now)
		inv.Status, inv.RespondedAt = status, &respondedAt
		return then(tx, inv)
	})
	if err != nil {
		return model.InvitationRecord{}, err
	}
	return inv, nil
}
