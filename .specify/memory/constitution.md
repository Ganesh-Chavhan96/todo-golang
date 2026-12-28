# Todo-Golang constitution

This constitution applies to both services (auth and todo). MUST marks a requirement; SHOULD marks a default that needs a written reason to skip. The product requirements are in `docs/requirements/requirements-v1.md`.

Plans MUST follow the approved design in `docs/design/phase2-design.md` (including its fail policy); deviations require a constitution or design amendment.

## Core principles

### 1. Spec first

- A change to behavior MUST start in its spec or contract, before the code.
- Each service MUST have one OpenAPI 3.0.3 spec in `api/openapi/`. REST paths MUST be versioned under `/api/v1`. oapi-codegen SHOULD generate models only.
- gRPC contracts MUST be `.proto` files in `api/proto/`, managed with buf. Breaking changes MUST NOT merge unnoticed.
- DBML MUST be the schema design source. goose SQL migrations are written by hand and MUST be updated in the same PR as the DBML.
- The files in `api/` are the source of truth for contracts. Contract drafts in a Spec Kit feature directory MUST NOT replace them.

### 2. Layering and layout

- Services MUST use go-kit layers: transport → endpoint → service → store. A layer MUST call only the next one; no layer is skipped. PR review MUST enforce this.
- Business rules and authorization MUST live in the service layer. SQL MUST live in the store layer.
- The repository MUST be one Go module with the official Go layout: `cmd/`, `internal/` and `api/`. Shared code MUST go in `internal/platform`.
- Each service MUST own its own SQLite database. A service MUST NOT read another service's database.

### 3. Error contract

- Every API error MUST use this shape: `{"error":{"code","message","request_id","details"}}`.
- Error codes MUST be stable and documented in OpenAPI. Clients and tests MUST rely on `code`, not on `message`.
- A non-member of a project MUST get 404, not 403, so the project's existence isn't revealed.
- Error responses MUST NOT expose internal details such as SQL or stack traces.

### 4. Cursor pagination

- Every list MUST use cursor pagination with an HMAC-signed, opaque keyset cursor. `OFFSET` MUST NOT be used.
- Ordering MUST be stable and unique, such as `(created_at, id)` or `(position, id)`. Nullable sort keys MUST be handled explicitly.
- Signatures MUST be verified with `hmac.Equal`. A cursor MUST be rejected if the sort or filter changed.
- Every list MUST enforce a maximum page size.

### 5. Testing

Tests are required, not optional. This is a standing, explicit request for test tasks in every Spec Kit feature spec and `tasks.md`.

- Every user story MUST have acceptance criteria. Every end-user story MUST have its own Gherkin `.feature` file; developer-facing stories in spec work items MAY instead be checked by scripts and lint.
- Changes to behavior MUST have unit tests.
- Stores and caches MUST have integration tests against real SQLite and Valkey, not mocks.
- E2e tests MUST use godog through `go test`, under `test/e2e/`, as black-box tests against running services.
- Concurrent writes MUST have concurrency tests, including checks for duplicate or skipped records during pagination.
- Race tests (`go test -race`) MUST run in CI or a Linux container.
- Load tests MUST use k6, following the method in the requirements.

### 6. Security

- Secrets MUST NOT be committed to git. They MUST come from the environment or a gitignored file.
- Passwords MUST be stored only as salted password hashes.
- Logs MUST be structured and MUST redact secrets, tokens and personal data.
- Every request MUST be authenticated and authorized unless its spec marks it public.

### 7. Operations

- Every request MUST carry a request ID that appears in logs and error responses.
- Services MUST emit OpenTelemetry traces (propagated across gRPC) and Prometheus metrics.
- Every service MUST expose `/healthz` and `/readyz`.
- Network and database calls MUST have timeouts. Connection and worker pools MUST be bounded.
- Services MUST shut down gracefully.

### 8. Simplicity and scope

- Code SHOULD be the simplest that meets the acceptance criteria.
- A new dependency or abstraction SHOULD have a stated reason in the plan or PR.
- Nice-to-haves MUST go to GitHub issues labelled `backlog`, not into the current change.

## Process

- Each issue MUST have its own branch, and commits MUST follow Conventional Commits.
- `main` MUST change only through pull requests. Branch protection enforces this: it requires the CI checks to pass and a linear history, and the repository allows squash merges only.
- The names of the required checks include one per Dockerfile. A change that adds, renames or removes a Dockerfile MUST update the branch protection list.
- Each PR MUST say `Closes #n`, and its title MUST be a conventional-commit title.
- A PR MUST have reviewer approval and green CI before merge.
- The reviewer MAY fix tiny problems in the same PR: at most about 10 changed lines in total, limited to docs, code comments, typos and small wording in user-facing strings. It MUST NOT change code logic, tests, CI or configuration, schemas or dependencies, and MUST record the fix in a PR comment.
- Merges MUST be squash merges that use the PR title.
- Spec Kit's specify, plan, tasks and implement steps map to spec, design, GitHub issues and developer PRs.

## Governance

- This constitution takes precedence over Spec Kit templates, skills, plans and task lists that conflict with it.
- Every plan's constitution check and every PR review MUST verify compliance. An exception MUST be justified in writing in the plan or PR and approved by the user.
- Amendments MUST be made through a PR that states the reason and the impact, approved by the user. The PR MUST update the version, the amendment date and any affected templates.
- Versions follow semantic versioning: major for removing or redefining a principle, minor for adding a principle or section, patch for clarifications.
- Spec Kit event hooks MUST stay disabled.
- Amendment 1.0.1 (2026-12-23): bound plans to the approved design, because the constitution referenced only the requirements. Impact: plans are checked against the design; no templates changed.
- Amendment 2.0.0 (2026-12-23): only end-user stories need a Gherkin `.feature` file, because developer-facing stories in spec work items have no running behavior to test black-box. Impact: such stories may be checked by scripts and lint; end-user stories are unchanged; no templates changed.
- Amendment 2.1.0 (2026-12-28): recorded how the project runs (layering enforced in review, branch protection with required CI checks and squash merges, the reviewer tiny-fix rule), because the text still said branch protection wasn't available. Impact: process only; no templates changed.

**Version**: 2.1.0 | **Ratified**: 2026-12-23 | **Last amended**: 2026-12-28
