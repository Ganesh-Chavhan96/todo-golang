# User stories

Stories, acceptance criteria and Gherkin features for Todo-Golang. The [approved design](../design/phase2-design.md) is the source of truth.

- Each story has an ID, `US-nn`, and one feature file in [`test/e2e/features`](../../test/e2e/features)
- Each acceptance criterion has an ID, `AC-nn.m`, and at least one scenario tagged `@AC-nn.m`

## Traceability

| Story | Title | Acceptance criteria | Feature file | Scenarios |
|---|---|---|---|---|
| US-01 | Register an account | AC-01.1 to 3 | [us01_register.feature](../../test/e2e/features/us01_register.feature) | 3 |
| US-02 | Log in | AC-02.1 to 5 | [us02_login.feature](../../test/e2e/features/us02_login.feature) | 5 |
| US-03 | Refresh a session | AC-03.1 to 4 | [us03_refresh_session.feature](../../test/e2e/features/us03_refresh_session.feature) | 4 |
| US-04 | Log out | AC-04.1 to 3 | [us04_logout.feature](../../test/e2e/features/us04_logout.feature) | 3 |
| US-05 | View and update my profile | AC-05.1 to 2 | [us05_profile.feature](../../test/e2e/features/us05_profile.feature) | 2 |
| US-06 | Change my password | AC-06.1 to 3 | [us06_change_password.feature](../../test/e2e/features/us06_change_password.feature) | 3 |
| US-07 | Create and view projects | AC-07.1 to 4 | [us07_projects.feature](../../test/e2e/features/us07_projects.feature) | 4 |
| US-08 | Rename and describe a project | AC-08.1 to 2 | [us08_update_project.feature](../../test/e2e/features/us08_update_project.feature) | 2 |
| US-09 | Delete a project | AC-09.1 to 3 | [us09_delete_project.feature](../../test/e2e/features/us09_delete_project.feature) | 3 |
| US-10 | Keep projects hidden from non-members | AC-10.1 to 4 | [us10_access_control.feature](../../test/e2e/features/us10_access_control.feature) | 4 |
| US-11 | Invite a collaborator | AC-11.1 to 6 | [us11_send_invitation.feature](../../test/e2e/features/us11_send_invitation.feature) | 6 |
| US-12 | Respond to invitations | AC-12.1 to 6 | [us12_respond_invitation.feature](../../test/e2e/features/us12_respond_invitation.feature) | 6 |
| US-13 | Cancel and expire invitations | AC-13.1 to 6 | [us13_cancel_expire_invitation.feature](../../test/e2e/features/us13_cancel_expire_invitation.feature) | 6 |
| US-14 | List and remove members | AC-14.1 to 7 | [us14_manage_members.feature](../../test/e2e/features/us14_manage_members.feature) | 7 |
| US-15 | Leave a project | AC-15.1 to 3 | [us15_leave_project.feature](../../test/e2e/features/us15_leave_project.feature) | 3 |
| US-16 | Create and view todos | AC-16.1 to 4 | [us16_create_todo.feature](../../test/e2e/features/us16_create_todo.feature) | 4 |
| US-17 | Edit a todo safely | AC-17.1 to 4 | [us17_edit_todo.feature](../../test/e2e/features/us17_edit_todo.feature) | 4 |
| US-18 | Move and reorder todos | AC-18.1 to 6 | [us18_move_todo.feature](../../test/e2e/features/us18_move_todo.feature) | 6 |
| US-19 | Find todos | AC-19.1 to 7 | [us19_find_todos.feature](../../test/e2e/features/us19_find_todos.feature) | 7 |
| US-20 | Break a todo into subtasks | AC-20.1 to 8 | [us20_subtasks.feature](../../test/e2e/features/us20_subtasks.feature) | 8 |
| US-21 | Delete a todo to trash and view the trash | AC-21.1 to 3 | [us21_trash_todo.feature](../../test/e2e/features/us21_trash_todo.feature) | 3 |
| US-22 | Restore or permanently delete a todo | AC-22.1 to 4 | [us22_restore_todo.feature](../../test/e2e/features/us22_restore_todo.feature) | 4 |
| US-23 | Restore or permanently delete a project | AC-23.1 to 5 | [us23_project_trash.feature](../../test/e2e/features/us23_project_trash.feature) | 5 |
| US-24 | Purge old trash | AC-24.1 to 2 | [us24_purge_trash.feature](../../test/e2e/features/us24_purge_trash.feature) | 2 |
| US-25 | See project activity | AC-25.1 to 4 | [us25_activity_feed.feature](../../test/e2e/features/us25_activity_feed.feature) | 4 |
| US-26 | Limit request rates | AC-26.1 to 4 | [us26_rate_limits.feature](../../test/e2e/features/us26_rate_limits.feature) | 4 |
| US-27 | Behave safely when Valkey is unavailable | AC-27.1 to 3 | [us27_fail_policy.feature](../../test/e2e/features/us27_fail_policy.feature) | 3 |

