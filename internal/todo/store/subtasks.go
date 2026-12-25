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

var _ model.SubtaskStore = (*Store)(nil)

const subtaskColumns = "id, todo_id, title, done, position, created_at, updated_at"

func listSubtasksQuery(todoID string, after *model.SubtaskKey, limit int) (string, []any) {
	query, args := "SELECT "+subtaskColumns+" FROM subtasks WHERE todo_id = ?", []any{todoID}
	if after != nil {
		query += " AND (position, id) > (?, ?)"
		args = append(args, after.Position, after.ID)
	}
	return query + " ORDER BY position, id LIMIT ?", append(args, limit+1)
}

func scanSubtask(row scanner) (model.Subtask, error) {
	var (
		s                    model.Subtask
		createdAt, updatedAt string
	)
	err := row.Scan(&s.ID, &s.TodoID, &s.Title, &s.Done, &s.Position, &createdAt, &updatedAt)
	if err != nil {
		return model.Subtask{}, err
	}
	if s.CreatedAt, err = parseTime("subtasks.created_at", createdAt); err != nil {
		return model.Subtask{}, err
	}
	if s.UpdatedAt, err = parseTime("subtasks.updated_at", updatedAt); err != nil {
		return model.Subtask{}, err
	}
	return s, nil
}

// subtaskByID reads the subtask in tx, or returns model.ErrNotFound.
func subtaskByID(ctx context.Context, tx *sql.Tx, subtaskID string) (model.Subtask, error) {
	s, err := scanSubtask(tx.QueryRowContext(ctx,
		"SELECT "+subtaskColumns+" FROM subtasks WHERE id = ?", subtaskID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Subtask{}, model.ErrNotFound
	}
	return s, err
}

// visibleSubtask returns the subtask and its todo if the todo is visible to
// userID, and otherwise model.ErrNotFound.
func visibleSubtask(ctx context.Context, tx *sql.Tx, subtaskID, userID string) (model.Subtask, model.Todo, error) {
	s, err := subtaskByID(ctx, tx, subtaskID)
	if err != nil {
		return model.Subtask{}, model.Todo{}, err
	}
	t, err := visibleTodo(ctx, tx, s.TodoID, userID)
	if err != nil {
		return model.Subtask{}, model.Todo{}, err
	}
	return s, t, nil
}

// CheckTodoAccess implements model.SubtaskStore.
func (s *Store) CheckTodoAccess(ctx context.Context, todoID, userID string) error {
	if _, err := visibleTodo(ctx, s.db.Read, todoID, userID); err != nil {
		return fmt.Errorf("check todo access: %w", err)
	}
	return nil
}

// ListSubtasks implements model.SubtaskStore.
func (s *Store) ListSubtasks(ctx context.Context, todoID string, after *model.SubtaskKey, limit int) ([]model.Subtask, error) {
	query, args := listSubtasksQuery(todoID, after, limit)
	subtasks, err := collect(ctx, s.db.Read, scanSubtask, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list subtasks: %w", err)
	}
	return subtasks, nil
}

// CreateSubtask implements model.SubtaskStore.
func (s *Store) CreateSubtask(ctx context.Context, sub model.Subtask, actorID string) (model.Subtask, error) {
	var created model.Subtask
	err := s.write(ctx, "create subtask", func(tx *sql.Tx) error {
		t, err := visibleTodo(ctx, tx, sub.TodoID, actorID)
		if err != nil {
			return err
		}
		position, err := endPosition(ctx, tx, subtaskScope(sub.TodoID), "")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO subtasks ("+subtaskColumns+") VALUES (?, ?, ?, 0, ?, ?, ?)",
			sub.ID, sub.TodoID, sub.Title, position,
			sqlitex.FormatTime(sub.CreatedAt), sqlitex.FormatTime(sub.UpdatedAt)); err != nil {
			return err
		}
		if created, err = subtaskByID(ctx, tx, sub.ID); err != nil {
			return err
		}
		return emit(ctx, tx, t.ProjectID, events.SubtaskAdded, actorID, sub.CreatedAt,
			events.SubtaskAddedData{TodoID: created.TodoID, SubtaskID: created.ID, Title: created.Title})
	})
	if err != nil {
		return model.Subtask{}, err
	}
	return created, nil
}

// UpdateSubtask implements model.SubtaskStore.
func (s *Store) UpdateSubtask(ctx context.Context, subtaskID, actorID string, patch model.SubtaskPatch, now time.Time) (model.Subtask, error) {
	var updated model.Subtask
	err := s.write(ctx, "update subtask", func(tx *sql.Tx) error {
		_, t, err := visibleSubtask(ctx, tx, subtaskID, actorID)
		if err != nil {
			return err
		}
		// A nil field of patch binds NULL, which keeps the column.
		if _, err := tx.ExecContext(ctx,
			"UPDATE subtasks SET title = COALESCE(?, title), done = COALESCE(?, done), updated_at = ? WHERE id = ?",
			patch.Title, patch.Done, sqlitex.FormatTime(now), subtaskID); err != nil {
			return err
		}
		if updated, err = subtaskByID(ctx, tx, subtaskID); err != nil {
			return err
		}
		if patch.Title != nil {
			if err := emit(ctx, tx, t.ProjectID, events.SubtaskUpdated, actorID, now,
				events.SubtaskUpdatedData{TodoID: t.ID, SubtaskID: subtaskID, Title: updated.Title}); err != nil {
				return err
			}
		}
		if patch.Done == nil {
			return nil
		}
		return emit(ctx, tx, t.ProjectID, events.SubtaskToggled, actorID, now,
			events.SubtaskToggledData{TodoID: t.ID, SubtaskID: subtaskID, Title: updated.Title, Done: updated.Done})
	})
	if err != nil {
		return model.Subtask{}, err
	}
	return updated, nil
}

// DeleteSubtask implements model.SubtaskStore.
func (s *Store) DeleteSubtask(ctx context.Context, subtaskID, actorID string, now time.Time) error {
	return s.write(ctx, "delete subtask", func(tx *sql.Tx) error {
		sub, t, err := visibleSubtask(ctx, tx, subtaskID, actorID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM subtasks WHERE id = ?", subtaskID); err != nil {
			return err
		}
		return emit(ctx, tx, t.ProjectID, events.SubtaskDeleted, actorID, now,
			events.SubtaskDeletedData{TodoID: t.ID, SubtaskID: subtaskID, Title: sub.Title})
	})
}

// MoveSubtask implements model.SubtaskStore.
func (s *Store) MoveSubtask(ctx context.Context, subtaskID, actorID string, move model.SubtaskMove, now time.Time) (model.Subtask, error) {
	var moved model.Subtask
	err := s.write(ctx, "move subtask", func(tx *sql.Tx) error {
		sub, t, err := visibleSubtask(ctx, tx, subtaskID, actorID)
		if err != nil {
			return err
		}
		position, err := movePosition(ctx, tx, subtaskScope(sub.TodoID), subtaskID, move.BeforeID, move.AfterID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE subtasks SET position = ?, updated_at = ? WHERE id = ?",
			position, sqlitex.FormatTime(now), subtaskID); err != nil {
			return err
		}
		if moved, err = subtaskByID(ctx, tx, subtaskID); err != nil {
			return err
		}
		return emit(ctx, tx, t.ProjectID, events.SubtaskMoved, actorID, now,
			events.SubtaskMovedData{TodoID: t.ID, SubtaskID: subtaskID, Title: moved.Title})
	})
	if err != nil {
		return model.Subtask{}, err
	}
	return moved, nil
}
