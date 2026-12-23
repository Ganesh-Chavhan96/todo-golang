# Data model: Auth service contracts

Contract fields only. The database schema is S1-4.

| Entity.field | Rules |
|---|---|
| `User.id` | UUIDv7 text |
| `User.email` | Email format, at most 254 characters, unique ignoring case |
| `User.username` | `^[A-Za-z0-9_]{3,32}$`, unique ignoring case |
| `User.display_name` | 1–64 characters, no leading or trailing whitespace |
| `User.created_at`, `User.updated_at` | RFC 3339, UTC |
| `Password` (input only) | 8–128 characters, no control characters |
| `AccessToken` | EdDSA JWT, 15 minutes. `sid` is the refresh token `family_id` |
| `RefreshToken` | 43 base64url characters, 7 days, single use |
| `JWK` | `kty` OKP, `crv` Ed25519, `x`, `kid`, `use` sig, `alg` EdDSA |

## Refresh token states

active → rotated (on use) or revoked (on sign-out or password change). Presenting a rotated token revokes its family. A password change revokes all of the user's other families and keeps the one named by the access token's `sid`.