## Tags

| Tag | Meaning |
|---|---|
| `@US-nn`, `@AC-nn.m` | Traceability |
| `@concurrency` | Sends requests in parallel |
| `@pagination` | Exercises cursors |
| `@time-control` | Needs a test hook that moves service time forward |
| `@fault-injection` | Needs Valkey to be stopped or blocked |
| `@ratelimit` | Needs the real rate limits |

## Test harness needs

S8 has to provide these:

- A way to move time forward, for token and invitation expiry and the trash purge, and to run the purge on demand
- A way to make Valkey unavailable
- High rate limits for every scenario not tagged `@ratelimit`, or the login limit per IP stops the suite
- Fresh data for each scenario, because scenarios reuse the same user and project names

## Step glossary

Reuse these phrases. Add a new one here before using it in a feature.

Conventions:

- Given sets up state, When performs one action, Then checks an outcome. And continues the previous keyword
- The actor comes first and is a quoted first name, such as `"alice"`. "A visitor" sends no access token
- A registered user `"alice"` has email `alice@example.com`, username `alice` and password `alice-Passw0rd!`
- Projects, todos and subtasks are referred to by their quoted name. The steps map names to IDs
- `{name}` inside a query string stands for that user's ID
- "The request" means the latest one. "Succeeds" is any 2xx status
- Lists of names are comma separated
- An empty table cell means an empty value. For `assignee` in `the todo has:`, it means unassigned
- A due date is a UTC RFC 3339 date-time
- Time passing also expires access tokens, so log in again afterwards

In the table, `<x>` is a parameter. A step ending in `with:` or `:` takes a data table.

