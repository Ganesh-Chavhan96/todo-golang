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

// selectProjectView selects the live projects of one member. CROSS JOIN makes
// SQLite start from the member rows, so that it never scans the projects.
const selectProjectView = `SELECT p.id, p.owner_id, p.name, p.description, p.created_at, p.updated_at, m.role,
	EXISTS (SELECT 1 FROM project_members c WHERE c.project_id = p.id AND c.role = 'collaborator')
	FROM project_members m CROSS JOIN projects p ON p.id = m.project_id
	WHERE p.deleted_at IS NULL AND m.user_id = ?`

func listProjectsQuery(userID string, after *model.ProjectKey, limit int) (string, []any) {
	query, args := selectProjectView, []any{userID}
	if after != nil {
		query += " AND m.project_id < ?"
		args = append(args, after.ID)
	}
	return query + " ORDER BY m.project_id DESC LIMIT ?", append(args, limit+1)
}

// ListProjects implements model.Store.
func (s *Store) ListProjects(ctx context.Context, userID string, after *model.ProjectKey, limit int) ([]model.ProjectView, error) {
	query, args := listProjectsQuery(userID, after, limit)
	projects, err := collect(ctx, s.db.Read, scanProjectView, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// Project implements model.Store.
func (s *Store) Project(ctx context.Context, projectID, userID string) (model.ProjectView, error) {
	p, err := projectView(s.db.Read.QueryRowContext(ctx,
		selectProjectView+" AND m.project_id = ?", userID, projectID))
	if err != nil {
		return model.ProjectView{}, fmt.Errorf("project: %w", err)
	}
	return p, nil
}

// projectView reads the one project of row, or returns model.ErrNotFound.
func projectView(row *sql.Row) (model.ProjectView, error) {
	p, err := scanProjectView(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ProjectView{}, model.ErrNotFound
	}
	return p, err
}

// visibleProject returns the project if it is live and visible to userID, and
// otherwise model.ErrNotFound.
func visibleProject(ctx context.Context, tx *sql.Tx, projectID, userID string) (model.ProjectView, error) {
	return projectView(tx.QueryRowContext(ctx, selectProjectView+" AND m.project_id = ?", userID, projectID))
}

// ownedProject is visibleProject that also returns model.ErrForbidden unless
// userID is the owner.
func ownedProject(ctx context.Context, tx *sql.Tx, projectID, userID string) (model.ProjectView, error) {
	p, err := visibleProject(ctx, tx, projectID, userID)
	if err != nil {
		return model.ProjectView{}, err
	}
	if p.Role != model.RoleOwner {
		return model.ProjectView{}, model.ErrForbidden
	}
	return p, nil
}

func scanProjectView(row scanner) (model.ProjectView, error) {
	var (
		p                    model.ProjectView
		createdAt, updatedAt string
	)
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &createdAt, &updatedAt, &p.Role, &p.Shared)
	if err != nil {
		return model.ProjectView{}, err
	}
	if p.CreatedAt, err = parseTime("projects.created_at", createdAt); err != nil {
		return model.ProjectView{}, err
	}
	if p.UpdatedAt, err = parseTime("projects.updated_at", updatedAt); err != nil {
		return model.ProjectView{}, err
	}
	return p, nil
}

// CreateProject implements model.Store.
func (s *Store) CreateProject(ctx context.Context, p model.Project) error {
	return s.write(ctx, "create project", func(tx *sql.Tx) error {
		createdAt := sqlitex.FormatTime(p.CreatedAt)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO projects (id, owner_id, name, description, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, p.OwnerID, p.Name, p.Description, createdAt, sqlitex.FormatTime(p.UpdatedAt)); err != nil {
			return err
		}
		if err := insertMember(ctx, tx, p.ID, p.OwnerID, model.RoleOwner, p.CreatedAt); err != nil {
			return err
		}
		return emit(ctx, tx, p.ID, events.ProjectCreated, p.OwnerID, p.CreatedAt,
			events.ProjectCreatedData{Name: p.Name, Description: p.Description})
	})
}

// UpdateProject implements model.Store.
func (s *Store) UpdateProject(ctx context.Context, projectID, actorID string, patch model.ProjectPatch, now time.Time) (model.ProjectView, error) {
	var p model.ProjectView
	err := s.write(ctx, "update project", func(tx *sql.Tx) error {
		if _, err := ownedProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		// A nil field of patch binds NULL, which keeps the column.
		if _, err := tx.ExecContext(ctx,
			`UPDATE projects SET name = COALESCE(?, name), description = COALESCE(?, description), updated_at = ?
			 WHERE id = ?`,
			patch.Name, patch.Description, sqlitex.FormatTime(now), projectID); err != nil {
			return err
		}
		var err error
		if p, err = visibleProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		return emit(ctx, tx, projectID, events.ProjectUpdated, actorID, now,
			events.ProjectUpdatedData{Name: p.Name, Description: p.Description})
	})
	if err != nil {
		return model.ProjectView{}, err
	}
	return p, nil
}

// TrashProject implements model.Store.
func (s *Store) TrashProject(ctx context.Context, projectID, actorID string, now time.Time) error {
	return s.write(ctx, "trash project", func(tx *sql.Tx) error {
		p, err := ownedProject(ctx, tx, projectID, actorID)
		if err != nil {
			return err
		}
		at := sqlitex.FormatTime(now)
		if _, err := tx.ExecContext(ctx,
			"UPDATE projects SET deleted_at = ?, deleted_by = ? WHERE id = ?", at, actorID, projectID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET deleted_at = ?, deleted_by = ?, trashed_with_project = 1
			 WHERE project_id = ? AND deleted_at IS NULL`, at, actorID, projectID); err != nil {
			return err
		}
		if err := cancelPending(ctx, tx, projectID, actorID, now); err != nil {
			return err
		}
		return emit(ctx, tx, projectID, events.ProjectTrashed, actorID, now,
			events.ProjectTrashedData{Name: p.Name})
	})
}
