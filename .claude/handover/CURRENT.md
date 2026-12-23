# Current handover

Last updated: 2026-12-23

## Project

Todo-Golang is a multi-user, project-based todo app: login, project list, a Kanban board per project (`pending`, `in_progress`, `done`) and ordered subtask checklists on todos. The backend is Go with go-kit, Valkey and SQLite in 2 services (auth and todo), with a lightweight React+Vite+TypeScript frontend. The main focus is the backend. It's a learning/portfolio, personal (non-commercial) project. The original brief comes first, and a training document ("Production-grade mini API") is a quality checklist on top. Workspace: `c:\Self_Learn_intai\Todo-Golang` (Windows 11), now a git repo.

## Current phase and status

- Phase 0 (brainstorm) and Phase 1 (research): done
- Phase 2 (design): **approved** 2026-12-23. See `docs/design/phase2-design.md`
- Phase 3 (build): stages S0 (foundation) and S1 (specs) are complete. Next: S2 platform
  - S0-1: done. Repo https://github.com/Ganesh-Chavhan96/todo-golang (private, squash-only), 18 labels, 12 milestones, backlog in GitHub issues labelled `backlog`
  - S0-2 (Spec Kit and constitution), S0-3 (CI, golangci-lint and go-task) and S0-4 (design docs): done. PRs #7, #10 and #11 are merged
  - S0-5 (handover move and doc tidy, PR #13) and S0-6 (review follow-ups, issue #22): done
- S1: done, and issue #21 is closed. Merged PRs:
  - #28: `auth.yaml`, proto, buf and `grpc-auth.md` (closes #25)
  - #29: `todo.yaml` (closes #26)
  - #30: stories and 27 Gherkin features, 115 acceptance criteria (closes #24)
  - #31: DBML, goose migrations, constitution 2.0.0 and design §6 decisions (closes #27)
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
- Added in S1 (decisions in `docs/design/phase2-design.md` §6; error precedence and limit rules in `api/openapi/todo.yaml`; priority storage in the todo migration; gRPC token in `docs/design/grpc-auth.md`):
  - A password change revokes the user's other refresh families and keeps the current session. Access tokens carry a `sid` (`family_id`) claim
  - Internal gRPC auth: static shared bearer token `INTERNAL_GRPC_TOKEN` (min 43 characters), optional `INTERNAL_GRPC_TOKEN_PREVIOUS` for rotation, plaintext inside Compose/k3d (`docs/design/grpc-auth.md`). S2-4 and S9 must supply it to both services
  - A removed or departed member's todos are unassigned (version bumped). Trashing a project cancels pending invites. A move bumps the version; trash, restore and subtask changes don't
  - Error precedence: non-member 404, then role 403, then state 404/409. A `limit` outside 1..100 → 400, never clamped
  - `due_date` is a nullable UTC RFC 3339 date-time. Priority is stored as 1–3 (low/medium/high)
  - Go module path: `github.com/Ganesh-Chavhan96/todo-golang`
  - Constitution 2.0.0: developer-facing stories may be checked by scripts and lint instead of Gherkin

## Working rules (approved)

- **Merge rule:** After the reviewer approves and CI is green, the reviewer runs the squash merge (`gh pr merge --squash --delete-branch --match-head-commit`), cleans up the worktree and reports to the supervisor. The supervisor continues without asking the user.
- The supervisor stays on Opus at medium effort. Worker effort is low or medium only
- Small track (docs, config or tooling, under ~200 lines): 1 developer, then one combined test-and-review pass by the reviewer
- Normal track: build → tester → reviewer
- Fix rounds cover only must-fix and should-fix findings. Nice-to-haves become GitHub issues labelled `backlog`
- Work in vertical slices, keep briefs and reports compact, and research only new unknowns
- Settle cross-item decisions in the design step before parallel builds
- Spec, docs and config items get one combined test-and-review pass by the reviewer (ask the user if over ~200 lines)
- Re-review briefs carry the full earlier findings list
- Each agent uses its own scratchpad subfolder (a script collision happened in S1)
- Handover updates are edited directly on main and pushed without an issue or PR, and without tester or reviewer
- Speed: no `gh pr checks --watch` waits (check once at the end); tools installed once and reused (no repeated npx downloads, goose as an installed binary); Spec Kit steps only for feature items, not for docs, config or tooling; the tester runs at low effort for mechanical re-checks
- Session hygiene: update this file at every milestone and at the 70% warning. The user runs `/clear` at stage boundaries, then says "continue from the handover"

## Claude tooling

- The user works in the Claude Code CLI in VS Code's integrated terminal, connected with `/ide`
- Left-side agent bar: option A. Active workers are shown on line 2 of the status line, because the user runs the Claude Code CLI in VS Code's integrated terminal
- Write this file at every milestone and when context reaches 70% or more. Keep it under 9,500 characters

## Pending user decisions

1. **Branch protection:** not available on a private repo on the free plan. Get GitHub Pro, or keep merging through PRs as a convention only
2. **Projects board:** needs the user to run `gh auth refresh -s project`

## Next steps

1. S2-1 first: `go.mod` and platform errors, config, log and sqlitex. sqlitex must set `foreign_keys` on the connection and write fixed-width timestamps
2. Then S2-2, S2-3 and S2-4 in parallel, then S2-5

Carry-overs:

- #20: expire stale invites before insert (S4)
- #36: `display_name` default `''` conflicts with the contract minimum of 1 (fix in S3)
- Purge must delete activity rows explicitly (S5-3)
- #19: Swagger UI paths for the 2 services (S2-4 and S3-3)
- Backlog issues #32–#43

Build stages: S2 platform, S3 auth, S4 projects and invitations, S5 board, S6 events and hardening, S7 frontend, S8 e2e and concurrency, S9 k3d, S10 load test, S11 design note and demo.

## Environment status (2026-12-23)

- Installed: Go 1.27.1 (CGO disabled, no gcc), Node 26 with npm 11, Python 3.15 (may be the Windows Store alias), git 2.56, gh 2.108 (logged in as `Ganesh-Chavhan96`, `repo` and `workflow` scopes; restart VS Code so `gh` is on PATH), Docker Engine 29.10 (Docker Desktop 4.103; running, 15 GiB and 14 CPUs), Compose v5.8, kubectl 1.36, k6 2.4, golangci-lint 2.16.0, go-task 3.55.0, Claude Code CLI
- Verified: uv 0.14.0, PowerShell 7.7.1, k3d 5.9.0, buf 1.76.0, git `user.name` and `user.email` set
- Race tests run in CI or Linux containers

## Detail

Read `docs/requirements/requirements-v1.md` for full requirements, stack versions and process, and `docs/design/phase2-design.md` for the design. History: `.claude/handover/history/2026-12-23-planning.md`.

Restart instruction: "continue from the handover".