| Keyword | Step |
|---|---|
| Given | `"<user>" is a registered user` |
| Given | `"<user>" is logged in` |
| Given | `"<user>" has a second session` |
| Given | `"<user>" has refreshed the session` |
| Given | `"<user>" has logged out` |
| Given | `"<user>" has a project "<project>"` |
| Given | `"<user>" has <n> projects` |
| Given | `"<user>" has <n> more projects in trash` |
| Given | `"<user>" is a collaborator on project "<project>"` |
| Given | `"<user>" has a pending invitation to project "<project>"` |
| Given | `"<user>" has <n> more pending invitations` |
| Given | `project "<project>" has a todo "<todo>" in "<status>"` |
| Given | `project "<project>" has the following todos:` |
| Given | `project "<project>" has <n> more todos` |
| Given | `project "<project>" has <n> todos in trash` |
| Given | `todo "<todo>" has the following subtasks:` |
| Given | `"<user>" has created a todo "<todo>" in project "<project>"` |
| Given | `"<user>" has moved todo "<todo>" to "<status>"` |
| Given | `"<user>" has renamed todo "<todo>" to "<text>"` |
| Given | `"<user>" has read todo "<todo>"` |
| Given | `"<user>" has deleted todo "<todo>"` |
| Given | `"<user>" has deleted project "<project>"` |
| Given | `"<user>" has requested the board of project "<project>"` |
| Given | `"<user>" has a next cursor for todos of project "<project>" with "<query>"` |
| Given | `the activity feed of project "<project>" has caught up` |
| Given | `<n> days have passed` |
| Given | `<n> minutes have passed` |
| Given | `Valkey is unavailable` |
| When | `"<user>" registers with email "<text>", username "<text>" and password "<text>"` |
| When | `"<user>" logs in` |
| When | `"<user>" logs in with identifier "<text>" and password "<text>"` |
| When | `a visitor logs in with identifier "<text>" and password "<text>"` |
| When | `a visitor requests the public signing keys` |
| When | `a visitor requests the project list` |
| When | `"<user>" refreshes the session` |
| When | `"<user>" refreshes the session with the previous refresh token` |
| When | `"<user>" refreshes the second session` |
| When | `"<user>" logs out` |
| When | `"<user>" requests their profile` |
| When | `"<user>" changes their display name to "<text>"` |
| When | `"<user>" changes their password from "<text>" to "<text>"` |
| When | `"<user>" creates a project "<text>" with description "<text>"` |
| When | `"<user>" requests the project list` |
| When | `"<user>" requests the next page` |
| When | `"<user>" requests project "<project>"` |
| When | `"<user>" requests a project that does not exist` |
| When | `"<user>" renames project "<project>" to "<text>" with description "<text>"` |
| When | `"<user>" deletes project "<project>"` |
| When | `"<user>" requests the members of project "<project>"` |
| When | `"<user>" lists members of project "<project>" with "<query>"` |
| When | `"<user>" removes "<user>" from project "<project>"` |
| When | `"<user>" leaves project "<project>"` |
| When | `"<user>" invites "<text>" to project "<project>"` |
| When | `"<user>" requests the invitations of project "<project>"` |
| When | `"<user>" requests their invitation inbox` |
| When | `"<user>" lists invitations of project "<project>" with "<query>"` |
| When | `"<user>" accepts the invitation to project "<project>"` |
| When | `"<user>" declines the invitation to project "<project>"` |
| When | `"<user>" cancels the invitation for "<user>" to project "<project>"` |
| When | `"<user>" requests the board of project "<project>"` |
| When | `"<user>" creates a todo "<todo>" in project "<project>"` |
| When | `"<user>" creates a todo in project "<project>" with:` |
| When | `"<user>" requests todo "<todo>"` |
| When | `"<user>" renames todo "<todo>" to "<text>"` |
| When | `"<user>" updates the todo with the version they read` |
| When | `"<user>" and "<user>" update the todo at the same time with the versions they read` |
| When | `"<user>" assigns todo "<todo>" to "<user>"` |
| When | `"<user>" moves todo "<todo>" to "<status>"` |
| When | `"<user>" moves todo "<todo>" before todo "<todo>"` |
| When | `"<user>" moves todo "<todo>" after todo "<todo>"` |
| When | `"<user>" moves todos "<todo>" and "<todo>" alternately after todo "<todo>" <n> times` |
| When | `"<user>" lists todos of project "<project>" with "<query>"` |
| When | `"<user>" lists todos of project "<project>" with "<query>" and that cursor` |
| When | `"<user>" lists todos of project "<project>" with "<query>" and a tampered cursor` |
| When | `"<user>" reads every page of todos of project "<project>" with "<query>"` |
| When | `"<user>" reads every page of todos of project "<project>" while "<user>" creates <n> todos` |
| When | `"<user>" deletes todo "<todo>"` |
| When | `"<user>" requests the subtasks of todo "<todo>"` |
| When | `"<user>" lists subtasks of todo "<todo>" with "<query>"` |
| When | `"<user>" adds the subtask "<text>" to todo "<todo>"` |
| When | `"<user>" checks off the subtask "<text>"` |
| When | `"<user>" unchecks the subtask "<text>"` |
| When | `"<user>" renames the subtask "<text>" to "<text>"` |
| When | `"<user>" moves the subtask "<text>" before the subtask "<text>"` |
| When | `"<user>" moves the subtask "<text>" after the subtask "<text>"` |
| When | `"<user>" deletes the subtask "<text>"` |
| When | `"<user>" requests the trash of project "<project>"` |
| When | `"<user>" restores todo "<todo>"` |
| When | `"<user>" permanently deletes todo "<todo>"` |
| When | `"<user>" requests the project trash` |
| When | `"<user>" restores project "<project>"` |
| When | `"<user>" permanently deletes project "<project>"` |
| When | `the trash purge runs` |
| When | `"<user>" requests the activity feed of project "<project>"` |
| When | `a visitor sends <n> logins for identifier "<text>" within one minute` |
| When | `a visitor sends <n> logins for different identifiers within one minute` |
| When | `"<user>" sends <n> project list requests at once` |
| Then | `the request succeeds` |
| Then | `every request succeeds` |
| Then | `exactly one request succeeds` |
| Then | `the request fails with status <n> and error code "<code>"` |
| Then | `exactly one request fails with status <n> and error code "<code>"` |
| Then | `at least one response fails with status <n> and error code "<code>"` |
| Then | `the error details name the field "<text>"` |
| Then | `the response does not contain a password or password hash` |
| Then | `the response contains an access token and a refresh token` |
| Then | `the refresh token differs from the previous refresh token` |
| Then | `the access token of "<user>" verifies against the public signing keys` |
| Then | `the profile has email "<text>" and username "<text>"` |
| Then | `the profile has display name "<text>"` |
| Then | `the project "<project>" is shown to "<user>" as "<text>"` |
| Then | `"<user>" has the role "<text>" on project "<project>"` |
| Then | `"<user>" is not a member of project "<project>"` |
| Then | `"<user>" sees project "<project>" with description "<text>"` |
| Then | `the list contains exactly "<text>"` |
| Then | `the list is in the order "<text>"` |
| Then | `the page contains <n> items` |
| Then | `<n> distinct items are returned` |
| Then | `no item appears on more than one page` |
| Then | `the response contains a next cursor` |
| Then | `every todo that existed before reading is returned exactly once` |
| Then | `the invitation inbox of "<user>" contains project "<project>"` |
| Then | `the project trash of "<user>" contains "<project>"` |
| Then | `the project trash of "<user>" does not contain "<project>"` |
| Then | `the todo has:` |
| Then | `the todo is still named "<todo>"` |
| Then | `todo "<todo>" has status "<status>"` |
| Then | `todo "<todo>" has creator "<user>"` |
| Then | `the version of todo "<todo>" has increased` |
| Then | `the "<status>" column of project "<project>" is in the order "<text>"` |
| Then | `the board of project "<project>" contains "<todo>"` |
| Then | `the board of project "<project>" does not contain "<todo>"` |
| Then | `the trash of project "<project>" contains "<todo>" for "<user>"` |
| Then | `the trash of project "<project>" does not contain "<todo>" for "<user>"` |
| Then | `the trash of project "<project>" is empty for "<user>"` |
| Then | `the subtasks of todo "<todo>" are in the order "<text>"` |
| Then | `todo "<todo>" shows progress <n> of <n>` |
| Then | `the feed eventually lists these events newest first:` |
| Then | `the request returns status <n>` |
| Then | `the newest event "<user>" sees in project "<project>" becomes "<text>" with "<text>" "<text>"` |
| Then | `the first <n> responses are not rate limited` |
| Then | `no response is rate limited` |
| Then | `at least <n> responses succeed` |
| Then | `every rate-limited response has a "<text>" header` |
| Then | `the response has a "<text>" header` |
| Then | `the response has "<text>" headers` |

