# End-to-end tests

A black-box [godog](https://github.com/cucumber/godog) suite. It sends HTTP requests to the running Compose stack through Traefik and uses no product package. The scenarios are in [features](features), and [docs/stories](../../docs/stories/README.md) describes them.

## Run

```sh
task secrets   # once
task up
task test:e2e
```

`task test:e2e` first recreates `auth` and `todo` with [compose.e2e.yaml](compose.e2e.yaml). The next `task up` restores the normal settings.

| Setting | Why |
|---|---|
| `RL_LOGIN_IP_PER_MIN=10000` | Every request comes from one address. The limits per account and per user keep their defaults, so those scenarios test the real values |
| Ports `127.0.0.1:18081` and `18082` | `/healthz`, `/readyz` and `/metrics` aren't routed through Traefik |

| Variable | Default |
|---|---|
| `E2E_BASE_URL` | `http://127.0.0.1:8080` |
| `E2E_AUTH_OPS_URL` | `http://127.0.0.1:18081` |
| `E2E_TODO_OPS_URL` | `http://127.0.0.1:18082` |
| `E2E_TAGS` | `~@service-level && ~@s6` |
| `E2E_FORMAT` | `progress` (`pretty` names every step) |

The files have the `e2e` build tag, so `go test ./...` skips them.

## Isolation

Each scenario registers its own users. The suite adds a random suffix to every username and email of a feature file, so scenarios run in parallel and again against the same data. A request that is rate limited during setup waits for `Retry-After` and is sent again. The rate limit scenarios never retry.

## Coverage

An unfiltered run fails if an operation of [the OpenAPI files](../../api/openapi) got no successful response. The activity feed is excluded until the events stage is merged.

## Scenarios not run here

`@s6` scenarios wait for the events stage: US-25 and the activity row of AC-10.1.

`@service-level` scenarios need to move time, to stop Valkey or to use the normal limit per address. These tests cover them:

| Criterion | Behaviour | Covered by |
|---|---|---|
| AC-02.4 | Access token expires after 15 minutes | `TestSignedTokenExpiry` in `internal/platform/authn`; `TestLogin` in `internal/auth/service` (lifetime of 900 seconds) |
| AC-03.4 | Refresh token expires after 7 days | `TestRotateRefreshTokenInvalid` in `internal/auth/store`; `TestLogin` in `internal/auth/service` (lifetime of 7 days) |
| AC-11.6 | Invite again after an invitation expired | `TestReinviteAfterExpiry` in `internal/todo/store` |
| AC-13.3 | No accepting after 7 days | `TestInvitations` in `internal/todo/store` |
| AC-24.1, AC-24.2 | Purge after 30 days | `TestRunOnceRetention` and `TestRunOnceTodoOfTrashedProject` in `internal/todo/purge`; `TestPurgeTodo` and `TestPurgeProject` in `internal/todo/store` |
| AC-26.2 | 21st login from one address is limited | `TestLoginRateLimitKeysAndResult` and `TestLoginFailures` in `internal/auth/service`; `TestBurstThenDeny` in `internal/platform/ratelimit` (integration) |
| AC-27.1 | Revocation checks fail closed | `TestValkeyDown` in `internal/platform/authn`; `TestServiceWithValkeyDown` in `cmd/auth` and `cmd/todo` (integration) |
| AC-27.2 | Rate limits fail open | `TestServiceWithValkeyDown` in `cmd/auth`; `TestFailOpen` in `internal/platform/ratelimit` (integration) |

There is no end-to-end scenario for an SQS outage yet; it comes with the events stage.
