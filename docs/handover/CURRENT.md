# Current handover

Last updated: 2026-12-23

## Project

Todo-Golang is a multi-user, project-based todo app: login, project list, a Kanban board per project (`pending`, `in_progress`, `done`) and ordered subtask checklists on todos. The backend is Go with go-kit, Valkey and SQLite in 2 services (auth and todo), with a lightweight React+Vite+TypeScript frontend. The main focus is the backend. It's a learning/portfolio, personal (non-commercial) project. The original brief comes first, and a training document ("Production-grade mini API") is a quality checklist on top. Workspace: `c:\Self_Learn_intai\Todo-Golang` (Windows 11).

## Current phase and status

- Phase 0 (brainstorm) and Phase 1 (research): done
- Early S0 tooling: **done**, tested and approved. It covers the handover docs, status line, hooks (`SubagentStart` and `SubagentStop` agent tracking, a context warning once per 10-point step from 70%, `SessionStart` handover injection, a `PreCompact` log), `.gitignore` and the workflow rule changes
- Phase 2 (design): **next**, awaiting the user's 2 queue decisions. The design needs user approval before the build starts
- The workspace isn't a git repo yet
- Nice-to-haves are in `docs/backlog.md`

## Key decisions

- Roles per project. The owner can do everything. Non-members get 404, not 403. No system admin
- Collaborators CAN create, edit, move and delete todos and subtasks (deleted todos go to trash), and leave the project. They CAN'T rename the project, delete the project, manage members, restore trash items or permanently delete trash items
- Private means owner only. Shared means at least 1 accepted collaborator. Shared is not public
- Invites go to registered users by email or username, expire after 7 days, and can be cancelled
- Auth: short-lived JWT access token, rotating refresh tokens, revocation and login rate limiting in Valkey
- Todos keep optional due date and assignee (a member), priority and position
- Trash for todos and projects: owner-only restore and permanent delete, 30-day purge. Subtask delete is permanent
- Cursor pagination on every list: HMAC-signed, keyset, never `OFFSET`
- Auth has public REST and internal gRPC. Todo validates JWTs locally. One SQLite database per service, goose migrations
- DBML is the schema source, and migrations are written by hand from it
- Spec-driven development with GitHub Spec Kit 1.5.1. OpenAPI 3.0.3 first, buf for proto, godog for Gherkin e2e, k6 for load (at least 1,000,000 requests)
- OTel → Collector → Zipkin and Prometheus. Docker Compose for dev, k3d for deployment
- Private monorepo `todo-golang` under `Ganesh-Chavhan96`, one branch per issue, worktrees for parallel developers, squash merge with a conventional-commit title
- The supervisor decides each merge after CI passes and the reviewer approves; a worker runs the merge command
- The supervisor never writes code. It delegates to researcher, developer-1 to developer-4, tester and reviewer. A developer runs the `/speckit-*` steps. Fix loop: at most 2 rounds, then ask the user

## Working rules (approved)

- The supervisor stays on Opus at medium effort. Worker effort is low or medium only
- Small track (docs, config or tooling, under ~200 lines): 1 developer, then one combined test-and-review pass by the reviewer
- Normal track: build → tester → reviewer
- Fix rounds cover only must-fix and should-fix findings. Nice-to-haves go to `docs/backlog.md` (GitHub issues labelled `backlog` once the repo exists)
- Work in vertical slices, keep briefs and reports compact, and research only new unknowns
- Session hygiene: update this file at every milestone and at the 70% warning. The user runs `/clear` at stage boundaries, then says "continue from the handover"

## Claude tooling

- The user works in the Claude Code CLI in VS Code's integrated terminal, connected with `/ide`
- Left-side agent bar: option A. Active workers are shown on line 2 of the status line, because the user runs the Claude Code CLI in VS Code's integrated terminal
- Write this file at every milestone and when context reaches 70% or more. Keep it under 9,500 characters

## Pending user decisions

1. **PENDING: queue emulator.** LocalStack (Hobby plan, free for personal non-commercial use; needs an account and an auth token, `LOCALSTACK_AUTH_TOKEN`, in a gitignored `.env`, never committed) or ElasticMQ (free, Apache-2.0, SQS API; needs an AWS SDK v2 smoke test)
2. **PENDING: queue scope.** A = events plus a worker building a per-project activity feed in the UI (recommended), B = publish only, C = drop it

## Open items for Phase 2 design

- Password hashing: argon2id or bcrypt
- Fail-open/closed policy (proposed: closed for revocation, open for rate limits)
- Task runner: Go task runner or PowerShell scripts
- Whether collaborators can view the trash

## Next steps

1. The user starts the CLI in VS Code's integrated terminal from the project root, runs `/ide` and says "continue from the handover"
2. Get the user's 2 **PENDING** queue decisions: emulator (LocalStack Hobby or ElasticMQ) and scope (A activity feed, recommended; B publish only; C drop)
3. Phase 2 design: architecture, repo layout, DBML, API/gRPC contract outline, cursor, error and rate-limit design, event schema, S0–S11 work items and decisions on the open items above. Then get user approval
4. The rest of S0: repo creation, Spec Kit and CI

Build stages after that: S1 specs, S2 platform, S3 auth, S4 projects and invitations, S5 board, S6 events and hardening, S7 frontend, S8 e2e and concurrency, S9 k3d, S10 load test, S11 design note and demo.

## Environment status (2026-12-23)

- Installed: Go 1.27.1 (CGO disabled, no gcc), Node 26 with npm 11, Python 3.15 (may be the Windows Store alias), git 2.56, gh 2.108 (logged in as `Ganesh-Chavhan96`, `repo` and `workflow` scopes; restart VS Code so `gh` is on PATH), Docker Engine 29.10 (Docker Desktop 4.103; running, 15 GiB and 14 CPUs), Compose v5.8, kubectl 1.36, k6 2.4, Claude Code CLI
- Verified: uv 0.14.0, PowerShell 7.7.1, k3d 5.9.0, buf 1.76.0, git `user.name` and `user.email` set
- **Still to install:** golangci-lint (not found on PATH)
- Race tests run in CI or Linux containers

## Detail

Read `docs/requirements/requirements-v1.md` for full requirements, stack versions and process. History: `docs/handover/history/2026-12-23-planning.md`.
