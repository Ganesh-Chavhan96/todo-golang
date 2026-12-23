# Research: Auth service contracts

## Internal gRPC authentication

- **Decision**: a static shared service token in gRPC metadata. See [grpc-auth.md](../../docs/design/grpc-auth.md).
- **Rationale and alternatives**: recorded there.

## Paths and servers

- **Decision**: full paths (`/api/v1/...`) with a relative server URL.
- **Rationale**: `/healthz`, `/readyz` and `/metrics` are unversioned, so one base path can't cover both.
- **Alternatives**: a `/api/v1` server with path-level overrides.

## Wrong current password

- **Decision**: 400 `validation_failed` on `current_password`.
- **Rationale**: 401 tells a client that its access token is bad and triggers a refresh.

## Proto validation

- **Decision**: rules are written in comments and enforced by the service layer.
- **Alternatives**: protovalidate, which adds a dependency the project doesn't need.

## Code generation

- **Decision**: buf runs pinned plugins through `go run`, writing to `internal/gen`.
- **Rationale**: it works without `go.mod` entries or globally installed plugins.
- **Alternatives**: remote plugins (need the registry) or local binaries (unpinned).
