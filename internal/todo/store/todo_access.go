package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// What the todo and subtask stores share: who may see a todo, and where an item
// goes in an ordered list.

// rowQuerier is a *sql.DB or *sql.Tx.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// visibleTodo returns the todo if it is visible to userID (see
// model.TodoStore), and otherwise model.ErrNotFound.
func visibleTodo(ctx context.Context, q rowQuerier, todoID, userID string) (model.Todo, error) {
	t, err := scanTodo(q.QueryRowContext(ctx,
		"SELECT "+todoColumns+` FROM todos t
		 JOIN projects p ON p.id = t.project_id AND p.deleted_at IS NULL
		 JOIN project_members m ON m.project_id = t.project_id AND m.user_id = ?
		 WHERE t.id = ? AND t.deleted_at IS NULL`, userID, todoID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Todo{}, model.ErrNotFound
	}
	if err != nil {
		return model.Todo{}, fmt.Errorf("visible todo: %w", err)
	}
	return t, nil
}

// positionGap is the space between the positions of neighbors, which leaves
// room to move an item between them.
const positionGap = 1024

// positionScope is one list that is ordered by (position, id). table and where
// are SQL of this package, never input.
type positionScope struct {
	table string
	where string // selects the rows of the list
	args  []any  // of where
}

// todoColumnScope is a status column of a project, without the trash.
func todoColumnScope(projectID string, status model.TodoStatus) positionScope {
	return positionScope{
		table: "todos",
		where: "project_id = ? AND status = ? AND deleted_at IS NULL",
		args:  []any{projectID, string(status)},
	}
}

// subtaskScope is the list of subtasks of a todo.
func subtaskScope(todoID string) positionScope {
	return positionScope{table: "subtasks", where: "todo_id = ?", args: []any{todoID}}
}

// query returns verb, the scope and rest as one statement, with the arguments of
// the scope between those of verb and rest.
func (s positionScope) query(verb, rest string, restArgs ...any) (string, []any) {
	query := verb + " FROM " + s.table + " WHERE " + s.where + " " + rest
	return query, append(append([]any{}, s.args...), restArgs...)
}

// endPosition returns the position after the last item of the list, other than
// movingID. movingID is "" for a new item.
func endPosition(ctx context.Context, tx *sql.Tx, scope positionScope, movingID string) (int64, error) {
	query, args := scope.query("SELECT COALESCE(MAX(position), 0)", "AND id <> ?", movingID)
	var last int64
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&last); err != nil {
		return 0, fmt.Errorf("end of the %s list: %w", scope.table, err)
	}
	return last + positionGap, nil
}

// movePosition returns the position that puts the item movingID into the list
// immediately before beforeID or after afterID, or at the end if both are nil.
// At most one may be set. It returns a model.ReferenceError if that one is
// movingID or isn't in the list.
//
// Positions can be zero or negative after a move before the first item; only
// their order matters (int64).
//
// If there is no gap left between the neighbors, it renumbers the other items of
// the list in tx, changing nothing but their positions. The caller stores the
// returned position of movingID in tx.
func movePosition(ctx context.Context, tx *sql.Tx, scope positionScope, movingID string, beforeID, afterID *string) (int64, error) {
	var refID, field string
	var before bool
	switch {
	case beforeID != nil:
		refID, field, before = *beforeID, model.FieldBeforeID, true
	case afterID != nil:
		refID, field = *afterID, model.FieldAfterID
	default:
		return endPosition(ctx, tx, scope, movingID)
	}
	if refID == movingID {
		return 0, model.ReferenceError{Field: field}
	}

	position, ok, err := positionBeside(ctx, tx, scope, movingID, refID, before)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ReferenceError{Field: field}
	}
	if err == nil && !ok {
		if err = renumber(ctx, tx, scope, movingID); err == nil {
			position, _, err = positionBeside(ctx, tx, scope, movingID, refID, before)
		}
	}
	if err != nil {
		return 0, fmt.Errorf("position in the %s list: %w", scope.table, err)
	}
	return position, nil
}

// positionBeside returns the position next to refID on the side that before
// says, and false if there is no gap there. It returns sql.ErrNoRows if refID
// isn't in the list.
func positionBeside(ctx context.Context, tx *sql.Tx, scope positionScope, movingID, refID string, before bool) (int64, bool, error) {
	query, args := scope.query("SELECT position", "AND id = ?", refID)
	var ref int64
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&ref); err != nil {
		return 0, false, err
	}

	compare, order, open := ">", "position, id", ref+positionGap
	if before {
		compare, order, open = "<", "position DESC, id DESC", ref-positionGap
	}
	query, args = scope.query("SELECT position",
		"AND id <> ? AND (position, id) "+compare+" (?, ?) ORDER BY "+order+" LIMIT 1", movingID, ref, refID)
	var neighbor int64
	switch err := tx.QueryRowContext(ctx, query, args...).Scan(&neighbor); {
	case errors.Is(err, sql.ErrNoRows):
		return open, true, nil // refID is at that end of the list
	case err != nil:
		return 0, false, err
	}
	low, high := min(ref, neighbor), max(ref, neighbor)
	return low + (high-low)/2, high-low > 1, nil
}

// renumber spaces the items of the list, other than movingID, positionGap apart
// and keeps their order.
func renumber(ctx context.Context, tx *sql.Tx, scope positionScope, movingID string) error {
	query, args := scope.query("SELECT id", "AND id <> ? ORDER BY position, id", movingID)
	ids, err := collect(ctx, tx, func(row scanner) (id string, err error) {
		err = row.Scan(&id)
		return id, err
	}, query, args...)
	if err != nil {
		return fmt.Errorf("renumber: %w", err)
	}
	for i, id := range ids {
		//nolint:gosec // scope.table is a constant of this package.
		if _, err := tx.ExecContext(ctx, "UPDATE "+scope.table+" SET position = ? WHERE id = ?",
			int64(i+1)*positionGap, id); err != nil {
			return fmt.Errorf("renumber: %w", err)
		}
	}
	return nil
}
