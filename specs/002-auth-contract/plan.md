# Implementation plan: Auth service contracts

**Branch**: `s1-2-auth-contract` | **Date**: 2026-12-23 | **Spec**: [spec.md](./spec.md)

## Summary

Write the auth service contracts by hand: an OpenAPI 3.0.3 document for REST, a proto3 file for `auth.v1.UserService`, the buf configuration and a short note on internal gRPC authentication. No Go code. See [research.md](./research.md) for the decisions.

## Technical context

**Language/version**: OpenAPI 3.0.3 and proto3

**Primary dependencies**: buf 1.76, protoc-gen-go 1.36.12, protoc-gen-go-grpc 1.6.2, Redocly CLI 2.98

**Storage**: N/A (contracts only)

**Testing**: `redocly lint`, `buf lint`, `buf build` and, later, `buf breaking` in CI

**Target platform**: auth service, REST on `:8081` and gRPC on `:9091`

**Project type**: web service contracts

**Performance goals and scale**: N/A beyond the limits in design section 5

**Constraints**: no `go.mod` yet. The module path is assumed to be `github.com/Ganesh-Chavhan96/todo-golang`

## Constitution check

| Principle | Result |
|---|---|
| 1. Spec first | Pass: contracts come before code, and `api/` is the source of truth |
| 2. Layering and layout | Pass: files follow design section 2 |
| 3. Error contract | Pass: one error schema with documented codes |
| 4. Cursor pagination | N/A: auth has no lists. `BatchGetUsers` is bounded at 100 |
| 5. Testing | Pass: contract checks now. Gherkin is S1-1, and code tests come with the code |
| 6. Security | Pass: public operations are marked, others require a bearer token, gRPC requires a service token |
| 7. Operations | Pass: request ID in errors, `/healthz`, `/readyz` and `/metrics` |
| 8. Simplicity and scope | Pass: shared token instead of mTLS, no extra proto dependencies |

Re-check after design: pass.

## Project structure

```text
specs/002-auth-contract/   # spec, plan, research, data model, quickstart, tasks
api/openapi/auth.yaml
api/proto/auth/v1/auth.proto
buf.yaml
buf.gen.yaml               # output: internal/gen (not committed here)
docs/design/grpc-auth.md
```

**Structure decision**: the layout in design section 2.
