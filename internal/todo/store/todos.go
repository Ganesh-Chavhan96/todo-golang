package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var _ model.TodoStore = (*Store)(nil)

// likeEscaper makes % and _ of a search term literal, with \ as the escape.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// listTodosQuery returns the query of ListTodos. Each sort has an index that
// gives its order, and the condition of after is written so that SQLite seeks
// in that index.
func listTodosQuery(projectID string, filter model.TodoFilter, now time.Time, after *model.TodoKey, limit int) (string, []any) {
	query := "SELECT " + todoColumns + " FROM todos t WHERE t.project_id = ? AND t.deleted_at IS NULL"
	args := []any{projectID}
	where := func(condition string, values ...any) {
		query += " AND " + condition
		args = append(args, values...)
	}

	if filter.Status != nil {
		where("t.status = ?", string(*filter.Status))
	}
	if filter.AssigneeID != nil {
		where("t.assignee_id = ?", *filter.AssigneeID)
	}
	if filter.Priority != nil {
		where("t.priority = ?", filter.Priority.Level())
	}
	if filter.Overdue != nil {
		if *filter.Overdue {
			where("t.due_date < ? AND t.status <> 'done'", sqlitex.FormatTime(now))
		} else {
			where("(t.due_date IS NULL OR t.due_date >= ? OR t.status = 'done')", sqlitex.FormatTime(now))
		}
	}
	if filter.Query != "" {
		// LIKE ignores the case of ASCII letters only.
		where(`t.title LIKE ? ESCAPE '\'`, "%"+likeEscaper.Replace(filter.Query)+"%")
	}

	var order string
	switch {
	case filter.Sort == model.TodoSortDueDate:
		order = "t.due_date IS NULL, t.due_date, t.id"
		switch {
		case after == nil:
		case after.DueDate != nil:
			// The second condition only lets SQLite seek in the index.
			where("(t.due_date IS NULL, t.due_date, t.id) > (0, ?, ?) AND (t.due_date IS NULL) >= 0",
				sqlitex.FormatTime(*after.DueDate), after.ID)
		default:
			// Only todos without a due date are left, and a row value with NULL
			// wouldn't compare.
			where("(t.due_date IS NULL) >= 1 AND t.id > ?", after.ID)
		}
	case filter.Sort == model.TodoSortCreatedAt:
		order = "t.created_at, t.id"
		if after != nil {
			where("(t.created_at, t.id) > (?, ?)", sqlitex.FormatTime(after.CreatedAt), after.ID)
		}
	// A move between two pages can repeat or skip the moved todo, and one that
	// renumbers its column can do so to todos that never moved. Inserts can't
	// (AC-19.7).
	case filter.Status != nil: // by position in one column
		order = "t.position, t.id"
		if after != nil {
			where("(t.position, t.id) > (?, ?)", after.Position, after.ID)
		}
	default: // by position, column by column
		order = "t.status_rank, t.position, t.id"
		if after != nil {
			where("(t.status_rank, t.position, t.id) > (?, ?, ?)", statusRank(after.Status), after.Position, after.ID)
		}
	}
	return query + " ORDER BY " + order + " LIMIT ?", append(args, limit+1)
}

// statusRank is the column todos.status_rank of a status: its place on the board.
func statusRank(status model.TodoStatus) int {
	switch status {
	case model.TodoPending:
		return 0
	case model.TodoInProgress:
		return 1
	}
	return 2
}

// ListTodos implements model.TodoStore.
func (s *Store) ListTodos(ctx context.Context, projectID string, filter model.TodoFilter, now time.Time, after *model.TodoKey, limit int) ([]model.Todo, error) {
	query, args := listTodosQuery(projectID, filter, now, after, limit)
	todos, err := collect(ctx, s.db.Read, scanTodo, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}
	return todos, nil
}

// Todo implements model.TodoStore.
func (s *Store) Todo(ctx context.Context, todoID, userID string) (model.Todo, error) {
	return visibleTodo(ctx, s.db.Read, todoID, userID)
}

// CreateTodo implements model.TodoStore.
func (s *Store) CreateTodo(ctx context.Context, t model.Todo) (model.Todo, error) {
	var created model.Todo
	err := s.write(ctx, "create todo", func(tx *sql.Tx) error {
		if _, err := visibleProject(ctx, tx, t.ProjectID, t.CreatorID); err != nil {
			return err
		}
		if err := checkAssignee(ctx, tx, t.ProjectID, t.AssigneeID); err != nil {
			return err
		}
		position, err := endOfColumnPosition(ctx, tx, t.ProjectID, t.Status)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO todos (id, project_id, title, description, status, priority, due_date, assignee_id,
				creator_id, position, version, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			t.ID, t.ProjectID, t.Title, t.Description, string(t.Status), t.Priority.Level(), formatNullTime(t.DueDate),
			t.AssigneeID, t.CreatorID, position, sqlitex.FormatTime(t.CreatedAt), sqlitex.FormatTime(t.UpdatedAt)); err != nil {
			return err
		}
		if created, err = visibleTodo(ctx, tx, t.ID, t.CreatorID); err != nil {
			return err
		}
		if err := emit(ctx, tx, created.ProjectID, events.TodoCreated, t.CreatorID, t.CreatedAt, events.TodoCreatedData{
			TodoID:   created.ID,
			Title:    created.Title,
			Status:   string(created.Status),
			Priority: string(created.Priority),
			DueDate:  formatNullTime(created.DueDate),
		}); err != nil {
			return err
		}
		if created.AssigneeID == nil {
			return nil
		}
		return emitAssigned(ctx, tx, created, nil, t.CreatorID, t.CreatedAt)
	})
	if err != nil {
		return model.Todo{}, err
	}
	return created, nil
}

