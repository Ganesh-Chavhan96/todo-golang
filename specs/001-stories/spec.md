# Feature specification: user stories, acceptance criteria and Gherkin features

**Feature branch**: `s1-1-stories`

**Created**: 2026-12-23

**Status**: Draft

**Input**: Work item S1-1 of the [approved design](../../docs/design/phase2-design.md): stories, acceptance criteria and Gherkin features for Todo-Golang

## User scenarios and testing

The detailed stories (`US-01` to `US-27`) and criteria are in [docs/stories](../../docs/stories/README.md). The six journeys below group them, so the two don't repeat each other.

### User story 1: accounts and sessions (priority: P1)

A person registers, logs in, stays logged in, logs out and manages their account. Covers US-01 to US-06.

**Why this priority**: every other journey needs an authenticated user.

**Independent test**: run the `us01` to `us06` features against the auth service.

**Acceptance scenarios**:

1. **Given** a registered user, **when** they log in, **then** they get an access token and a refresh token
2. **Given** a rotated refresh token, **when** the old one is used again, **then** its whole family is revoked

---

### User story 2: projects and access (priority: P1)

A user creates and manages projects, and nobody else can tell they exist. Covers US-07 to US-10.

**Why this priority**: projects hold all other data, and access rules protect it.

**Independent test**: run the `us07` to `us10` features.

**Acceptance scenarios**:

1. **Given** a non-member, **when** they request anything in a project, **then** they get "not found"
2. **Given** a collaborator, **when** they try to delete the project, **then** it's forbidden

---

### User story 3: board, todos and subtasks (priority: P1)

Members plan work on a three-column board with ordered checklists. Covers US-16 to US-20.

**Why this priority**: this is the core value of the product.

**Independent test**: run the `us16` to `us20` features.

**Acceptance scenarios**:

1. **Given** two members who read the same todo, **when** both save, **then** only one succeeds
2. **Given** a column, **when** a todo is moved before another, **then** the order is kept

---

### User story 4: invitations and members (priority: P2)

An owner shares a project, and collaborators join or leave. Covers US-11 to US-15.

**Why this priority**: it turns a personal list into a team board.

**Independent test**: run the `us11` to `us15` features.

**Acceptance scenarios**:

1. **Given** a pending invitation, **when** the invitee accepts, **then** they become a collaborator
2. **Given** an invitation older than 7 days, **when** the invitee accepts, **then** they get a conflict

---

### User story 5: trash (priority: P2)

Deleted todos and projects can be recovered by the owner for 30 days. Covers US-21 to US-24.

**Why this priority**: it protects users from mistakes.

**Independent test**: run the `us21` to `us24` features.

**Acceptance scenarios**:

1. **Given** a trashed todo, **when** the owner restores it, **then** it returns to the board
2. **Given** an item trashed 31 days ago, **when** the purge runs, **then** it's gone

---

### User story 6: activity and protection (priority: P3)

Members follow changes, and the service limits abuse and fails safely. Covers US-25 to US-27.

**Why this priority**: it matters for operations, but the app is usable without it.

**Independent test**: run the `us25` to `us27` features.

**Acceptance scenarios**:

1. **Given** a change to a project, **when** a member opens the feed, **then** the event appears
2. **Given** an unavailable revocation store, **when** a user makes a request, **then** it's refused

### Edge cases

- Concurrent edits, and inserts while someone pages through a list
- Reuse of a rotated refresh token
- Expired, cancelled and duplicate invitations
- A tampered cursor, or one used with a different filter or sort
- Todos trashed before their project was trashed
- Password changes, departing members and trashed projects with pending invitations

## Requirements

### Functional requirements

- **FR-001**: Every story MUST have an ID, numbered acceptance criteria and its own feature file
- **FR-002**: Every acceptance criterion MUST have at least one scenario tagged with its ID
- **FR-003**: The stories MUST cover authentication, projects, members, invitations, todos, subtasks, trash, activity, rate limits and the fail policy
- **FR-004**: Scenarios MUST encode the role rules: non-members get "not found", and collaborators get "forbidden" on owner-only actions
- **FR-005**: Error scenarios MUST check the stable error code, not the message
- **FR-006**: Every step MUST match a phrase in the step glossary
- **FR-007**: Behavior that the design doesn't state MUST be recorded in the stories README

### Key entities

- **User**, **session**, **project**, **member**, **invitation**, **todo**, **subtask**, **trash item** and **activity event**, as defined in the design's data model

## Success criteria

### Measurable outcomes

- **SC-001**: 100% of acceptance criteria have at least one linked scenario
- **SC-002**: All feature files parse with zero errors
- **SC-003**: 100% of steps match the glossary

## Assumptions

- The requirements and design are agreed, so no clarification round was needed
- Running the scenarios is out of scope. Step definitions come with the services and S8
- Behavior beyond the design is listed in [docs/stories](../../docs/stories/README.md#behavior-beyond-the-design)
