# Todo-Golang requirements v1

Date: 2026-12-23. Status: requirements agreed, and the [Phase 2 design](../design/phase2-design.md) is approved. All decisions are listed under [Resolved decisions](#resolved-decisions) and [Resolved questions](#resolved-questions).

## Overview

A multi-user, project-based todo app. After login, users see their project list. Each project has a Kanban board with the statuses `pending`, `in_progress` and `done`. Each todo has an ordered subtask checklist. For example, the todo "Learn Go" has the subtasks syntax, goroutines and channels.

- Backend: Go with go-kit, Valkey and SQLite, split into 2 services (auth and todo)
- Frontend: lightweight React+Vite+TypeScript. The main focus is the backend
- Nature: a learning/portfolio project and personal (non-commercial) work
- Precedence: the original brief comes first. A training document ("Production-grade mini API", 8-week program) is used as a quality checklist on top

## Original brief deliverables

- Todo API in Go (go-kit, Valkey, SQLite)
- User stories with acceptance criteria
- Gherkin features for every feature
- Swagger docs served through a UI
- E2e tests for the whole API
- Load testing for all scenarios (k6)
- Official Go project layout and conventions
- Local deployment on k3d
- At least 2 services
- Work tracked in GitHub issues and a private repo
- Conventional commits

## Roles and visibility

### Roles

Roles are per project. There is no system admin.

| Role | Can | Cannot |
|---|---|---|
| Owner (the creator) | Everything: view the board; CRUD and move todos and subtasks; rename and describe the project; delete the project; invite collaborators, cancel invites, remove members; restore and permanently delete trash items | |
| Collaborator | View the project and board; create, edit, move and delete todos and subtasks (deleted todos go to trash); view the trash; leave the project | Rename the project, delete the project, manage members, restore trash items, permanently delete trash items |
| Non-member | Nothing. Gets 404 (not 403), so the project's existence isn't revealed | See the project |

### Visibility

Visibility is automatic.

- **Private**: only the owner is a member
- **Shared**: at least 1 collaborator has accepted an invite
- A project goes back to Private when all collaborators leave or are removed
- Shared is not public. Only members can ever see a project

## Invitations

- The owner invites an already-registered user by email or username
- The invitee sees the invite in their inbox and accepts or declines
- The owner can cancel a pending invite
- Invites expire after 7 days

## Auth service

- Register with email, username and password (the password is stored hashed)
- Login returns a short-lived JWT access token plus a refresh token
- Refresh tokens rotate on every use
- Logout revokes them. The revocation list is in Valkey
- View and update profile
- Change password
- Login rate limiting in Valkey
- Out of scope: email verification and password reset

## Todos, subtasks and trash

### Todos

Fields:

- Title
- Description
- Status: `pending`, `in_progress` or `done`
- Priority: low, medium or high
- Due date (optional)
- Assignee (optional, must be a project member)
- Creator
- Timestamps
- Position, for ordering within a column

Operations: CRUD, move between columns, reorder within a column, filter by assignee, priority or overdue, and search by title.

### Subtasks

- An ordered checklist. Each item has a title and a done flag
- Add, edit, check off, reorder, delete
- The todo shows progress, such as "2 of 5 done"
- Deleting a subtask is immediate and permanent (no trash)

### Trash

- Deleting a todo moves it to trash
- Deleting a project moves the project and all its todos to trash together
- Collaborators can view the trash, but only the owner can restore or permanently delete
- Items are purged automatically after 30 days

## Pagination

Pagination is cursor-based on every list: projects, board columns, trash and invitations.

- The cursor is opaque and HMAC-signed: `base64url(JSON{v, sort, fh, keys}) + "." + base64url(HMAC-SHA256)`
- Verify with `hmac.Equal`
- Reject the cursor if the sort or filter changed
- Keyset queries use a stable `(created_at, id)` or `(position, id)` ordering, never `OFFSET`
- Enforce a maximum page size
- Sort keys that can be null (such as due date) need explicit handling
- Tests check for duplicate or skipped records under concurrent writes

## Frontend screens

- Login and register
- Project list
- Kanban board with drag and drop
- Todo detail with subtasks
- Invitation inbox
- Member management (owner only)
- Trash
- Activity feed (per project)

## Architecture

### Services

- **Auth**: public REST plus an internal gRPC server with `GetUser`, `LookupUser` (by email or username) and `BatchGetUsers`
- **Todo**: public REST. Validates JWTs locally with auth's public key, and checks revocation only in Valkey

### Data

- Each service has its own SQLite database with goose migrations
- Valkey holds the revocation list and rate-limit counters
- Future work: a board read cache. It is not implemented in v1; the board reads go straight to SQLite

### Code layout and conventions

- go-kit layers: transport → endpoint → service → store
- Official Go layout: `cmd/`, `internal/` (`internal/platform` for shared code), `api/`

### API and operations

- Health endpoints: `/healthz` and `/readyz`
- Prometheus metrics
- Structured logs with secrets and personal data redacted
- Request IDs
- One consistent JSON error format with stable codes
- `/api/v1` versioning

### Routing (Traefik)

| Path | Target |
|---|---|
| `/api/v1/auth/*` | auth |
| `/api/v1/*` | todo |
| `/docs/auth/*` | auth (Swagger UI) |
| `/docs/todo/*` | todo (Swagger UI) |
| `/docs` | Redirect to `/docs/todo/` |
| `/` | frontend |

## Quality items from the training document

All accepted.

1. Cursor pagination rules (see [Pagination](#pagination))
2. Consistent error contract
3. Rate-limit design doc covering scope, algorithm (token bucket Lua script in Valkey), keys, fail-open/closed policy (see [Resolved questions](#resolved-questions)) and 429 with `Retry-After`
4. OpenTelemetry SDK: traces go through the OTel Collector (contrib) to Zipkin, and Prometheus scrapes metrics from each service's `/metrics`. Trace context is propagated across gRPC
5. Structured logs with redaction
6. Resilience: timeouts, bounded pools, graceful shutdown, health and readiness
7. Concurrency tests
8. Load-test method: warm-up, then sustained load, a documented read/write mix, at least 1,000,000 requests, client-side and server-side metrics, and a report with at least 3 findings and the mitigations tried
9. Docker Compose for development and integration tests, with k3d as the deployment target
10. A 2–4 page design note
11. An AWS-style queue integration: ElasticMQ, with events feeding a per-project activity feed (see [Resolved decisions](#resolved-decisions))
12. Idempotency keys: a later extra

## Docs and specs

- Spec-driven development with GitHub Spec Kit 1.5.1: one root `.specify/`, one constitution for both services, and Spec Kit's own `settings.json` event hooks disabled
- Spec Kit's specify, plan, tasks and implement steps map to spec, design, GitHub issues and developer PRs
- The supervisor can't run commands, so a developer runs the `/speckit-*` steps
- OpenAPI 3.0.3 is written first, one spec per service under `api/`
- oapi-codegen 2.9 generates models only, wired into go-kit
- Swagger UI 5.36 is embedded in each service
- Redocly lints the specs in CI
- `.proto` files are managed with buf
- DBML is the schema design source. `dbml2sql` can't output SQLite, so goose SQL migrations are written by hand from the DBML, with a PR checklist to keep them in step

## Testing

- User stories with acceptance criteria
- One Gherkin `.feature` file per story
- godog 0.16, run through `go test` (not the deprecated CLI), black-box against running services under `test/e2e/`
- Unit tests
- Integration tests against real SQLite and Valkey
- Concurrency tests
- k6 scenarios: smoke, load, stress, spike, soak and breakpoint
  - Cover auth, browsing, todo and subtask CRUD, and collaboration
  - Use `ramping-arrival-rate` for warm-up, then `constant-arrival-rate` for sustained load
  - Output to Prometheus remote write

## Stack versions

From research on 2026-12-23.

| Component | Version | Notes |
|---|---|---|
| go-kit | 0.13.0 | Dormant, so test it against grpc 1.86 early |
| grpc-go | 1.86 | |
| buf | 1.76 | |
| protoc-gen-go | 1.36.12 | |
| protoc-gen-go-grpc | 1.6.2 | |
| modernc.org/sqlite | 1.64 | Pure Go, no CGO. One writer connection with WAL, `_txlock=immediate`, `busy_timeout` 5000 and `foreign_keys`, plus a read-only pool of 4–8 connections |
| goose | 3.30 | Embedded and run at startup (one replica, `Recreate` strategy) |
| Valkey | 9.2.2 | |
| valkey-go | 1.0.81 | |
| OTel Collector contrib | 0.167 | |
| Zipkin | 3.6.1 | |
| Prometheus | 3.17 | |
| k6 | 2.4 | |
| k3d | 5.9 | Pin k3s to 1.35.x (the default 1.32 is old), with Traefik v3 |
| oapi-codegen | 2.9 | |
| godog | 0.16 | |
| Swagger UI | 5.36 | |
| Redocly | 2.98 | |
| GitHub Spec Kit | 1.5.1 | |

## Process

- GitHub private monorepo `todo-golang` under the account `Ganesh-Chavhan96` (`gh` is authenticated)
- Issues with labels, a milestone per stage, and a GitHub Projects board
- One branch per issue (for example, `feat/12-project-invitations`). Parallel developers use separate git worktrees
- Each PR says "Closes #n"
- CI on GitHub Actions: golangci-lint, `go vet`, unit and integration tests, buf lint and breaking checks, Redocly lint, commit-lint of PR titles, frontend build, Docker image builds
- Changes reach `main` through PRs. Merges are squash merges with a conventional-commit title
- Branch protection isn't available on a private repo on the free plan, so merging through PRs is a convention until the user decides otherwise
- After the reviewer approves and CI is green, the reviewer runs the squash merge (`gh pr merge --squash --delete-branch --match-head-commit`), cleans up the worktree and reports to the supervisor. The supervisor continues without asking the user.

## Agent workflow

- A supervisor/architect agent never writes code. It delegates to researcher, developer-1 to developer-4, tester and reviewer
- Order: intake → research → design → user approval → build → test → review → fix loop (at most 2 rounds, then ask the user) → merge → close
- Small track (docs, config or tooling, under ~200 lines): 1 developer, then one combined test-and-review pass by the reviewer. Normal track: build → tester → reviewer. Fix rounds cover only must-fix and should-fix findings, and nice-to-haves become GitHub issues labelled `backlog`
- Merging follows the merge rule under [Process](#process)
- The supervisor stays on Opus at medium effort. Worker effort is low or medium only

## Claude tooling

- The user runs the Claude Code CLI inside VS Code's integrated terminal, connected with `/ide`. Diffs open in VS Code, and the Source Control panel is used to review changes
- The status line shows model, context %, cost, session, branch and active workers
- Left-side agent bar: option A. Active workers are shown on line 2 of the status line, because the user runs the Claude Code CLI in VS Code's integrated terminal
- Handover: the model writes `.claude/handover/CURRENT.md` at every milestone and when context reaches 70% or more
- The status line and hooks are built and tested: `SubagentStart` and `SubagentStop` agent tracking, a context warning at ≥70% that fires once per 10-point step, `SessionStart` injection of `CURRENT.md`, and a `PreCompact` log

## Environment

As of 2026-12-23.

- Installed:
  - Go 1.27.1 (CGO disabled, no gcc)
  - Node 26 with npm 11
  - Python 3.15 (may be the Windows Store alias)
  - git 2.56
  - gh 2.108, logged in as `Ganesh-Chavhan96` with the `repo` and `workflow` scopes (restart VS Code so `gh` is on PATH)
  - Docker Engine 29.10 (Docker Desktop 4.103), running, with 15 GiB and 14 CPUs available to it
  - Compose v5.8
  - kubectl 1.36
  - k6 2.4
  - golangci-lint 2.16.0
  - go-task 3.55.0
  - Claude Code CLI
- Also verified: uv 0.14.0, PowerShell 7.7.1, k3d 5.9.0 and buf 1.76.0. Git `user.name` and `user.email` are set
- `make` isn't needed. The task runner is Taskfile (go-task v3)
- Race tests run in CI or Linux containers

## Phases and stages

| Phase | Content | Status |
|---|---|---|
| 0 | Brainstorm | Done |
| 1 | Research | Done |
| 2 | Design: architecture, repo layout, DBML, API/gRPC contract outline, cursor, error and rate-limit design, event schema, and S0–S11 work items, followed by user approval | Done: [design](../design/phase2-design.md) approved 2026-12-23 |
| 3 | Build stages S0–S11 | In progress: S0 done (PRs #7, #10, #11 and #13, plus the issue #22 tidy PR). S1 Specs is next |

| Stage | Content |
|---|---|
| S0 | Foundation: repo, Spec Kit with constitution, labels and milestones, CI, status line, hooks, handover |
| S1 | Specs: stories, acceptance criteria, Gherkin, OpenAPI, proto, DBML, migrations |
| S2 | Platform: Go modules, shared packages for errors, logging, config, OTel and cursor, Docker Compose, a go-kit+grpc spike, an SQS SDK smoke test against ElasticMQ |
| S3 | Auth service |
| S4 | Projects, invitations and members |
| S5 | Board: todos, subtasks, trash, pagination |
| S6 | Events, activity feed and hardening |
| S7 | Frontend |
| S8 | E2e and concurrency |
| S9 | k3d |
| S10 | Load testing and report |
| S11 | Design note, README and demo |

## Out of scope for v1

- Reminders and notifications
- Email verification and password reset
- A system admin role
- Public projects
- Recurring todos
- Real-time WebSockets
- Ownership transfer

## Resolved decisions

### 1. Queue emulator

**ElasticMQ everywhere**: Docker Compose, CI and k3d (a plain Deployment plus a Service). It's free, Apache-2.0 and has an SQS API. LocalStack isn't used, so no account or auth token is needed. Queues are defined in the ElasticMQ config. Compatibility with the AWS SDK v2 is checked by a smoke test in S2-5.

### 2. Queue scope

**Option A**: publish events (`TodoCreated`, `TodoMoved`, `MemberInvited` and so on), plus a worker that builds a per-project activity feed shown in the UI.

## Resolved questions

Decided in the [Phase 2 design](../design/phase2-design.md).

| Question | Answer |
|---|---|
| Password hashing | argon2id (64 MiB, t=3, p=2) |
| Fail-open/closed policy | Revocation checks fail closed (503). Rate limits fail open, with a warning log and a metric. A board cache is future work, not implemented in v1 |
| Task runner | Taskfile (go-task v3) |
| Can collaborators view the trash? | Yes, but they can't restore or permanently delete |
