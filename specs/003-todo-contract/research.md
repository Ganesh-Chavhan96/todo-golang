# Research: Todo service contract

The design fixes the endpoints, errors, cursor, rate limits and events. These decisions fill what it leaves open. Each needs confirmation in review.

| # | Decision | Rationale | Alternative considered |
|---|---|---|---|
| 1 | Paths carry `/api/v1`, and the server URL is `/` | Health and metrics paths are unversioned | Server URL `/api/v1` with per-path overrides |
| 2 | `due_date` is an RFC 3339 UTC date-time | The design says all times use that format | A date with no time |
| 3 | `overdue` means the due date has passed and status isn't `done` | Usual meaning | Include `done` todos |
| 4 | Todo sorts are `position` (default), `due_date` and `created_at`, all ascending | The design names only due date | Descending variants |
| 5 | A move with neither `before_id` nor `after_id` goes to the end | An empty column has no neighbor | Require exactly one |
| 6 | Move takes no `version` | The design requires it only for `PATCH` | Optimistic concurrency on move |
| 7 | `PATCH /todos/{tid}` can't change status | Move owns status and position | Allow both |
| 8 | Inviting an unknown user is 400 `validation_failed` | 404 means the project is hidden or missing | 404 |
| 9 | The owner leaving or being removed is 409 `conflict` | It's a state rule, not a missing role | 403 |
| 10 | Acting on an invitation that isn't pending is 409 | Same reason | 404 |
| 11 | Trashed projects are listed to all members, and only the owner restores | Matches the trash view rule | Owner only |
| 12 | Default order is newest first for projects, invitations, trash and activity, oldest first for members, and by position for todos and subtasks | Stable keyset orders | Caller-selected sorts |
| 13 | Member and invitation responses include username and display name, not email | Email is personal data | IDs only |
| 14 | Field limits: project name 100, description 2,000; todo title 200, description 5,000; subtask title 200; search text 100 | The design sets no limits | No limits |
| 15 | Invitation request has one `identifier` field (email or username) | Mirrors the auth `LookupUser` call | Separate fields |

## Not specified

Neither the design nor the contract defines these. Decide them before S4 and S5.

- What happens to a removed or departed member's assigned todos
- What happens to pending invitations while their project is in the trash
- Whether a move or a subtask change raises the todo's `version`
