# Phase 2 design

Approved: 2026-12-23. Amended: 2026-12-23 (pre-S2 triage), 2026-12-23 (S2 batch), 2026-12-24 (S2-5), 2026-12-24 (S3). Requirements: [requirements-v1.md](../requirements/requirements-v1.md).

## Contents

1. [Architecture](#1-architecture)
2. [Repo layout](#2-repo-layout)
3. [Data model](#3-data-model)
4. [API outline](#4-api-outline)
5. [Cross-cutting concerns](#5-cross-cutting-concerns)
6. [Resolved open questions](#6-resolved-open-questions)
7. [Queue emulator](#7-queue-emulator)
8. [Work items](#8-work-items)
9. [Stage S3 decisions](#9-stage-s3-decisions)

## 1. Architecture

### Auth service

- Public REST on `:8081` and internal gRPC on `:9091`
- Own database: `auth.db`
- gRPC service `auth.v1.UserService`:
  - `GetUser`
  - `LookupUser`, by email or username
  - `BatchGetUsers`, up to 100 users

Tokens:

| Item | Design |
|---|---|
| Access token | Ed25519 (EdDSA) JWT with a 15-minute TTL (`ACCESS_TOKEN_TTL`) |
| Access token claims | `iss=todo-golang-auth`, `aud=todo-golang`, `sub` (user ID), `sid` (`family_id`), `jti`, `iat` and `exp` |
| Key ID | `kid` is the RFC 7638 JWK thumbprint (base64url SHA-256) of the public key |
| Refresh token | Lasts 7 days (`REFRESH_TOKEN_TTL`) and is stored hashed in SQLite with a `family_id`. It rotates on every use, and reusing an old one revokes the whole family and, with the same key and TTL as a logout, its access tokens. If Valkey can't be written then, the answer is still 401, the failure is logged, and the access tokens live until they expire |
| Logout | Revokes the refresh token family (sets `revoked_at` on all tokens in the family) in `auth.db`, and puts the access token's `jti` in the Valkey revocation list, as key `revoked:jti:{jti}` with a TTL of the token's remaining life plus the 30 s leeway, and at least 1 s. It also puts the session in the list, as key `revoked:sid:{sid}` with a TTL of the access token lifetime plus the 30 s leeway, which rejects the earlier access tokens of the session. An unexpired refresh token of the same user in the body that belongs to another family, even an already revoked one, gets that family revoked and its `revoked:sid:{sid}` key set the same way, before the current session's, so that a failed logout can be retried. If Valkey can't be written, the answer is 503 |
| Password change | Revokes all other refresh token families of the user; the current session is kept. Their access tokens are rejected at once: each family that got a token within the last access token lifetime is put in the Valkey revocation list as `revoked:sid:{sid}`, with a TTL of the lifetime plus the 30 s leeway. The keys are written after the commit. If Valkey still can't be written after retries, the answer is 503, but the new password and the family revocation stay committed, and those access tokens live until they expire (at most 15 minutes plus the leeway) |
| Public keys | JWKS served at `/api/v1/auth/.well-known/jwks.json` |
| JWT library | `github.com/golang-jwt/jwt/v5` v5.4.0 |
| Verification | EdDSA only. `iss`, `aud`, `exp`, `iat`, `sub`, `sid` and `jti` are required, with a 30 s leeway |

### Todo service

- Public REST on `:8082`
- Own database: `todo.db`
- Verifies JWTs locally with the mounted auth public key, and checks revocation in Valkey only
- Calls auth over gRPC for user lookups, with a 2 s deadline. A failed or timed-out call gets 503 `unavailable`. The service token is described in [grpc-auth.md](grpc-auth.md)
- Runs 3 background loops in the same process, which keeps one writer per SQLite file:
  - Outbox relay
  - Activity feed consumer
  - 30-day trash purge

### Go kit and gRPC

| Module | Version |
|---|---|
| `github.com/go-kit/kit` | v0.13.0 |
| `google.golang.org/grpc` | v1.86.0 |
| `otelgrpc` | v0.73.0 |
| `go.uber.org/goleak` (tests only) | v1.3.0 |

go-kit's last release is v0.13.0 (2023), with no release since; the risk is accepted. The spike of go-kit with grpc 1.86 stays in `test/spike/gokitgrpc` as a regression test.

### SQLite

- Driver: modernc
- One writer connection: WAL, `synchronous=NORMAL`, `_txlock=immediate`, `busy_timeout=5000` and `foreign_keys`
- A read-only pool with one connection per CPU (`GOMAXPROCS`), at least 4
- Goose migrations are embedded and run at startup

Both services open their database this way.

- **Durability:** with `synchronous=NORMAL`, SQLite syncs at checkpoints, not at each commit. A crash of the process loses nothing. A power loss or a crash of the operating system can lose the last commits, but doesn't corrupt the database. A lost commit may already have had effects outside it, such as a response to the client or an event that the relay published.
- **Write queue:** `sqlitex.WithTx` starts transactions in the order of their calls. `database/sql` alone picks a random waiter for a free connection, which under load lets a request wait until it times out. A write whose context ends while it waits fails as before. Single statements run on the writer without `WithTx`, such as the token insert at login, don't join this queue.
- **Background writes:** the relay and the activity consumer write one row per statement, outside the queue, and each has at most one write waiting. They therefore keep up under load, and delay a request by at most those statements.
- **Busy timeout:** within a service there is only one writer, so `busy_timeout` matters only when another process writes, such as `todo replay`.
- **Transactions:** write transactions begin immediately, so they never fail when they upgrade a read lock. They do no network work. A password change only collects the session IDs in its transaction, and revokes them in Valkey after the commit (see [Password change and Valkey](#6-resolved-open-questions)).

### Valkey

Valkey holds 2 things:

- The revocation list
- Token-bucket rate limits ([rate-limit.md](rate-limit.md))

**Future work:** a board read cache is not implemented in v1; the board reads go straight to SQLite. The idea was keys like `board:{project}:v{n}`, where `n` is bumped on every project write, with a 60 s TTL.

### Queue

| Item | Design |
|---|---|
| Queue | SQS FIFO `todo-events.fifo` |
| `MessageGroupId` | `project_id` |
| `MessageDeduplicationId` | `event_id` |
| Dead-letter queue | `todo-events-dlq.fifo`, with `maxReceiveCount` 5 |
| Client | AWS SDK for Go v2, wrapped by `internal/platform/sqsx`. The endpoint is required. It comes from `AWS_ENDPOINT_URL_SQS` and is set explicitly as `BaseEndpoint`, which overrides the other SDK endpoint sources |
| Client modules | `aws-sdk-go-v2` v1.51.2, `config` v1.34.3 and `service/sqs` v1.55.3 |

### Edge and observability

- Traefik routes as in the [requirements](../requirements/requirements-v1.md#routing-traefik)
- Swagger UI is embedded in each service: auth serves it at `/docs/auth/` and todo at `/docs/todo/`. `/docs` redirects to `/docs/todo/`
- Traces: services → OTLP gRPC → OTel Collector → Zipkin. The Collector handles traces only
- Metrics: each service serves `/metrics` with the OTel SDK Prometheus exporter, and Prometheus scrapes `auth:8081` and `todo:8082` directly
- HTTP metrics use the label `code` for the status code. The metrics are listed in [HTTP conventions](#http-conventions)
- Grafana has provisioned data sources (Prometheus and Zipkin) and a provisioned dashboard, in Compose and k3d, from the files in `deploy/compose/grafana`

| Module | Version |
|---|---|
| `go.opentelemetry.io/otel/sdk` | v1.48.0 |
| `otelhttp` (traces only) | v0.73.0 |
| `go.opentelemetry.io/otel/exporters/prometheus` | v0.70.0 |
| `github.com/prometheus/client_golang` | v1.25.0 |

## 2. Repo layout

The repo is one Go module.

| Path | Content |
|---|---|
| `cmd/auth`, `cmd/todo` | Service entry points |
| `internal/platform/` | Shared packages: `apperr`, `config`, `log`, `otel`, `httpx`, `health`, `cursor`, `ratelimit`, `sqlitex`, `valkeyx`, `authn` and `sqsx`. `httpx` covers request ID, recovery, timeouts and the access log |
| `internal/auth/` | `transport/http`, `transport/grpc`, `endpoint`, `service`, `store` and `store/migrations` |
| `internal/todo/` | `transport/http`, `endpoint`, `service`, `store`, `store/migrations`, `events`, `relay`, `consumer` and `purge`. `events` writes the outbox, `relay` publishes it and `consumer` builds the activity feed |
| `internal/gen/` | Generated code: oapi-codegen models and buf output. The generated proto code is committed, and the CI `proto` job checks it for drift |
| `api/openapi/` | `auth.yaml` and `todo.yaml` |
| `api/proto/auth/v1/` | `auth.proto` |
| `buf.yaml` | buf configuration |
| `docs/design/` | `phase2-design.md`, `grpc-auth.md`, `schema/auth.dbml`, `schema/todo.dbml`, `rate-limit.md` and `events.md` |
| `docs/stories/` | User stories |
| `test/e2e` | godog tests |
| `load/` | k6 scripts |
| `test/spike` | Spikes. `gokitgrpc` is kept as a regression test |
| `deploy/compose` | Docker Compose |
| `deploy/k8s/base`, `deploy/k8s/overlays/k3d` | Kubernetes manifests (kustomize) and the k3d overlay |
| `web/` | Frontend |
| `.specify/` | Spec Kit |
| `.github/workflows/` | CI |
| `Taskfile.yml` | Task runner |

## 3. Data model

All IDs are UUIDv7 stored as text. All times are UTC in RFC 3339 format. The DBML and migrations are written in S1-4.

### auth.db

| Table | Columns | Constraints |
|---|---|---|
| `users` | `id`, `email`, `username`, `password_hash`, `display_name`, `created_at`, `updated_at` | `email` and `username` are unique, case-insensitive (`nocase`) |
| `refresh_tokens` | `id`, `user_id`, `family_id`, `token_hash`, `expires_at`, `revoked_at`, `replaced_by`, `created_at` | `token_hash` is unique |

### todo.db

| Table | Columns | Constraints and notes |
|---|---|---|
| `projects` | `id`, `owner_id`, `name`, `description`, `created_at`, `updated_at`, `deleted_at`, `deleted_by` | |
| `project_members` | `project_id`, `user_id`, `role` (`owner` or `collaborator`), `joined_at` | Primary key (`project_id`, `user_id`). A project has exactly one `owner` row, enforced by a partial unique index. "Shared" is derived from the existence of a collaborator row |
| `invitations` | `id`, `project_id`, `inviter_id`, `invitee_id`, `status` (`pending`, `accepted`, `declined`, `cancelled` or `expired`), `expires_at`, `created_at`, `responded_at` | Partial unique index on (`project_id`, `invitee_id`) `WHERE status='pending'` |
| `todos` | `id`, `project_id`, `title`, `description`, `status`, `priority`, `due_date` (nullable), `assignee_id` (nullable), `creator_id`, `position`, `version`, `created_at`, `updated_at`, `deleted_at`, `deleted_by`, `trashed_with_project` | |
| `subtasks` | `id`, `todo_id`, `title`, `done`, `position`, `created_at`, `updated_at` | |
| `outbox` | `seq`, `event_id`, `project_id`, `type`, `payload` (JSON), `traceparent`, `created_at`, `sent_at`, `parked_at`, `park_reason` | `seq` is autoincrement. `event_id` is unique |
| `activity` | `event_id`, `project_id`, `seq`, `type`, `actor_id`, `data` (JSON), `occurred_at` | Primary key `event_id`. Index on (`project_id`, `seq` desc) |

### Text fields

- Project names, todo titles, subtask titles and `display_name` are trimmed first. The non-space character rule and the length limits apply to the trimmed value, which is what gets stored
- If `display_name` is omitted at register, it's set to the username

### Ordering and concurrency

- Positions are integers with a gap of 1,024
- A move takes `before_id` or `after_id`. If there's no gap left, the column is renumbered in the same transaction
- A todo restored from the trash goes to the end of its status column
- Optimistic concurrency uses `todos.version`. A stale version gets 409 `conflict`

## 4. API outline

All paths are under `/api/v1`, except the health and metrics endpoints of each service. The full contracts are written in S1-2 (auth and proto) and S1-3 (todo).

| Area | Endpoints |
|---|---|
| Auth | `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `GET /auth/me`, `PATCH /auth/me`, `POST /auth/me/password`, `GET /auth/.well-known/jwks.json` |
| Projects | `GET /projects`, `POST /projects`, `GET /projects/{id}`, `PATCH /projects/{id}`, `DELETE /projects/{id}` |
| Members | `GET /projects/{id}/members`, `DELETE /projects/{id}/members/{uid}`, `POST /projects/{id}/leave` |
| Invitations | `GET /projects/{id}/invitations`, `POST /projects/{id}/invitations`, `DELETE /projects/{id}/invitations/{iid}`, `GET /invitations` (inbox), `POST /invitations/{iid}/accept`, `POST /invitations/{iid}/decline` |
| Todos | `GET /projects/{id}/todos`, `POST /projects/{id}/todos`, `GET /todos/{tid}`, `PATCH /todos/{tid}`, `DELETE /todos/{tid}`, `POST /todos/{tid}/move` |
| Subtasks | `GET /todos/{tid}/subtasks`, `POST /todos/{tid}/subtasks`, `PATCH /subtasks/{sid}`, `DELETE /subtasks/{sid}`, `POST /subtasks/{sid}/move` |
| Trash | `GET /projects/{id}/trash`, `POST /trash/todos/{tid}/restore`, `DELETE /trash/todos/{tid}`, `GET /trash/projects`, `POST /trash/projects/{id}/restore`, `DELETE /trash/projects/{id}` |
| Activity | `GET /projects/{id}/activity?cursor=` |
| Both services | `/healthz`, `/readyz`, `/metrics` |

The todo list takes these query parameters: `status`, `assignee`, `priority`, `overdue`, `q`, `sort`, `cursor` and `limit`.

## 5. Cross-cutting concerns

### Errors

All errors use one JSON shape:

```json
{"error":{"code":"","message":"","request_id":"","details":[{"field":"","issue":""}]}}
```

`details` is always an array: it's `[]` when empty, never `null`.

| Code | Status | Notes |
|---|---|---|
| `validation_failed` | 400 | |
| `unauthenticated` | 401 | |
| `forbidden` | 403 | Members who lack the role |
| `not_found` | 404 | Also returned to non-members |
| `method_not_allowed` | 405 | A known path without that method. The response has an `Allow` header |
| `conflict` | 409 | |
| `payload_too_large` | 413 | The request body is over the limit in [Configuration](#configuration) |
| `invalid_cursor` | 400 | |
| `rate_limited` | 429 | |
| `unavailable` | 503 | Also returned when the deadline of a request expires |
| `internal` | 500 | |

### HTTP conventions

| Item | Rule |
|---|---|
| Router | The standard library `ServeMux`. The metric `route` label is `r.Pattern` |
| Request ID | Header `X-Request-ID`. An inbound value is kept if it matches `^[A-Za-z0-9._-]{1,64}$`, and replaced by a UUIDv7 otherwise. The response echoes it |
| Client IP | `RemoteAddr`, unless it is in a `TRUSTED_PROXIES` CIDR. Then the rightmost `X-Forwarded-For` address that isn't trusted, or `RemoteAddr` if there is none or an entry read isn't an IP address |
| Timeouts | Read header 5 s, read 10 s, write 30 s, idle 60 s and handler deadline 10 s. An expired deadline is 503 `unavailable` |
| Client gone | If the client goes away, nothing is sent. The access log and `http_requests_total` record 499, which isn't part of the API |

Metrics:

| Metric | Labels |
|---|---|
| `http_requests_total` | `method`, `route`, `code` |
| `http_request_duration_seconds` | `method`, `route` |
| `ratelimit_fail_open_total` | `limiter` |
| `authn_revocation_errors_total` | None |
| `outbox_unsent` (gauge) | None |
| `outbox_lag_seconds` (gauge): age of the oldest unsent event, or 0 | None |
| `outbox_send_errors_total` | None |
| `outbox_parked_total` | None |
| `outbox_parked` (gauge) | None |
| `events_consumed_total`, duplicates included | None |
| `events_consume_failures_total` | None |
| `sqs_dlq_messages` (gauge) | None |

The last seven are of the todo service only. The gauges are read when `/metrics` is scraped, and a gauge is absent if its source (SQLite or SQS) can't be read.

Readiness: `/readyz` checks SQLite and Valkey, with 1 s for each. If a check fails, it returns 503 `unavailable` with the failed names in `details`. It doesn't check the auth gRPC server, nor SQS: while SQS is down, writes still succeed and their events wait in the outbox, so only the activity feed lags. `outbox_lag_seconds` shows that. The services start while Valkey is down ([#59](https://github.com/Ganesh-Chavhan96/todo-golang/issues/59)): the client connects on a later command, `/readyz` returns 503 until Valkey answers, and the [fail policy](#fail-policy) applies.

Logs redact attributes for passwords, tokens, secrets, `Authorization` headers, cookies and keys. The config types also log and print without their secrets (`String`, `GoString`, `LogValue`, and `json:"-"` on secret fields).

Logs mask client IP addresses ([#77](https://github.com/Ganesh-Chavhan96/todo-golang/issues/77)): IPv4 to /24 and IPv6 to /48. The `client.address` and `network.peer.address` attributes of traces are masked the same way ([#78](https://github.com/Ganesh-Chavhan96/todo-golang/issues/78)), and `client.address` follows the Client IP rule above, so a client can't spoof it. Outside logs and traces, the full address is kept only in the short-lived per-IP rate-limit keys (login, register, refresh) in Valkey. The error log of the HTTP server drops addresses.

The REST APIs are public endpoints, so they don't trust a client's trace context: each request starts a new trace, with a span link to an inbound `traceparent`, and inbound `tracestate` and `baggage` are dropped. A client therefore can't pick trace IDs or the sampling decision, or pass baggage downstream.

### Cursor

- Format: `base64url(JSON{v,sort,fh,keys}) "." base64url(HMAC-SHA256)`, checked with `hmac.Equal`
- `v` is the key version, for rotation
- `fh` is a SHA-256 of the canonical filter and sort. A mismatch is rejected
- Default page size is 25 and the maximum is 100
- Due date sort uses (`due_date IS NULL`, `due_date`, `id`), so nulls go last

### Rate limits

Rate limits use a token-bucket Lua script in Valkey. Limits are set with the `RL_*` variables in [Configuration](#configuration). Details are in [rate-limit.md](rate-limit.md).

- A limited request gets 429 with `Retry-After`, which is at least 1 second (rounded up)
- `RateLimit-*` headers are sent on every response the limiter evaluated, including errors. `RateLimit-Limit` is at least 1
- For login, the headers report the bucket with the fewest remaining tokens
- The per-user API limiter runs after authentication, so a 401 from authentication has no `RateLimit-*` headers. A 401 from login has them

| Limit | Key | Value |
|---|---|---|
| Login per account | `rl:login:acct:{user_id}`, or `rl:login:acct:{sha256hex(lowercase(identifier))}` | 5 per minute |
| Login per IP | `rl:login:ip:{ip}` | 20 per minute |
| Register per IP | `rl:register:ip:{ip}` | 10 per minute |
| Refresh per IP | `rl:refresh:ip:{ip}` | 60 per minute |
| API per user | `rl:api:user:{uid}` | 20 per second, burst 40 |

The per-account key uses `{user_id}` when the identifier resolves to a user, and the hash otherwise. An account then has one bucket whether the email or the username is used, and the per-account key holds no email or username.

### Fail policy

What happens when Valkey can't be used:

| Feature | Policy |
|---|---|
| Revocation checks | Fail closed (503) |
| Revocation writes on logout and password change | Fail closed (503) |
| Revocation write on refresh token reuse | Fail open: still 401, with an error log. The family stays revoked in `auth.db` |
| Rate limits | Fail open, with a warning log and a metric |
| Board cache (future work, not in v1) | Bypassed |

When SQS can't be used, the API stays up as well. The relay retries each project with a backoff of 1 s doubling to 1 min, and the consumer backs off from 1 s to 30 s.

### Configuration

Services are configured through environment variables. The standard `OTEL_*` SDK variables also apply.

| Variable | Service | Default | Meaning |
|---|---|---|---|
| `ENV` | Both | `prod` | `dev` enables gRPC server reflection, which still needs the service token |
| `HTTP_ADDR` | Both | auth `:8081`, todo `:8082` | REST listen address |
| `GRPC_ADDR` | auth | `:9091` | gRPC listen address |
| `DB_PATH` | Both | auth `/data/auth.db`, todo `/data/todo.db` | SQLite database file |
| `VALKEY_ADDR` | Both | `valkey:6379` | Valkey address. The server doesn't have to be up at startup |
| `TRUSTED_PROXIES` | Both | Empty | Comma-separated CIDR list of proxies whose `X-Forwarded-For` is trusted |
| `LOG_LEVEL` | Both | `info` | Log level |
| `LOG_FORMAT` | Both | `json` | `json` or `text` |
| `SHUTDOWN_TIMEOUT` | Both | `15s` | Time limit for graceful shutdown |
| `CURSOR_HMAC_KEYS` | todo | None (required) | `v1:<base64>,v0:<base64>`. The current key is first, and older keys only verify |
| `ACCESS_TOKEN_TTL` | auth | `15m` | Lifetime of an access token. At least 1 s, and less than `REFRESH_TOKEN_TTL` |
| `REFRESH_TOKEN_TTL` | auth | `168h` | Lifetime of a refresh token. At least 1 s |
| `JWT_PRIVATE_KEY_FILE` | auth | None (required) | Ed25519 private key, PKCS#8 PEM |
| `JWT_PUBLIC_KEY_FILE` | todo | None (required) | Ed25519 public key, PKIX PEM |
| `AUTH_GRPC_ADDR` | todo | `auth:9091` | Address of the auth gRPC server |
| `INTERNAL_GRPC_TOKEN` | Both | None (required) | Service token, at least 43 characters; see [grpc-auth.md](grpc-auth.md) |
| `INTERNAL_GRPC_TOKEN_PREVIOUS` | Both | None | The token being rotated out |
| `SQS_QUEUE_URL` | todo | None (required) | URL of the events queue |
| `AWS_ENDPOINT_URL_SQS` | todo | None (required) | SQS endpoint |
| `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | todo | None | Read by the AWS SDK. It needs them to sign requests, also to ElasticMQ, which accepts any value |
| `SQS_DLQ_URL` | todo | The queue URL with `-dlq` before `.fifo` | Dead-letter queue, read for `sqs_dlq_messages` |
| `OUTBOX_POLL_INTERVAL` | todo | `1s` | Time between two polls of the outbox |
| `TRASH_PURGE_INTERVAL` | todo | `1h` | Time between two purges of trash older than 30 days |
| `RL_LOGIN_ACCT_PER_MIN` | auth | 5 | Login attempts per minute per account |
| `RL_LOGIN_IP_PER_MIN` | auth | 20 | Login attempts per minute per IP address |
| `RL_REGISTER_IP_PER_MIN` | auth | 10 | Registrations per minute per IP address |
| `RL_REFRESH_IP_PER_MIN` | auth | 60 | Token refreshes per minute per IP address |
| `RL_API_USER_RPS` | Both | 20 | API requests per second per user |
| `RL_API_USER_BURST` | Both | 40 | API burst per user |

Request bodies are limited to 64 KiB. A larger body gets 413 `payload_too_large`.

### Events

Envelope:

```text
{event_id, type, version:1, project_id, actor_id, occurred_at, seq, data}
```

Types:

| Area | Types |
|---|---|
| Projects | `ProjectCreated`, `ProjectUpdated`, `ProjectTrashed`, `ProjectRestored` |
| Members and invitations | `MemberInvited`, `InviteAccepted`, `InviteDeclined`, `InviteCancelled`, `MemberRemoved`, `MemberLeft` |
| Todos | `TodoCreated`, `TodoUpdated`, `TodoMoved`, `TodoAssigned`, `TodoTrashed`, `TodoRestored`, `TodoPurged` |
| Subtasks | `SubtaskAdded`, `SubtaskUpdated`, `SubtaskToggled`, `SubtaskMoved`, `SubtaskDeleted` |

Delivery runs outbox → relay → SQS FIFO → consumer → activity feed:

- **Transactional outbox**: the change and its outbox row go in one transaction
- **Relay**: publishes in `seq` order, outside write transactions. A failed send blocks later events for that project only. An event that the queue can never accept is parked instead, so it blocks nothing ([Delivery](events.md#delivery))
- **Escaping**: the relay escapes U+FFFE and U+FFFF in the message body as `\ufffe` and `\uffff`, because SQS rejects them and they decode to the same value
- **Readiness**: SQS isn't in `/readyz`, so writes go on while it is down
- **Consumer**: runs `INSERT ... ON CONFLICT(event_id) DO NOTHING`, then deletes the message. The feed is ordered by `seq`
- **Tracing**: trace context goes in SQS message attributes through a custom `TextMapCarrier`, because otelaws only injects HTTP headers. The full output of the propagator (`traceparent`, `tracestate` and `baggage`) is sent, and it counts toward the limit of 10 message attributes in ElasticMQ. The relay continues the trace of the stored `traceparent` (only an inbound `traceparent` at the public REST API is linked rather than continued). The outbox row stores only `traceparent`, so `tracestate` and `baggage` are dropped across the relay, which is accepted
- **Retention and replay**: sent outbox rows are deleted 7 days after they were created, and unsent and parked rows are kept. `task events:replay` re-publishes the sent and parked rows, and consumer deduplication makes duplicates safe. See [Replay](events.md#replay)
- **Poison messages**: they go to the dead-letter queue, which can leave a gap in the order. That's accepted

## 6. Resolved open questions

| Question | Decision |
|---|---|
| Password hashing | argon2id (64 MiB, t=3, p=2) |
| Fail-open/closed policy | See [Fail policy](#fail-policy) |
| Task runner | Taskfile (go-task v3) |
| Can collaborators view the trash? | Yes, but they can't restore or permanently delete |
| What does a password change revoke? | See [Auth service](#auth-service) |
| How do load tests get past the rate limits? | They raise them through env: `RL_LOGIN_ACCT_PER_MIN`, `RL_LOGIN_IP_PER_MIN`, `RL_REGISTER_IP_PER_MIN`, `RL_REFRESH_IP_PER_MIN`, `RL_API_USER_RPS` and `RL_API_USER_BURST` |
| What happens to the todos of a removed or departed member? | Their todos in that project, including trashed ones, are unassigned, with one `TodoAssigned` each, and the version is bumped |
| What happens to pending invitations when a project is trashed? | They're cancelled, with one `InviteCancelled` each. Restoring the project doesn't revive them |
| What bumps a todo's version? | A move does; neighbor renumbering and subtask changes don't. A move takes no version, and `PATCH` can't change the status |
| Who can list members and project invitations? | Collaborators can list members. Only the owner can list project invitations (collaborators get 403) |
| What is `due_date`? | A nullable UTC RFC 3339 date-time. A todo is overdue when `due_date` has passed and its status isn't `done` |
| Go module path | `github.com/Ganesh-Chavhan96/todo-golang` |
| Do developer-facing stories need Gherkin? | No, they may be checked by scripts and lint instead (constitution 2.0.0) |
| Where does a todo restored from the trash go? | To the end of its status column, at position column maximum + 1,024 |
| Does gRPC server reflection need the service token? | Yes. Reflection is on only with `ENV=dev`, and it also requires the `INTERNAL_GRPC_TOKEN` bearer token, with no bypass |
| Are name fields validated before or after trimming? | After. Project names, todo titles, subtask titles and `display_name` are trimmed first, the non-space rule and minimum and maximum lengths are checked on the trimmed value, and that value is stored |
| What does the todo API return when its gRPC call to auth fails? | 503 `unavailable`, including when the call exceeds the 2 s deadline |

**Password change and Valkey.** The `revoked:sid:{sid}` keys are written after the SQLite transaction commits, never inside it, because the single writer would make every other auth write wait on the network. The write is tried up to 3 times. If it still fails, the answer is 503 and an error is logged, but the new password and the revocation of the other refresh token families stay committed. The access tokens of those sessions then live until they expire, at most 15 minutes plus the 30 s leeway. The old password no longer works, so a retry must send the new password as the current one.

## 7. Queue emulator

Decided by the user: **ElasticMQ everywhere**, in Docker Compose, CI and k3d. In k3d it runs as a plain Deployment plus a Service.

- No LocalStack, no account and no auth token
- Queues are defined in the ElasticMQ config
- Message persistence is off:
  - The outbox keeps rows for 7 days, and `task events:replay` (S6-1) re-publishes them
  - H2 persistence has reported issues in ElasticMQ 1.7.1:
    - [#1305](https://github.com/softwaremill/elasticmq/issues/1305) (open): messages moved to the dead-letter queue come back after a restart
    - [#1270](https://github.com/softwaremill/elasticmq/issues/1270): `ConcurrentModificationException` in SQL persistence
    - [#1282](https://github.com/softwaremill/elasticmq/pull/1282): a fix for message loss when the process is killed, merged after 1.7.1 and not in any release we use
  - Persisted queues would hide edits to the queue config
- `node-address.host` is `*`, so queue URLs take the host and port of the request and work both from the host machine and from containers ([#71](https://github.com/Ganesh-Chavhan96/todo-golang/issues/71))
- The integration tests of `sqsx` cover FIFO, deduplication, the dead-letter queue, trace propagation and the JSON protocol of the SDK on queues that each test creates and deletes. On the configured queues, they check the URL format and the redrive policy without consuming messages
- Docker Compose and CI load the queues from `deploy/compose/elasticmq.conf`
- Docker Compose has the infrastructure and, from S3, the `auth` service. S4 adds `todo` with its Dockerfile, and S7 adds the frontend. See the [Compose README](../../deploy/compose/README.md)

## 8. Work items

| ID | Work item |
|---|---|
| S0-1 | Repo, labels, milestones and backlog issues (done) |
| S0-2 | Spec Kit 1.5.1 and constitution |
| S0-3 | CI, golangci-lint and go-task |
| S0-4 | Design and requirements docs |
| S1-1 | Stories, acceptance criteria and Gherkin |
| S1-2 | `auth.yaml`, proto and buf |
| S1-3 | `todo.yaml` |
| S1-4 | DBML and migrations |
| S2-1 | `go.mod` and platform `apperr`, `config`, `log`, `sqlitex` and `valkeyx` |
| S2-2 | `cursor` and `ratelimit` |
| S2-3 | `otel`, `httpx`, `health` and `authn` |
| S2-4 | Docker Compose and Taskfile |
| S2-5 | go-kit with grpc 1.86 spike, `sqsx` and the SQS smoke test against ElasticMQ |
| S3-1 | Auth store |
| S3-2 | Auth service layer |
| S3-3 | Auth REST, gRPC and Swagger UI |
| S4-1 | Todo store and access rules |
| S4-2 | Projects and members |
| S4-3 | Invitations |
| S5-1 | Todos, move and filters |
| S5-2 | Subtasks |
| S5-3 | Trash and purge |
| S5-4 | Board cache (future work, not implemented in v1) |
| S6-1 | Outbox and relay |
| S6-2 | Consumer, feed API and dead-letter queue |
| S6-3 | Hardening |
| S7 | Frontend |
| S8 | E2e and concurrency |
| S9 | k3d |
| S10 | Load test and report |
| S11 | Design note, README and demo |

Order:

- The S1 items run in parallel
- S2-1 goes first. S2-2, S2-3 and S2-4 then run in parallel, followed by S2-5

Go tests are split by build tag:

| Build tag | Tests |
|---|---|
| None | Unit tests |
| `integration` | Tests that need Valkey or ElasticMQ. CI runs Valkey as a service container and ElasticMQ in a `docker run` step |
| `e2e` | godog black-box tests, run only from S8 |

Each stage has an acceptance check from the approved plan, for example: lint passes, migrations apply, Gherkin passes, cursor tests show no duplicate or skipped records, and the load test runs at least 1,000,000 requests.

## 9. Stage S3 decisions

| ID | Decision |
|---|---|
| D1 | A revocation lasts for the remaining life of the token plus the 30 s leeway, and at least 1 s |
| D2 | A known path without the method gets 405 `method_not_allowed`, with an `Allow` header |
| D3 | An expired deadline gets 503 `unavailable`. A client that went away is recorded as 499 |
| D4 | `ACCESS_TOKEN_TTL` defaults to 15m and `REFRESH_TOKEN_TTL` to 168h. Both are at least 1 s, and the access TTL is the shorter one |
| D5 | Emails are stored and looked up in lowercase |
| D6 | The number of argon2id hashes that run at once is bounded by `GOMAXPROCS` |
| D7 | The services start while Valkey is down ([#59](https://github.com/Ganesh-Chavhan96/todo-golang/issues/59)) |
| D8 | `JWT_PRIVATE_KEY_FILE`, `JWT_PUBLIC_KEY_FILE` and `SQS_QUEUE_URL` are required |
| D9 | The development key files are 0644 in a 0700 directory, and containers mount them one by one |
| D10 | Logout revokes the refresh token family of the session and the access token. It needs Valkey, and gets 503 without it |
| D11 | Reusing a rotated refresh token revokes its whole family and gets 401 |
| D12 | The REST models are generated from the OpenAPI specs with oapi-codegen (models only) |
| D13 | The login rate limit is applied in the service, which knows the account |
| D14 | Swagger UI 5.36.0 is embedded in the binary |
| D15 | Images are distroless, and the service binary has a `healthcheck` subcommand, since there is no shell |
