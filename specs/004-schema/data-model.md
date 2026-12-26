# Data model

The column definitions are in [auth.dbml](../../docs/design/schema/auth.dbml) and [todo.dbml](../../docs/design/schema/todo.dbml). All tables are `STRICT`.

## Parity of tables and columns

`validate.py` compares these, with types and nullability, between DBML and the migrated database. `?` marks a nullable column.

| Database | Table | Columns (same in DBML and SQL) |
|---|---|---|
| auth | `users` | `id`, `email`, `username`, `password_hash`, `display_name`, `created_at`, `updated_at` |
| auth | `refresh_tokens` | `id`, `user_id`, `family_id`, `token_hash`, `expires_at`, `revoked_at?`, `replaced_by?`, `created_at` |
| todo | `projects` | `id`, `owner_id`, `name`, `description`, `created_at`, `updated_at`, `deleted_at?`, `deleted_by?` |
| todo | `project_members` | `project_id`, `user_id`, `role`, `joined_at` |
| todo | `invitations` | `id`, `project_id`, `inviter_id`, `invitee_id`, `status`, `expires_at`, `created_at`, `responded_at?` |
| todo | `todos` | `id`, `project_id`, `title`, `description`, `status`, `priority`, `due_date?`, `assignee_id?`, `creator_id`, `position`, `version`, `created_at`, `updated_at`, `deleted_at?`, `deleted_by?`, `trashed_with_project` |
| todo | `subtasks` | `id`, `todo_id`, `title`, `done`, `position`, `created_at`, `updated_at` |
| todo | `outbox` | `seq`, `event_id`, `project_id`, `type`, `payload`, `traceparent?`, `created_at`, `sent_at?`, `parked_at?`, `park_reason?` |
| todo | `activity` | `event_id`, `project_id`, `seq`, `type`, `actor_id`, `data`, `occurred_at` |

## Differences DBML can't express

`STRICT`, `COLLATE NOCASE`, partial indexes, the expression in `idx_todos_due` and `DESC` in `idx_activity_feed`. They are DBML notes, and the SQL is authoritative for them.

## Deletion behavior

| Reference | On delete |
|---|---|
| `refresh_tokens.user_id` → `users` | cascade |
| `refresh_tokens.replaced_by` → `refresh_tokens` | set null |
| `project_members.project_id`, `invitations.project_id`, `todos.project_id` → `projects` | cascade |
| `subtasks.todo_id` → `todos` | cascade |

## Queries and indexes

| Query | Index |
|---|---|
| Projects of a user, ordered by project ID (UUIDv7, so by creation) | `idx_project_members_user` |
| Trashed projects visible to a member | `idx_projects_trash` |
| Members | `idx_project_members_list` |
| Invitations of a project; inbox | `idx_invitations_project`; `idx_invitations_invitee` |
| Invitation expiry | `idx_invitations_expiry` |
| Board column; todos by position (default sort, no status filter); by creation; by due date | `idx_todos_board`; `idx_todos_position`; `idx_todos_created`; `idx_todos_due` |
| Trashed todos of a project | `idx_todos_trash` |
| Trash purge | `idx_todos_purge`, `idx_projects_trash` |
| Subtasks and their progress | `idx_subtasks_list` |
| Unsent events; parked events; 7-day retention | `idx_outbox_unsent`; `idx_outbox_parked`; `idx_outbox_created_at` |
| Activity feed | `idx_activity_feed` |
| Refresh token family; cleanup | `idx_refresh_tokens_family_id`; `idx_refresh_tokens_expires_at` |

The filters `assignee`, `priority`, `overdue` and `q` are applied while scanning one project's index. A `priority` sort isn't offered, so it has no index.

## State

- `invitations.status`: `pending` → `accepted`, `declined`, `cancelled` or `expired`.
- `todos.status`: any of `pending`, `in_progress` and `done`, in any order.
- Trash: `deleted_at` and `deleted_by` are set and cleared together. `trashed_with_project` is 1 only for todos trashed with their project.
