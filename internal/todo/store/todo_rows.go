package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// positionGap is the space between the positions of neighbors, which leaves
// room to move an item between them.
const positionGap = 1024

// todoColumns are the columns that scanTodo reads, of the todos table with the
// alias t. The last two are the subtask progress.
const todoColumns = `t.id, t.project_id, t.title, t.description, t.status, t.priority, t.due_date,
	t.assignee_id, t.creator_id, t.position, t.version, t.created_at, t.updated_at,
	(SELECT COUNT(*) FROM subtasks s WHERE s.todo_id = t.id AND s.done = 1),
	(SELECT COUNT(*) FROM subtasks s WHERE s.todo_id = t.id)`

// trashedTodoColumns are the columns that scanTrashedTodo reads.
const trashedTodoColumns = todoColumns + `, t.deleted_at, t.deleted_by`

// scanTodo reads a row of todoColumns.
func scanTodo(row scanner) (model.Todo, error) {
	return scanTodoAnd(row)
}

// scanTrashedTodo reads a row of trashedTodoColumns.
func scanTrashedTodo(row scanner) (model.TrashedTodo, error) {
	var (
		t         model.TrashedTodo
		deletedAt string
		err       error
	)
	if t.Todo, err = scanTodoAnd(row, &deletedAt, &t.DeletedBy); err != nil {
		return model.TrashedTodo{}, err
	}
	if t.DeletedAt, err = parseTime("todos.deleted_at", deletedAt); err != nil {
		return model.TrashedTodo{}, err
	}
	return t, nil
}

// scanTodoAnd reads todoColumns, followed by the columns of extra.
func scanTodoAnd(row scanner, extra ...any) (model.Todo, error) {
	var (
		t                    model.Todo
		priority             int
		dueDate, assigneeID  sql.NullString
		createdAt, updatedAt string
	)
	dest := []any{
		&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &priority, &dueDate,
		&assigneeID, &t.CreatorID, &t.Position, &t.Version, &createdAt, &updatedAt,
		&t.Subtasks.Done, &t.Subtasks.Total,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return model.Todo{}, err
	}
	var ok bool
	if t.Priority, ok = model.PriorityFromLevel(priority); !ok {
		return model.Todo{}, fmt.Errorf("column todos.priority: unknown level %d", priority)
	}
	if assigneeID.Valid {
		t.AssigneeID = &assigneeID.String
	}
	var err error
	if t.DueDate, err = parseNullTime("todos.due_date", dueDate); err != nil {
		return model.Todo{}, err
	}
	if t.CreatedAt, err = parseTime("todos.created_at", createdAt); err != nil {
		return model.Todo{}, err
	}
	if t.UpdatedAt, err = parseTime("todos.updated_at", updatedAt); err != nil {
		return model.Todo{}, err
	}
	return t, nil
}

// endOfColumnPosition returns the position after the last todo of the status
// column, ignoring the trash.
func endOfColumnPosition(ctx context.Context, tx *sql.Tx, projectID string, status model.TodoStatus) (int64, error) {
	var position int64
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), 0) + ? FROM todos
		 WHERE project_id = ? AND status = ? AND deleted_at IS NULL`,
		positionGap, projectID, string(status)).Scan(&position)
	if err != nil {
		return 0, fmt.Errorf("end of the %s column: %w", status, err)
	}
	return position, nil
}