// UpdateTodo implements model.TodoStore.
func (s *Store) UpdateTodo(ctx context.Context, todoID, actorID string, patch model.TodoPatch, now time.Time) (model.Todo, error) {
	var updated model.Todo
	err := s.write(ctx, "update todo", func(tx *sql.Tx) error {
		old, err := visibleTodo(ctx, tx, todoID, actorID)
		if err != nil {
			return err
		}
		if old.Version != patch.Version {
			return model.ConflictError{Reason: model.ReasonStaleVersion}
		}
		if err := checkAssignee(ctx, tx, old.ProjectID, patch.AssigneeID.Ptr()); err != nil {
			return err
		}
		var priority *int
		if patch.Priority != nil {
			level := patch.Priority.Level()
			priority = &level
		}
		// A nil field of patch binds NULL, which keeps the column. The nullable
		// columns say with a flag whether they change.
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET title = COALESCE(?, title), description = COALESCE(?, description),
				priority = COALESCE(?, priority),
				due_date = CASE WHEN ? THEN ? ELSE due_date END,
				assignee_id = CASE WHEN ? THEN ? ELSE assignee_id END,
				version = version + 1, updated_at = ?
			 WHERE id = ?`,
			patch.Title, patch.Description, priority,
			patch.DueDate.Set, formatNullTime(patch.DueDate.Ptr()),
			patch.AssigneeID.Set, patch.AssigneeID.Ptr(),
			sqlitex.FormatTime(now), todoID); err != nil {
			return err
		}
		if updated, err = visibleTodo(ctx, tx, todoID, actorID); err != nil {
			return err
		}
		if err := emit(ctx, tx, updated.ProjectID, events.TodoUpdated, actorID, now, events.TodoUpdatedData{
			TodoID:   updated.ID,
			Title:    updated.Title,
			Priority: string(updated.Priority),
			DueDate:  formatNullTime(updated.DueDate),
		}); err != nil {
			return err
		}
		if equalIDs(old.AssigneeID, updated.AssigneeID) {
			return nil
		}
		return emitAssigned(ctx, tx, updated, old.AssigneeID, actorID, now)
	})
	if err != nil {
		return model.Todo{}, err
	}
	return updated, nil
}

// MoveTodo implements model.TodoStore.
func (s *Store) MoveTodo(ctx context.Context, todoID, actorID string, move model.TodoMove, now time.Time) (model.Todo, error) {
	var moved model.Todo
	err := s.write(ctx, "move todo", func(tx *sql.Tx) error {
		old, err := visibleTodo(ctx, tx, todoID, actorID)
		if err != nil {
			return err
		}
		position, err := movePosition(ctx, tx, todoColumnScope(old.ProjectID, move.Status), todoID, move.BeforeID, move.AfterID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE todos SET status = ?, position = ?, version = version + 1, updated_at = ? WHERE id = ?",
			string(move.Status), position, sqlitex.FormatTime(now), todoID); err != nil {
			return err
		}
		if moved, err = visibleTodo(ctx, tx, todoID, actorID); err != nil {
			return err
		}
		return emit(ctx, tx, moved.ProjectID, events.TodoMoved, actorID, now, events.TodoMovedData{
			TodoID:         moved.ID,
			Title:          moved.Title,
			Status:         string(moved.Status),
			PreviousStatus: string(old.Status),
		})
	})
	if err != nil {
		return model.Todo{}, err
	}
	return moved, nil
}

// TrashTodo implements model.TodoStore.
func (s *Store) TrashTodo(ctx context.Context, todoID, actorID string, now time.Time) error {
	return s.write(ctx, "trash todo", func(tx *sql.Tx) error {
		t, err := visibleTodo(ctx, tx, todoID, actorID)
		if err != nil {
			return err
		}
		at := sqlitex.FormatTime(now)
		if _, err := tx.ExecContext(ctx,
			"UPDATE todos SET deleted_at = ?, deleted_by = ?, updated_at = ? WHERE id = ?",
			at, actorID, at, todoID); err != nil {
			return err
		}
		return emit(ctx, tx, t.ProjectID, events.TodoTrashed, actorID, now,
			events.TodoTrashedData{TodoID: t.ID, Title: t.Title})
	})
}

// checkAssignee returns a model.ReferenceError unless assigneeID is nil or a
// member of the project.
func checkAssignee(ctx context.Context, tx *sql.Tx, projectID string, assigneeID *string) error {
	if assigneeID == nil {
		return nil
	}
	var member bool
	if err := tx.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM project_members WHERE project_id = ? AND user_id = ?)",
		projectID, *assigneeID).Scan(&member); err != nil {
		return fmt.Errorf("check assignee: %w", err)
	}
	if !member {
		return model.ReferenceError{Field: model.FieldAssigneeID}
	}
	return nil
}

// emitAssigned emits TodoAssigned for t, whose assignee was previous.
func emitAssigned(ctx context.Context, tx *sql.Tx, t model.Todo, previous *string, actorID string, now time.Time) error {
	return emit(ctx, tx, t.ProjectID, events.TodoAssigned, actorID, now, events.TodoAssignedData{
		TodoID:             t.ID,
		Title:              t.Title,
		AssigneeID:         t.AssigneeID,
		PreviousAssigneeID: previous,
	})
}

// equalIDs reports whether a and b are both nil or name the same ID.
func equalIDs(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// formatNullTime is sqlitex.FormatTime for an optional time, and returns nil
// for nil.
func formatNullTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := sqlitex.FormatTime(*t)
	return &s
}
