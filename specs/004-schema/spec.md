# Feature specification: database schemas and initial migrations

**Feature branch**: `s1-4-schema`

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "DBML schemas and initial goose migrations for auth.db and todo.db (work item S1-4, issue #27)"

**Design**: [Phase 2 design](../../docs/design/phase2-design.md), §1, §3 and §5

## User scenarios and testing *(mandatory)*

The users of this feature are the developers of the auth and todo stores (S3-1, S4-1 and later). It adds no behavior that an end user can see.

### User story 1: create each service database (priority: P1)

A developer starts from an empty database and gets the full schema of their service, and can take it back to empty.

**Why this priority**: no store code can be written without the tables.

**Independent test**: apply, revert and reapply each service's migrations on an empty database with foreign keys enforced.

**Acceptance scenarios**:

1. **Given** an empty database, **When** the migrations are applied, **Then** every table and index of that service exists.
2. **Given** a migrated database that holds data, **When** the migrations are reverted, **Then** no application table or index is left.
3. **Given** a reverted database, **When** the migrations are applied again, **Then** they succeed.

---

### User story 2: the database refuses invalid data (priority: P1)

A developer relies on the database to hold the data rules even if two requests race.

**Why this priority**: uniqueness and allowed values can't be guaranteed by checks in code alone.

**Independent test**: write rows that break each rule and see each write rejected.

**Acceptance scenarios**:

1. **Given** a user, **When** another user is added with the same email or username in a different letter case, **Then** it is rejected.
2. **Given** a pending invitation, **When** a second pending invitation is added for the same project and invitee, **Then** it is rejected.
3. **Given** an invitation that is no longer pending, **When** the same person is invited again, **Then** it is accepted.
4. **Given** an unknown role, status or priority, **When** it is written, **Then** it is rejected.
5. **Given** a project with members, invitations, todos and subtasks, **When** the project is permanently deleted, **Then** those rows are deleted with it, and its queued events are kept.

---

### User story 3: lists and background jobs stay fast (priority: P2)

A developer can page through every list, and run every cleanup job, without reading whole tables.

**Why this priority**: every list is paged by keyset, and the purge and relay jobs run continuously.

**Independent test**: ask the database for its query plan for each list and job query and see an index used.

**Acceptance scenarios**:

1. **Given** the schema, **When** the plan of each list query is read, **Then** it uses an index.
2. **Given** the schema, **When** the plan of each cleanup query is read, **Then** it uses an index.

---

### User story 4: the design and the database agree (priority: P2)

A reviewer can check that the DBML schema source and the migrations describe the same tables and columns.

**Why this priority**: the migrations are written by hand, so they can drift.

**Independent test**: compare the table and column lists of both.

**Acceptance scenarios**:

1. **Given** the DBML files and the migrated databases, **When** they are compared, **Then** tables, columns, column types and nullability match.

### Edge cases

- A todo without a due date sorts after all dated todos, and paging across that boundary neither repeats nor skips rows.
- Email and username matching ignores the case of ASCII letters only.
- An invitation past its expiry that is still marked pending blocks a new one until it is marked expired (issue #20, fixed in S4).
- An activity event can arrive after its project is permanently deleted.

## Requirements *(mandatory)*

### Functional requirements

- **FR-001**: Each service MUST have its own schema with every table, column and constraint in design §3.
- **FR-002**: DBML MUST be the schema source, and the migrations MUST be written by hand to match it.
- **FR-003**: Every migration MUST have a working way down.
- **FR-004**: Identifiers MUST be stored as text (UUIDv7), and times as text in RFC 3339 UTC.
- **FR-005**: Email and username MUST each be unique regardless of letter case.
- **FR-006**: A project MUST have at most one pending invitation per invitee.
- **FR-007**: Roles, invitation statuses, todo statuses, priorities and yes/no flags MUST accept only their allowed values.
- **FR-008**: References inside one database MUST state what happens on deletion. There MUST be no references across databases.
- **FR-009**: Every list in design §4 and every cleanup job MUST be supported by an index.
- **FR-010**: Event sequence numbers MUST never be reused.
- **FR-011**: The constitution requires tests: the acceptance scenarios above MUST be checked by a repeatable script.

### Key entities

- **auth.db**: users and refresh tokens.
- **todo.db**: projects, project members, invitations, todos, subtasks, outbox and activity.

Details are in [data-model.md](data-model.md).

## Success criteria *(mandatory)*

### Measurable outcomes

- **SC-001**: Each database goes empty, up, down, up with 0 errors.
- **SC-002**: 100% of the rule violations in the acceptance scenarios are rejected.
- **SC-003**: 0 differences in tables, columns, types and nullability between DBML and the migrated databases.
- **SC-004**: 100% of the listed list and cleanup queries use an index.

## Assumptions

- Both databases are SQLite, as the approved design says, at version 3.37 or later (strict tables).
- **Migrations contain no `PRAGMA` statements.** The connection sets `foreign_keys`, WAL, `busy_timeout` and `_txlock` in S2-1. Without `foreign_keys=ON` on the connection, references are not enforced and cascades don't happen.
- Go code, the embedding of the migrations and the store integration tests belong to S2-1, S3-1 and S4-1.
- Text lengths, formats of IDs and times, and state transitions are validated by the service layer, not the database.
