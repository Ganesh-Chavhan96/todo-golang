# Data model: Todo service contract

API resources only. Stored tables are in design section 3, and the DBML is written in S1-4. Field constraints are defined in [`todo.yaml`](../../api/openapi/todo.yaml) under `components.schemas`, which is canonical.

| Schema | Built from | Notes |
|---|---|---|
| `Project`, `TrashedProject` | `projects`, `project_members` | `role` is the caller's role, and `shared` is derived |
| `Member` | `project_members` and auth users | |
| `Invitation` | `invitations`, `projects` and auth users | `pending` can become `accepted`, `declined`, `cancelled` or `expired`, all final |
| `Todo`, `TrashedTodo` | `todos`, `subtasks` | `subtask_progress` is derived. `version` rises on edit, move and unassignment of a departed member, not on trash, restore, subtask changes or neighbor renumbering |
| `Subtask` | `subtasks` | |
| `ActivityEvent` | `activity` | Envelope from design section 5 |
| `Error` | None | Design section 5 |
