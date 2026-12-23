# Internal gRPC authentication

Decided in S1-2 for issue #21. It adds to the [Phase 2 design](phase2-design.md), section 1.

## Decision

The todo service sends a static shared service token with every `auth.v1.UserService` call. The auth service checks it in a server interceptor.

| Item | Rule |
|---|---|
| Metadata | `authorization: Bearer <token>` |
| Token | At least 32 random bytes, base64url encoded |
| Configuration | `INTERNAL_GRPC_TOKEN` in both services: from a gitignored env file in Docker Compose and a Secret in k3d |
| Startup | Both services refuse to start if the token is missing or shorter than 43 characters. Auth also refuses to start if `INTERNAL_GRPC_TOKEN_PREVIOUS` is non-empty and shorter than 43 characters. An empty value is treated as unset: it's ignored and never matches |
| Check | Constant-time comparison |
| Failure | gRPC `UNAUTHENTICATED` |
| Caller behavior | The todo service treats that failure as its own misconfiguration: it logs it and returns 503 `unavailable`, never 401, to the user |
| Exempt | `grpc.health.v1.Health`, if it's served |
| Deadline | Every client call uses a 2 s deadline (context timeout) |
| Call failure | If a call fails or exceeds the deadline, the todo API returns 503 `unavailable` to the user |
| Server reflection | Enabled only when `ENV=dev`, and needs the `INTERNAL_GRPC_TOKEN` bearer token. It goes through the same interceptor, with no bypass. Reflection is a streaming RPC, so the check applies to streams as well as unary calls |
| Logging | The metadata value is never logged or added to traces |
| Rotation | Auth also accepts `INTERNAL_GRPC_TOKEN_PREVIOUS`. A non-empty value shorter than 43 characters stops auth from starting. An empty value is treated as unset: it's ignored and never matches. See [Token rotation](#token-rotation) |
| Exposure | Port `:9091` is never routed by Traefik or published outside the Compose network or cluster |

## Token rotation

1. Set auth `INTERNAL_GRPC_TOKEN` to the new token and `INTERNAL_GRPC_TOKEN_PREVIOUS` to the old one, then roll auth.
2. Set todo `INTERNAL_GRPC_TOKEN` to the new token, then roll todo.
3. Remove `INTERNAL_GRPC_TOKEN_PREVIOUS`, then roll auth.

## Transport

Traffic is plaintext inside the Compose network or k3d cluster. Anyone who can read that traffic can capture the token, which is accepted for a local portfolio deployment. A deployment on a shared or untrusted network would need TLS.

## Alternatives

| Option | Why not |
|---|---|
| mTLS | Stronger, but needs a certificate authority, issuing and rotation in Compose, CI and k3d |
| Signed service JWT | Adds expiry and caller identity, which one caller doesn't need |
| Network policy only | Doesn't authenticate the caller, and doesn't apply to Docker Compose |
