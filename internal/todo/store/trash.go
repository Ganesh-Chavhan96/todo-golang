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
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/purge"
)

var (
	_ model.TrashStore = (*Store)(nil)
	_ purge.Store      = (*Store)(nil)
)

func listTrashedTodosQuery(projectID string, after *model.TrashKey, limit int) (string, []any) {
	query := "SELECT " + trashedTodoColumns + " FROM todos t WHERE t.project_id = ? AND t.deleted_at IS NOT NULL"
	args := []any{projectID}
	if after != nil {
		query += " AND (t.deleted_at, t.id) < (?, ?)"
		args = append(args, sqlitex.FormatTime(after.DeletedAt), after.ID)
	}
	return query + " ORDER BY t.deleted_at DESC, t.id DESC LIMIT ?", append(args, limit+1)
}

// listTrashedProjectsQuery starts from the member rows, like selectProjectView.
func listTrashedProjectsQuery(userID string, after *model.TrashKey, limit int) (string, []any) {
	query := `SELECT p.id, p.owner_id, p.name, p.description, p.created_at, p.updated_at, m.role,
		EXISTS (SELECT 1 FROM project_members c WHERE c.project_id = p.id AND c.role = 'collaborator'),
		p.deleted_at, p.deleted_by
		FROM project_members m CROSS JOIN projects p ON p.id = m.project_id
		WHERE p.deleted_at IS NOT NULL AND m.user_id = ?`
	args := []any{userID}
	if after != nil {
		query += " AND (p.deleted_at, p.id) < (?, ?)"
		args = append(args, sqlitex.FormatTime(after.DeletedAt), after.ID)
	}
	return query + " ORDER BY p.deleted_at DESC, p.id DESC LIMIT ?", append(args, limit+1)
}

func scanTrashedProject(row scanner) (model.TrashedProject, error) {
	var (
		p                               model.TrashedProject
		createdAt, updatedAt, deletedAt string
		deletedBy                       string
	)
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &createdAt, &updatedAt, &p.Role, &p.Shared,
		&deletedAt, &deletedBy)
	if err != nil {
		return model.TrashedProject{}, err
	}
	if p.CreatedAt, err = parseTime("projects.created_at", createdAt); err != nil {
		return model.TrashedProject{}, err
	}
	if p.UpdatedAt, err = parseTime("projects.updated_at", updatedAt); err != nil {
		return model.TrashedProject{}, err
	}
	deleted, err := parseTime("projects.deleted_at", deletedAt)
	if err != nil {
		return model.TrashedProject{}, err
	}
	p.DeletedAt, p.DeletedBy = &deleted, &deletedBy
	return p, nil
}

// ListTrashedTodos implements model.TrashStore.
func (s *Store) ListTrashedTodos(ctx context.Context, projectID string, after *model.TrashKey, limit int) ([]model.TrashedTodo, error) {
	query, args := listTrashedTodosQuery(projectID, after, limit)
	todos, err := collect(ctx, s.db.Read, scanTrashedTodo, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list trashed todos: %w", err)
	}
	return todos, nil
}

// ListTrashedProjects implements model.TrashStore.
func (s *Store) ListTrashedProjects(ctx context.Context, userID string, after *model.TrashKey, limit int) ([]model.TrashedProject, error) {
	query, args := listTrashedProjectsQuery(userID, after, limit)
	projects, err := collect(ctx, s.db.Read, scanTrashedProject, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list trashed projects: %w", err)
	}
	return projects, nil
}

// ownedTodoState is what a restore or purge has to know about a todo.
type ownedTodoState struct {
	projectID, title          string
	status                    model.TodoStatus
	trashed, inTrashedProject bool
}

// ownedTodo returns the todo, in the trash or not. It returns model.ErrNotFound
// unless userID is a member of its project, and model.ErrForbidden unless
// userID is the owner.
func ownedTodo(ctx context.Context, tx *sql.Tx, todoID, userID string) (ownedTodoState, error) {
	var (
		t    ownedTodoState
		role model.Role
	)
	err := tx.QueryRowContext(ctx,
		`SELECT t.project_id, t.title, t.status, t.deleted_at IS NOT NULL, p.deleted_at IS NOT NULL, m.role
		 FROM todos t
		 JOIN projects p ON p.id = t.project_id
		 JOIN project_members m ON m.project_id = t.project_id AND m.user_id = ?
		 WHERE t.id = ?`, userID, todoID).
		Scan(&t.projectID, &t.title, &t.status, &t.trashed, &t.inTrashedProject, &role)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ownedTodoState{}, model.ErrNotFound
	case err != nil:
		return ownedTodoState{}, err
	case role != model.RoleOwner:
		return ownedTodoState{}, model.ErrForbidden
	}
	return t, nil
}

// ownedTrashedProject checks that the project is in the trash and that userID
// owns it, and returns its name. The errors are those of ownedTodo.
func ownedTrashedProject(ctx context.Context, tx *sql.Tx, projectID, userID string) (string, error) {
	role, err := memberRole(ctx, tx, projectID, userID)
	if err != nil {
		return "", err
	}
	if role != model.RoleOwner {
		return "", model.ErrForbidden
	}
	var name string
	err = tx.QueryRowContext(ctx,
		"SELECT name FROM projects WHERE id = ? AND deleted_at IS NOT NULL", projectID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", model.ErrNotFound
	}
	return name, err
}

