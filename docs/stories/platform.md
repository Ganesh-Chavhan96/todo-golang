# Activity and protection stories

Index and step glossary: [README](README.md).

## US-25: See project activity

As a project member, I want a feed of what happened in the project, so that I can follow changes.

- AC-25.1: Events appear with their type and actor, newest first. The feed is eventually consistent
- AC-25.2: Project, member and todo changes are recorded
- AC-25.3: A collaborator can view the feed
- AC-25.4: The feed is cursor-paginated

## US-26: Limit request rates

As an operator, I want login and API calls to be rate limited, so that abuse can't overload the service or guess passwords.

- AC-26.1: Login allows 5 attempts per minute per account. The next gets 429 `rate_limited` with `Retry-After`
- AC-26.2: Login allows 20 attempts per minute per IP address
- AC-26.3: The API allows 20 requests per second per user, with a burst of 40
- AC-26.4: Rate-limited endpoints return `RateLimit-*` headers

## US-27: Behave safely when Valkey is unavailable

As an operator, I want a defined fail policy, so that an outage never lets revoked tokens through.

- AC-27.1: Revocation checks fail closed. Authenticated requests get 503 `unavailable`
- AC-27.2: Rate limits fail open. The warning log and metric are checked in integration tests, not in e2e
- AC-27.3: The board never hides a write. A board cache is future work, not implemented in v1; the board reads go straight to SQLite
