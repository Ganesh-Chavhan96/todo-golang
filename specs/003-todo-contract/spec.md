# Feature specification: Todo service contract

**Feature branch**: `s1-3-todo-contract` (feature directory `specs/003-todo-contract`)

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "Todo service REST contract"

## User scenarios and testing

### User story 1 - Work on a project board (Priority: P1)

A project member creates, lists, filters, edits, moves and deletes todos and their subtasks.

**Why this priority**: The board is the core of the product.

**Independent test**: Every board action has a documented request, response and error.

**Acceptance scenarios**:

1. **Given** a member, **When** they list todos page by page, **Then** each page gives a way to get the next one, or says there is none
2. **Given** a todo changed by someone else, **When** a member saves an older version, **Then** the change is rejected as a conflict
3. **Given** a member, **When** they move a todo, **Then** they can place it before or after another todo, but not both at once

### User story 2 - Manage projects, members and invitations (Priority: P2)

An owner manages a project and who can access it. Invitees accept or decline.

**Why this priority**: Sharing depends on it.

**Independent test**: Each operation states what owners, collaborators and non-members get.

**Acceptance scenarios**:

1. **Given** a collaborator, **When** they try an owner-only action, **Then** they are refused as forbidden
2. **Given** a non-member, **When** they try any project action, **Then** the project appears not to exist

### User story 3 - Recover from trash and follow activity (Priority: P3)

Members view trashed items and the activity feed. Only the owner restores or permanently deletes.

**Why this priority**: It adds safety and visibility to the core flows.

**Independent test**: Trash and activity operations are documented with their roles.

**Acceptance scenarios**:

1. **Given** a collaborator, **When** they view the trash, **Then** they see it but can't restore or permanently delete
2. **Given** project history, **When** a member reads the activity feed, **Then** the newest entries come first

### User story 4 - Operate the service (Priority: P3)

An operator checks liveness, readiness and metrics without signing in.

**Why this priority**: Needed for deployment.

**Independent test**: Each operational check is documented as public.

**Acceptance scenarios**:

1. **Given** no credentials, **When** an operator checks health, **Then** a result is returned

### Edge cases

- A page marker that was altered, or is used with a different filter or sort, is rejected
- Todos without a due date sort last
- Too many requests are refused with a time to retry
- A required dependency that is down gives an "unavailable" error
- The owner can't leave or be removed from their own project

## Requirements

### Functional requirements

- **FR-001**: The contract MUST cover every todo service operation in design section 4, plus liveness, readiness and metrics
- **FR-002**: Every operation except the three operational ones MUST require a signed-in user
- **FR-003**: Every list, including members and subtasks (issue #21), MUST be paged by an opaque marker with a default size of 25 and a maximum of 100, never by position in the result
- **FR-004**: The todo list MUST filter by status, assignee, priority, overdue and title, and sort with no-due-date items last
- **FR-005**: Moves MUST accept a "before" or "after" neighbor, never both. Todo moves also name the target status
- **FR-006**: Todo edits MUST carry the version read, and an old version MUST be a conflict
- **FR-007**: Each operation MUST state its role behavior: non-members get "not found", and collaborators get "forbidden" on owner-only actions
- **FR-008**: Every error MUST use the one documented shape and a stable code from design section 5
- **FR-009**: Every operation MUST show its input limits and examples

### Key entities

- **Project**: a named board with one owner and any number of collaborators
- **Member**: a user's role in a project
- **Invitation**: an offer to join, which is pending, accepted, declined, cancelled or expired
- **Todo**: a task with status, priority, optional due date and assignee, order and version
- **Subtask**: an ordered checklist item of a todo
- **Activity event**: a record of one change in a project

## Success criteria

### Measurable outcomes

- **SC-001**: 100% of the operations in design section 4 are described
- **SC-002**: The contract passes its automated check with 0 errors
- **SC-003**: 0 lists are paged by position
- **SC-004**: A client developer can build against the contract without reading service code

## Assumptions

- Sign-in tokens are issued by the auth service, which has its own contract
- The assumptions behind details the design leaves open are listed in [research.md](./research.md)