## Behavior beyond the design

The design doesn't state these. The features rely on them, and they match the REST contracts, `api/openapi/auth.yaml` (S1-2) and `api/openapi/todo.yaml` (S1-3), or a decision made during review.

| Behavior | Used by |
|---|---|
| A duplicate email or username is 409 `conflict` | AC-01.2 |
| Bad credentials, and a used, expired or revoked token, are 401 `unauthenticated` | US-02 to US-04 |
| Login accepts an email or a username | AC-02.1 |
| A wrong current password is 400 `validation_failed` on `current_password` | AC-06.2 |
| A password change revokes the user's other refresh token families, and the current session keeps working | AC-06.3 |
| Deleting a project cancels its pending invitations, and restoring it doesn't revive them | AC-09.3 |
| A non-member assignee is 400 `validation_failed` | AC-16.4, AC-17.4 |
| An unregistered invitee is 400 `validation_failed` | AC-11.2 |
| Inviting an existing member is 409 `conflict` | AC-11.4 |
| Answering someone else's invitation is 404 `not_found` | AC-12.4 |
| Accepting or declining a cancelled or expired invitation is 409 `conflict` | AC-13.2, AC-13.3 |
| Invitation lists hold every status, newest first | AC-12.1, AC-13.1 |
| Collaborators can list members. Listing a project's invitations is owner only | AC-13.6, AC-14.6 |
| A removed or departed member's todos in the project are unassigned, and each version increases | AC-14.5, AC-15.3 |
| The owner can't be removed or leave: 409 `conflict` | AC-14.7, AC-15.2 |
| A collaborator sees a deleted project in the project trash | US-23 |
| A move takes no version but increases it. Subtask changes don't | AC-18.6, AC-20.8 |
| A due date is a UTC date-time or null. Overdue means it has passed and the status isn't `done` | AC-16.2, AC-19.1 |
| A `limit` above 100 is 400 `validation_failed` on `limit`, never clamped | AC-19.4 |
| The activity feed is newest first | AC-25.1 |
| `before_id` means "place before that todo", and `after_id` "place after it" | AC-18.2, AC-18.3, AC-20.4 |
| A new todo defaults to `pending` | AC-16.1 |
| Member and subtask lists take `limit` and `cursor` ([issue #21](https://github.com/Ganesh-Chavhan96/todo-golang/issues/21)) | AC-14.4, AC-20.7 |

Length limits for names, titles, descriptions and passwords are defined in `auth.yaml` and `todo.yaml`.
