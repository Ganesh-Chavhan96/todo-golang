-- Source: docs/design/schema/todo.dbml
-- A parked outbox row is one that the queue can never accept. It has its own
-- columns, so that sent_at only ever holds a time. A parked row is not unsent,
-- so the index of the unsent rows leaves it out.

-- +goose Up
ALTER TABLE outbox ADD COLUMN parked_at TEXT;
ALTER TABLE outbox ADD COLUMN park_reason TEXT;
DROP INDEX idx_outbox_unsent;
CREATE INDEX idx_outbox_unsent ON outbox (seq) WHERE sent_at IS NULL AND parked_at IS NULL;
CREATE INDEX idx_outbox_parked ON outbox (seq) WHERE parked_at IS NOT NULL;

-- +goose Down
DROP INDEX idx_outbox_parked;
DROP INDEX idx_outbox_unsent;
CREATE INDEX idx_outbox_unsent ON outbox (seq) WHERE sent_at IS NULL;
ALTER TABLE outbox DROP COLUMN park_reason;
ALTER TABLE outbox DROP COLUMN parked_at;
