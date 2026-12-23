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
| 16 | Removing a member, or their leaving, unassigns all their todos in the project, trashed ones included, with one `TodoAssigned` event and a new `version` each (D3) | An assignee must be a member | Keep the assignee |
| 17 | Trashing a project cancels its pending invitations with one `InviteCancelled` each, and restoring doesn't revive them (D4) | A trashed project can't be joined | Keep them pending |
| 18 | A move raises the moved todo's `version`. Neighbor renumbering and subtask changes raise none (D5) | Only changes to the todo itself make an edit stale | Raise on every related change |
| 19 | A trashed project and its contents are 404, including permanent delete of one of its todos. Restoring such a todo is 409 for the owner | The project is the unit to restore or delete | 409 everywhere |
| 20 | A pending invitation past `expires_at` is reported as `expired` and doesn't block a re-invite (issue #20) | Status reflects what the invitee can do | Report `pending` until a job updates it |
| 21 | The invitee's inbox still lists a trashed project's cancelled invitations, and accepting or declining one is 409 | The invitee can see what happened to the invitation | Hide them and return 404 |
| 22 | Authorization runs before state checks, so a collaborator restoring a todo of a trashed project gets 403 and the owner 409 | State is disclosed only to callers who may act | State checks first |
| 23 | Trashing or restoring a todo leaves `version` unchanged | Neither changes the todo's content | Raise on both |
| 24 | `responded_at` is set on accept, decline and cancel, and stays null while pending and on expiry | Expiry isn't an action by anyone | Set it on expiry too |
| 25 | A `limit` below 1 or above 100 is 400 `validation_failed`, never clamped | A silently changed page size hides client errors | Clamp to the range |
