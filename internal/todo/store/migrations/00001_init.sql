-- Source: docs/design/schema/todo.dbml
-- No PRAGMAs here: the connection sets them (foreign_keys must be ON).
-- User IDs point into auth.db, so they have no foreign key.

-- +goose Up
CREATE TABLE projects (
    id          TEXT NOT NULL PRIMARY KEY,
    owner_id    TEXT NOT NULL,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    deleted_at  TEXT,
    deleted_by  TEXT,
    CONSTRAINT ck_projects_deleted CHECK ((deleted_at IS NULL) = (deleted_by IS NULL))
) STRICT;

CREATE INDEX idx_projects_trash ON projects (deleted_at, id) WHERE deleted_at IS NOT NULL;

CREATE TABLE project_members (
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'collaborator')),
    joined_at  TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id)
) STRICT;

CREATE INDEX idx_project_members_list ON project_members (project_id, joined_at, user_id);
CREATE INDEX idx_project_members_user ON project_members (user_id, project_id);
CREATE UNIQUE INDEX uq_project_members_owner ON project_members (project_id) WHERE role = 'owner';

CREATE TABLE invitations (
    id           TEXT NOT NULL PRIMARY KEY,
    project_id   TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    inviter_id   TEXT NOT NULL,
    invitee_id   TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'expired')),
    expires_at   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    responded_at TEXT
) STRICT;

CREATE UNIQUE INDEX uq_invitations_pending ON invitations (project_id, invitee_id) WHERE status = 'pending';
CREATE INDEX idx_invitations_project ON invitations (project_id, created_at, id);
CREATE INDEX idx_invitations_invitee ON invitations (invitee_id, created_at, id);
CREATE INDEX idx_invitations_expiry ON invitations (expires_at) WHERE status = 'pending';

CREATE TABLE todos (
    id                   TEXT NOT NULL PRIMARY KEY,
    project_id           TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    title                TEXT NOT NULL,
    description          TEXT NOT NULL DEFAULT '',
    status               TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'in_progress', 'done')),
    priority             INTEGER NOT NULL DEFAULT 2 CHECK (priority IN (1, 2, 3)), -- 1 low, 2 medium, 3 high
    due_date             TEXT,
    assignee_id          TEXT,
    creator_id           TEXT NOT NULL,
    position             INTEGER NOT NULL,
    version              INTEGER NOT NULL DEFAULT 1,
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL,
    deleted_at           TEXT,
    deleted_by           TEXT,
    trashed_with_project INTEGER NOT NULL DEFAULT 0 CHECK (trashed_with_project IN (0, 1)),
    CONSTRAINT ck_todos_deleted CHECK ((deleted_at IS NULL) = (deleted_by IS NULL)),
    CONSTRAINT ck_todos_trashed_with_project CHECK (trashed_with_project = 0 OR deleted_at IS NOT NULL)
) STRICT;

CREATE INDEX idx_todos_project_id ON todos (project_id);
CREATE INDEX idx_todos_board ON todos (project_id, status, position, id) WHERE deleted_at IS NULL;
CREATE INDEX idx_todos_position ON todos (project_id, position, id) WHERE deleted_at IS NULL;
CREATE INDEX idx_todos_created ON todos (project_id, created_at, id) WHERE deleted_at IS NULL;
CREATE INDEX idx_todos_due ON todos (project_id, (due_date IS NULL), due_date, id) WHERE deleted_at IS NULL;
CREATE INDEX idx_todos_trash ON todos (project_id, deleted_at, id) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_todos_purge ON todos (deleted_at) WHERE deleted_at IS NOT NULL;

CREATE TABLE subtasks (
    id         TEXT NOT NULL PRIMARY KEY,
    todo_id    TEXT NOT NULL REFERENCES todos (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    done       INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    position   INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

CREATE INDEX idx_subtasks_list ON subtasks (todo_id, position, id);

-- outbox and activity have no foreign key to projects: events outlive a purged
-- project, and one can arrive after the purge.
CREATE TABLE outbox (
    seq         INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id    TEXT NOT NULL UNIQUE,
    project_id  TEXT NOT NULL,
    type        TEXT NOT NULL,
    payload     TEXT NOT NULL CHECK (json_valid(payload)),
    traceparent TEXT,
    created_at  TEXT NOT NULL,
    sent_at     TEXT
) STRICT;

CREATE INDEX idx_outbox_unsent ON outbox (seq) WHERE sent_at IS NULL;
CREATE INDEX idx_outbox_created_at ON outbox (created_at);

CREATE TABLE activity (
    event_id    TEXT NOT NULL PRIMARY KEY,
    project_id  TEXT NOT NULL,
    seq         INTEGER NOT NULL,
    type        TEXT NOT NULL,
    actor_id    TEXT NOT NULL,
    data        TEXT NOT NULL CHECK (json_valid(data)),
    occurred_at TEXT NOT NULL
) STRICT;

CREATE INDEX idx_activity_feed ON activity (project_id, seq DESC);

-- +goose Down
DROP TABLE activity;
DROP TABLE outbox;
DROP TABLE subtasks;
DROP TABLE todos;
DROP TABLE invitations;
DROP TABLE project_members;
DROP TABLE projects;
