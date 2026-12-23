# Current handover

Last updated: 2026-12-23

## Project

Todo-Golang is a multi-user, project-based todo app: login, project list, a Kanban board per project (`pending`, `in_progress`, `done`) and ordered subtask checklists on todos. The backend is Go with go-kit, Valkey and SQLite in 2 services (auth and todo), with a lightweight React+Vite+TypeScript frontend. The main focus is the backend. It's a learning/portfolio, personal (non-commercial) project. The original brief comes first, and a training document ("Production-grade mini API") is a quality checklist on top. Workspace: `c:\Self_Learn_intai\Todo-Golang` (Windows 11), now a git repo.

## Current phase and status

- Phase 0 (brainstorm) and Phase 1 (research): done
- Phase 2 (design): **approved** 2026-12-23. See `docs/design/phase2-design.md`
- Phase 3 (build): stage S0 is complete. S1 (specs) is next
  - S0-1: done. Repo https://github.com/Ganesh-Chavhan96/todo-golang (private, squash-only), 18 labels, 12 milestones, backlog in GitHub issues labelled `backlog`
  - S0-2 (Spec Kit and constitution), S0-3 (CI, golangci-lint and go-task) and S0-4 (design docs): done. PRs #7, #10 and #11 are merged
  - S0-5 (handover move and doc tidy, PR #13) and S0-6 (review follow-ups, issue #22): done
- Nice-to-haves are GitHub issues labelled `backlog`
- `docs/` holds only project material. Agent workflow files live under `.claude/`

## Key decisions

- Roles per project. The owner can do everything. Non-members get 404, not 403. No system admin
- Collaborators CAN create, edit, move and delete todos and subtasks (deleted todos go to trash), and leave the project. They CAN'T rename the project, delete the project, manage members, restore trash items or permanently delete trash items
- Private means owner only. Shared means at least 1 accepted collaborator. Shared is not public
- Invites go to registered users by email or username, expire after 7 days, and can be cancelled
- Auth: Ed25519 JWT access token (15 minutes), rotating refresh tokens (7 days), argon2id passwords, revocation and rate limits in Valkey
- Queue: ElasticMQ everywhere (Compose, CI, k3d). SQS FIFO with a dead-letter queue, a transactional outbox and a per-project activity feed
- Fail policy: revocation fails closed (503), rate limits fail open, the board cache is bypassed
- Collaborators can view the trash but can't restore or permanently delete
- Task runner: Taskfile (go-task v3)
- One Go module. Full design (layout, data model, API, events, work items): `docs/design/phase2-design.md`
- Todos keep optional due date and assignee (a member), priority and position
- Trash for todos and projects: owner-only restore and permanent delete, 30-day purge. Subtask delete is permanent
- Cursor pagination on every list: HMAC-signed, keyset, never `OFFSET`
- Auth has public REST and internal gRPC. Todo validates JWTs locally. One SQLite database per service, goose migrations
- DBML is the schema source, and migrations are written by hand from it
- Spec-driven development with GitHub Spec Kit 1.5.1. OpenAPI 3.0.3 first, buf for proto, godog for Gherkin e2e, k6 for load (at least 1,000,000 requests)
- OTel → Collector → Zipkin and Prometheus. Docker Compose for dev, k3d for deployment
- Private monorepo `todo-golang` under `Ganesh-Chavhan96`, one branch per issue, worktrees for parallel developers, squash merge with a conventional-commit title
- The supervisor never writes code. It delegates to researcher, developer-1 to developer-4, tester and reviewer. A developer runs the `/speckit-*` steps. Fix loop: at most 2 rounds, then ask the user

## Working rules (approved)

- **Merge rule:** After the reviewer approves and CI is green, the reviewer runs the squash merge (`gh pr merge --squash --delete-branch --match-head-commit`), cleans up the worktree and reports to the supervisor. The supervisor continues without asking the user.
- The supervisor stays on Opus at medium effort. Worker effort is low or medium only
- Small track (docs, config or tooling, under ~200 lines): 1 developer, then one combined test-and-review pass by the reviewer
- Normal track: build → tester → reviewer
- Fix rounds cover only must-fix and should-fix findings. Nice-to-haves become GitHub issues labelled `backlog`
- Work in vertical slices, keep briefs and reports compact, and research only new unknowns
- Session hygiene: update this file at every milestone and at the 70% warning. The user runs `/clear` at stage boundaries, then says "continue from the handover"

## Claude tooling

- The user works in the Claude Code CLI in VS Code's integrated terminal, connected with `/ide`
- Left-side agent bar: option A. Active workers are shown on line 2 of the status line, because the user runs the Claude Code CLI in VS Code's integrated terminal
- Write this file at every milestone and when context reaches 70% or more. Keep it under 9,500 characters

## Pending user decisions

1. **Branch protection:** not available on a private repo on the free plan. Get GitHub Pro, or keep merging through PRs as a convention only
2. **Projects board:** needs the user to run `gh auth refresh -s project`

## Next steps

1. S1 specs, 4 items in parallel:
   - S1-1: stories and Gherkin
   - S1-2: `auth.yaml` and proto (with buf), including internal gRPC authentication (issue #21)
   - S1-3: `todo.yaml`, including pagination of member and subtask lists (issue #21)
   - S1-4: DBML and migrations

Build stages after that: S2 platform, S3 auth, S4 projects and invitations, S5 board, S6 events and hardening, S7 frontend, S8 e2e and concurrency, S9 k3d, S10 load test, S11 design note and demo.

## Environment status (2026-12-23)

- Installed: Go 1.27.1 (CGO disabled, no gcc), Node 26 with npm 11, Python 3.15 (may be the Windows Store alias), git 2.56, gh 2.108 (logged in as `Ganesh-Chavhan96`, `repo` and `workflow` scopes; restart VS Code so `gh` is on PATH), Docker Engine 29.10 (Docker Desktop 4.103; running, 15 GiB and 14 CPUs), Compose v5.8, kubectl 1.36, k6 2.4, golangci-lint 2.16.0, go-task 3.55.0, Claude Code CLI
- Verified: uv 0.14.0, PowerShell 7.7.1, k3d 5.9.0, buf 1.76.0, git `user.name` and `user.email` set
- Race tests run in CI or Linux containers

## Detail

Read `docs/requirements/requirements-v1.md` for full requirements, stack versions and process, and `docs/design/phase2-design.md` for the design. History: `.claude/handover/history/2026-12-23-planning.md`.

Restart instruction: "continue from the handover".
