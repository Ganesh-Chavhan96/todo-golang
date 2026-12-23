# Tasks: database schemas and initial migrations

**Input**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md), [data-model.md](data-model.md), [quickstart.md](quickstart.md)

**Tests**: required by the constitution. `validate.py` holds them.

## Phase 1: setup

- [X] T001 Write the check script for up/down/up, data rules, query plans and parity in `specs/004-schema/validate.py`

## Phase 2: user story 1, create each service database (P1, MVP)

**Independent test**: up, down and up on an empty database.

- [X] T002 [P] [US1] Write the auth schema source in `docs/design/schema/auth.dbml` (data-model.md `users`, `refresh_tokens`)
- [X] T003 [P] [US1] Write the todo schema source in `docs/design/schema/todo.dbml` (data-model.md: the 7 todo tables)
- [X] T004 [P] [US1] Write `internal/auth/store/migrations/00001_init.sql` from `auth.dbml`, with Up and Down
- [X] T005 [P] [US1] Write `internal/todo/store/migrations/00001_init.sql` from `todo.dbml`, with Up and Down

## Phase 3: user story 2, the database refuses invalid data (P1)

**Independent test**: each write that breaks a rule is rejected.

- [X] T006 [US2] Add the unique, `CHECK` and reference constraints to both migrations: data-model.md `users.email`, `users.username`, `project_members.role`, `invitations.status`, `todos.status`, `todos.priority`, `todos.trashed_with_project`, `subtasks.done`

## Phase 4: user story 3, lists and jobs stay fast (P2)

**Independent test**: every list and job query plan uses an index.

- [X] T007 [US3] Add the list and job indexes to both migrations and DBML files

## Phase 5: user story 4, design and database agree (P2)

**Independent test**: the parity check reports no difference.

- [X] T008 [US4] Record the table and column parity in `specs/004-schema/data-model.md`

## Phase 6: polish

- [X] T009 Run every step in `specs/004-schema/quickstart.md`

## Dependencies and order

T001 first. T002 before T004, and T003 before T005; the auth and todo pairs can run in parallel. T006–T008 need T004 and T005. T009 is last. Suggested MVP: user story 1.
