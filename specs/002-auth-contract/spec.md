# Feature specification: Auth service contracts

**Feature branch**: `s1-2-auth-contract`

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "S1-2: auth service contracts (REST, internal user lookup and internal service authentication)"

## User scenarios & testing *(mandatory)*

These contracts serve the people who build against the auth service: the auth and todo developers, the frontend developer and the test authors.

### User story 1 - Sign up and sign in (Priority: P1)

A client developer can register a user, sign in, renew the session and sign out using only the contract.

**Why this priority**: every other feature needs a signed-in user.

**Independent test**: every request, response and error of the four operations is defined and has an example.

**Acceptance scenarios**:

1. **Given** the contract, **When** a developer reads registration, **Then** the field rules, the created user and the duplicate-account error are defined.
2. **Given** valid credentials, **When** a user signs in, **Then** the response carries a 15-minute access token and a 7-day refresh token.
3. **Given** a used refresh token, **When** it's presented again, **Then** the contract says the request is refused and the whole session family is revoked.
4. **Given** too many sign-in attempts, **When** another arrives, **Then** the contract defines the refusal and how long to wait.

---

### User story 2 - Manage the profile (Priority: P2)

A signed-in user can view and update their profile and change their password.

**Why this priority**: required by the product, but it depends on sign-in.

**Independent test**: the three operations are defined, require authentication and have examples.

**Acceptance scenarios**:

1. **Given** a signed-in user, **When** they read their profile, **Then** no password data is returned.
2. **Given** a wrong current password, **When** they change the password, **Then** the error names the field.

---

### User story 3 - Internal user lookup and key publication (Priority: P3)

The todo service can find users and verify access tokens, and only trusted services can call the internal lookup.

**Why this priority**: needed from the invitation stage onwards.

**Independent test**: the lookup contract passes lint and build, the public key document is defined, and the caller authentication is documented.

**Acceptance scenarios**:

1. **Given** a list of up to 100 user IDs, **When** the todo service asks for them, **Then** the known users are returned.
2. **Given** a caller without the service credential, **When** it calls the lookup, **Then** it's refused.

### Edge cases

- Email or username that differs only in letter case from an existing one is a duplicate.
- Sign-out with an already revoked or unknown refresh token still succeeds.
- A batch lookup with unknown IDs returns only the known users.
- The revocation list is unavailable: authenticated requests are refused (fail closed).
- The rate limiter is unavailable: sign-in proceeds (fail open).

## Requirements *(mandatory)*

### Functional requirements

- **FR-001**: The public contract MUST define every auth operation in section 4 of the design, plus health, readiness and metrics.
- **FR-002**: Every error MUST use the single error shape and the codes in section 5 of the design.
- **FR-003**: Every input field MUST state its length, format or pattern rules.
- **FR-004**: Every operation MUST have an example.
- **FR-005**: The sign-in limit MUST be documented with the wait time and the remaining allowance.
- **FR-006**: The internal contract MUST offer get one user, look up by email or username, and get up to 100 users.
- **FR-007**: Internal calls MUST be authenticated, and the mechanism MUST be documented.
- **FR-008**: Contract checks MUST pass with no errors.

### Key entities

- **User**: ID, email, username, display name and timestamps.
- **Token pair**: access token and rotating refresh token.
- **Public key**: the key that verifies access tokens.

## Success criteria *(mandatory)*

- **SC-001**: All 8 auth operations in the design are present.
- **SC-002**: Contract checks report zero errors.
- **SC-003**: A developer can write a client or server without asking for an undefined field or error.

## Assumptions

- Registration returns the new user and no tokens. The client then signs in.
- The display name is optional at registration and defaults to the username.
- A profile update can change email, username and display name. Email verification is out of scope.
- The design doesn't say whether a password change ends other sessions, so the contract doesn't promise either way.
- Behaviour scenarios in Gherkin belong to S1-1, and Go tests belong to the build stages.
