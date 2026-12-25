-- Source: docs/design/schema/todo.dbml
-- The default todo list without a status filter is ordered by (status in board
-- order, position, id). The status text doesn't sort in board order, so a
-- generated column does, and an index on it serves both the order and the
-- cursor. idx_todos_position served no query and is replaced.

-- +goose Up
ALTER TABLE todos ADD COLUMN status_rank INTEGER NOT NULL GENERATED ALWAYS AS
    (CASE status WHEN 'pending' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END) VIRTUAL;
CREATE INDEX idx_todos_status_position ON todos (project_id, status_rank, position, id) WHERE deleted_at IS NULL;
DROP INDEX idx_todos_position;

-- +goose Down
CREATE INDEX idx_todos_position ON todos (project_id, position, id) WHERE deleted_at IS NULL;
DROP INDEX idx_todos_status_position;
ALTER TABLE todos DROP COLUMN status_rank;