// RestoreTodo implements model.TrashStore.
func (s *Store) RestoreTodo(ctx context.Context, todoID, actorID string, now time.Time) (model.Todo, error) {
	var restored model.Todo
	err := s.write(ctx, "restore todo", func(tx *sql.Tx) error {
		t, err := ownedTodo(ctx, tx, todoID, actorID)
		if err != nil {
			return err
		}
		if !t.trashed {
			return model.ErrNotFound
		}
		if t.inTrashedProject {
			return model.ConflictError{Reason: model.ReasonProjectTrashed}
		}
		position, err := endOfColumnPosition(ctx, tx, t.projectID, t.status)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET deleted_at = NULL, deleted_by = NULL, trashed_with_project = 0,
			 position = ?, updated_at = ? WHERE id = ?`,
			position, sqlitex.FormatTime(now), todoID); err != nil {
			return err
		}
		if restored, err = visibleTodo(ctx, tx, todoID, actorID); err != nil {
			return err
		}
		return emit(ctx, tx, t.projectID, events.TodoRestored, actorID, now,
			events.TodoRestoredData{TodoID: todoID, Title: t.title, Status: string(t.status)})
	})
	if err != nil {
		return model.Todo{}, err
	}
	return restored, nil
}

// PurgeTodo implements model.TrashStore.
func (s *Store) PurgeTodo(ctx context.Context, todoID, actorID string, now time.Time) error {
	return s.write(ctx, "purge todo", func(tx *sql.Tx) error {
		t, err := ownedTodo(ctx, tx, todoID, actorID)
		if err != nil {
			return err
		}
		if !t.trashed || t.inTrashedProject {
			return model.ErrNotFound
		}
		return purgeTodo(ctx, tx, expiredTodo{id: todoID, projectID: t.projectID, title: t.title, deletedBy: actorID},
			events.PurgeReasonManual, now)
	})
}

// expiredTodo is a todo to delete for good. deletedBy is the actor of the
// event.
type expiredTodo struct{ id, projectID, title, deletedBy string }

// purgeTodo deletes the todo, whose subtasks cascade, and emits TodoPurged.
func purgeTodo(ctx context.Context, tx *sql.Tx, t expiredTodo, reason string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM todos WHERE id = ?", t.id); err != nil {
		return err
	}
	return emit(ctx, tx, t.projectID, events.TodoPurged, t.deletedBy, now,
		events.TodoPurgedData{TodoID: t.id, Title: t.title, Reason: reason})
}

// RestoreProject implements model.TrashStore.
func (s *Store) RestoreProject(ctx context.Context, projectID, actorID string, now time.Time) (model.ProjectView, error) {
	var restored model.ProjectView
	err := s.write(ctx, "restore project", func(tx *sql.Tx) error {
		name, err := ownedTrashedProject(ctx, tx, projectID, actorID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE projects SET deleted_at = NULL, deleted_by = NULL WHERE id = ?", projectID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET deleted_at = NULL, deleted_by = NULL, trashed_with_project = 0
			 WHERE project_id = ? AND trashed_with_project = 1`, projectID); err != nil {
			return err
		}
		if restored, err = visibleProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		return emit(ctx, tx, projectID, events.ProjectRestored, actorID, now,
			events.ProjectRestoredData{Name: name})
	})
	if err != nil {
		return model.ProjectView{}, err
	}
	return restored, nil
}

// PurgeProject implements model.TrashStore.
func (s *Store) PurgeProject(ctx context.Context, projectID, actorID string, _ time.Time) error {
	return s.write(ctx, "purge project", func(tx *sql.Tx) error {
		if _, err := ownedTrashedProject(ctx, tx, projectID, actorID); err != nil {
			return err
		}
		return purgeProject(ctx, tx, projectID)
	})
}

// purgeProject deletes the project, whose members, invitations, todos and
// subtasks cascade, and its activity rows, which have no foreign key. Its
// outbox rows stay, so that no event is lost before the relay sends it.
func purgeProject(ctx context.Context, tx *sql.Tx, projectID string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM activity WHERE project_id = ?", projectID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", projectID)
	return err
}

func scanID(row scanner) (id string, err error) {
	err = row.Scan(&id)
	return id, err
}

// PurgeExpiredProjects implements purge.Store.
func (s *Store) PurgeExpiredProjects(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	var purged int
	err := s.write(ctx, "purge expired projects", func(tx *sql.Tx) error {
		ids, err := collect(ctx, tx, scanID,
			`SELECT id FROM projects WHERE deleted_at IS NOT NULL AND deleted_at <= ?
			 ORDER BY deleted_at, id LIMIT ?`, sqlitex.FormatTime(cutoff), limit)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := purgeProject(ctx, tx, id); err != nil {
				return err
			}
		}
		purged = len(ids)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return purged, nil
}

func scanExpiredTodo(row scanner) (t expiredTodo, err error) {
	err = row.Scan(&t.id, &t.projectID, &t.title, &t.deletedBy)
	return t, err
}

// PurgeExpiredTodos implements purge.Store. A todo that was trashed with its
// project is left to PurgeExpiredProjects, so that it gets no event.
func (s *Store) PurgeExpiredTodos(ctx context.Context, cutoff, now time.Time, limit int) (int, error) {
	var purged int
	err := s.write(ctx, "purge expired todos", func(tx *sql.Tx) error {
		todos, err := collect(ctx, tx, scanExpiredTodo,
			`SELECT id, project_id, title, deleted_by FROM todos
			 WHERE deleted_at IS NOT NULL AND deleted_at <= ? AND trashed_with_project = 0
			 ORDER BY deleted_at, id LIMIT ?`, sqlitex.FormatTime(cutoff), limit)
		if err != nil {
			return err
		}
		for _, t := range todos {
			if err := purgeTodo(ctx, tx, t, events.PurgeReasonRetention, now); err != nil {
				return err
			}
		}
		purged = len(todos)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return purged, nil
}
