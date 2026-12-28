# Rate limits

How `auth` and `todo` limit requests. The code is in `internal/platform/ratelimit`.

## Limits

| Limit | Applies to | Key | Default | Setting |
|---|---|---|---|---|
| Register per IP address | `POST /api/v1/auth/register` | `rl:register:ip:{ip}` | 10 per minute | `RL_REGISTER_IP_PER_MIN` |
| Refresh per IP address | `POST /api/v1/auth/refresh` | `rl:refresh:ip:{ip}` | 60 per minute | `RL_REFRESH_IP_PER_MIN` |
| Login per IP address | `POST /api/v1/auth/login` | `rl:login:ip:{ip}` | 20 per minute | `RL_LOGIN_IP_PER_MIN` |
| Login per account | `POST /api/v1/auth/login` | `rl:login:acct:{user_id}` or `rl:login:acct:{sha256}` | 5 per minute | `RL_LOGIN_ACCT_PER_MIN` |
| API per user | Every authenticated route of both services | `rl:api:user:{uid}` | 20 per second, burst 40 | `RL_API_USER_RPS`, `RL_API_USER_BURST` |

Both services use the same Valkey and the same per-user key, so a user has one API bucket for `auth` and `todo` together. Set the two variables alike on both.

## Algorithm

A token bucket in a Lua script, so that one request is evaluated atomically.

- The bucket holds up to `burst` tokens (the rate, if no burst is set) and refills continuously at `rate` per period
- A request takes one token. A denied request takes nothing
- The clock is Valkey's (`TIME`), so the service instances don't need synchronized clocks
- A bucket is a hash (`tokens`, `ts`) that expires 1 s after it would be full again

## Where the limits run

- **Register and refresh**: an HTTP middleware that runs before the body is read, so invalid requests count too
- **Login**: in the service, which knows the account. It takes from the IP bucket first. If that is empty, the account bucket isn't touched, so one address can't lock an account out once it is limited. The account key is the user ID if the identifier matches a user, and the SHA-256 of the lowercased identifier otherwise. It holds no email or username
- **Per user**: after authentication (`ratelimit.PerUser`). A request that fails authentication isn't counted

## Client IP address

The per-IP keys hold the **full** address, in Valkey only and only until the bucket expires. Logs mask it to /24 (IPv4) or /48 (IPv6), including the bucket name in the fail-open warning ([#77](https://github.com/Ganesh-Chavhan96/todo-golang/issues/77)). The address follows the client IP rule of the [design](phase2-design.md#http-conventions): `X-Forwarded-For` counts only from a `TRUSTED_PROXIES` address.

IPv6 is limited **per address**, not per /64. A client that controls a /64 can therefore rotate addresses to get past the per-IP limits. The login limit per account still applies. Limiting per /64 is a possible later change.

Behind Docker Compose and k3d, requests from the host can share one address, and so one bucket.

## Fail open

If a bucket can't be evaluated (Valkey is down or slow, or the rule is invalid), the request is allowed:

- Each evaluation has its own deadline of 500 ms, so a stalled Valkey doesn't use up the request deadline. A login checks two buckets and can wait twice as long
- A warning `rate limiter failed open` is logged with `limiter`, `bucket` (address masked) and `error`. The attribute is `bucket` because the log redaction hides attributes named `key`
- `ratelimit_fail_open_total{limiter}` is counted, with `limiter` one of `api`, `login`, `register` or `refresh`
- A request whose client went away isn't counted
- No `RateLimit-*` headers are sent

Revocation checks, unlike rate limits, fail closed (see the [fail policy](phase2-design.md#fail-policy)).

## Responses

Every response that the limiter evaluated, including errors, has:

| Header | Meaning |
|---|---|
| `RateLimit-Limit` | The burst, at least 1 |
| `RateLimit-Remaining` | Whole tokens left |
| `RateLimit-Reset` | Seconds until the bucket is full, rounded up |

A request over a limit gets 429 with `Retry-After` (seconds until the next token, rounded up, at least 1) and the usual error body with the code `rate_limited`. For a login, the headers describe the bucket with the fewest remaining tokens, or the one that denied the request.
