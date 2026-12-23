# Tasks: Auth service contracts

**Input**: design documents in `specs/002-auth-contract/`

**Tests**: the constitution requires them. For a contract-only feature, the tests are the lint and build checks. Gherkin is S1-1, and Go tests come with the code in S3.

## Phase 1: Setup

- [x] T001 Add the buf module and lint rules in buf.yaml
- [x] T002 [P] Add code generation settings in buf.gen.yaml

## Phase 2: Foundational

- [x] T003 Add info, security scheme, error schema and shared responses in api/openapi/auth.yaml

## Phase 3: User story 1 - sign up and sign in (P1, MVP)

**Independent test**: Redocly lint passes and each operation has an example.

- [x] T004 [US1] Add register in api/openapi/auth.yaml, with fields per data-model.md `User.email`, `User.username`, `User.display_name` and `Password`
- [x] T005 [US1] Add login, refresh and logout in api/openapi/auth.yaml, with tokens per data-model.md `AccessToken` and `RefreshToken`, and the login rate limit

## Phase 4: User story 2 - manage the profile (P2)

**Independent test**: the three operations require a bearer token.

- [x] T006 [US2] Add GET and PATCH me and the password change in api/openapi/auth.yaml, per data-model.md `User.id`, `User.created_at` and `User.updated_at`

## Phase 5: User story 3 - internal lookup and keys (P3)

**Independent test**: `buf lint` and `buf build` pass.

- [x] T007 [P] [US3] Add JWKS in api/openapi/auth.yaml per data-model.md `JWK`
- [x] T008 [P] [US3] Add `auth.v1.UserService` in api/proto/auth/v1/auth.proto
- [x] T009 [P] [US3] Document internal gRPC authentication in docs/design/grpc-auth.md

## Phase 6: Polish

- [x] T010 Add healthz, readyz and metrics in api/openapi/auth.yaml
- [x] T011 Run the checks in specs/002-auth-contract/quickstart.md

## Dependencies

T001 before T008. T003 before T004–T007 and T010. T011 last. User stories 1 and 2 share auth.yaml, so they run in order. User story 3 is independent apart from JWKS.
