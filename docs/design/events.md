# Events

The todo service records every change as an event. This document describes the events. Delivery is described in the [Phase 2 design](phase2-design.md#events), and the Go types are in `internal/todo/events`.

## Envelope

```text
{event_id, type, version:1, project_id, actor_id, occurred_at, seq, data}
```

| Field | Meaning |
|---|---|
| `event_id` | UUIDv7, unique per event. The consumer deduplicates on it |
| `type` | One of the event types below |
| `version` | `1` |
| `project_id` | The project the event belongs to |
| `actor_id` | The user who made the change |
| `occurred_at` | When the change was made, in RFC 3339 UTC with 6 fraction digits |
| `seq` | Increases with every event. The feed is ordered by it |
| `data` | A JSON object that depends on `type` |

## Outbox and relay

The service writes the outbox row in the same transaction as the change (`events.Insert`), so there's no change without its event and no event without its change.

The relay (`internal/todo/relay`) builds the envelope from the row:

| Envelope field | Source |
|---|---|
| `event_id` | `outbox.event_id` |
| `type` | `outbox.type` |
| `version` | Constant `1` (`events.Version`) |
| `project_id` | `outbox.project_id` |
| `seq` | `outbox.seq` |
| `actor_id` | `actor_id` in `outbox.payload` |
| `occurred_at` | `occurred_at` in `outbox.payload` |
| `data` | `data` in `outbox.payload`, unchanged |

`outbox.payload` is `{"actor_id":"…","occurred_at":"…","data":{…}}`. `outbox.created_at` equals `occurred_at`. `outbox.traceparent` holds the W3C `traceparent` of the request that made the change, or an empty string. It isn't part of the envelope: the relay sends it as a message attribute.

## Delivery

| Step | Behavior |
|---|---|
| Poll | Every `OUTBOX_POLL_INTERVAL`, unsent rows (`sent_at` and `parked_at` both null) in `seq` order. A row is marked sent after the queue accepts it |
| Send | `MessageGroupId` = `project_id`, `MessageDeduplicationId` = `event_id`. A failed send holds back the later events of that project only, with a backoff of 1 s doubling to 1 min. 5 failures in a row end the poll |
| Parked | A send that can never succeed (`InvalidMessageContents`, message too large, or an envelope that can't be encoded) is not retried. The row is parked: `parked_at` holds the time and `park_reason` the reason, the relay logs an error and counts `outbox_parked_total`, and the later events of the project continue. `outbox_parked` is the number of parked rows. Parked rows are never deleted |
| Trace | The publish span continues `outbox.traceparent`, and the message carries it, so one trace covers the request, the relay and the consumer |
| Consume | Insert into `activity`, ignoring a duplicate `event_id`, then delete the message. An event of a permanently deleted project is dropped |
| Failure | The message becomes visible again after 2, 4, 8, 16 and 32 s. After 5 receives the queue moves it to the dead-letter queue, about 1 min after the first |
| Shutdown | After the HTTP requests have drained, the relay stops, then the consumer, which finishes the messages it has received until `SHUTDOWN_TIMEOUT` after the stop signal. The rest are redelivered |
| Retention | Once an hour, sent rows created 7 days ago or earlier are deleted |

## Replay

`task events:replay` runs `todo replay` in the `todo` container. It publishes the sent and parked rows that the outbox still has again, in `seq` order. The only change to the database is that a parked row that the queue now accepts gets `sent_at`, and its `parked_at` and `park_reason` are cleared. The running consumer adds the events that the feed is missing and ignores the others, so it can be run at any time and more than once. It skips, and logs, a row that fails permanently, and stops at any other failed send.

- Only the events of the last 7 days can be rebuilt
- To deliver parked events, fix the cause and run a replay. They arrive after later events, but the feed is ordered by `seq`. A row that stays refused stays parked; there is no command to delete it
- The queue drops a repeated `event_id` for 5 minutes after it was first sent. A replay that soon after has no effect on those events
- After fixing the cause of dead-lettered messages, a replay delivers their events again. The copies in the dead-letter queue stay until it is purged

## S4 event types

| Type | Data fields | Emitted |
|---|---|---|
| `ProjectCreated` | `name`, `description` | When a project is created |
| `ProjectUpdated` | `name`, `description`, both after the change | On every successful project edit, even if no value differs |
| `ProjectTrashed` | `name` | When a project is moved to the trash. Its todos get no events of their own |
| `MemberInvited` | `invitation_id`, `invitee_id`, `expires_at` | When the owner invites a user |
| `InviteAccepted` | `invitation_id`, `invitee_id` | When the invitee accepts. It also means that the invitee is now a collaborator |
| `InviteDeclined` | `invitation_id`, `invitee_id` | When the invitee declines |
| `InviteCancelled` | `invitation_id`, `invitee_id` | When the owner cancels an invitation, and once for each pending invitation when the project is trashed |
| `MemberRemoved` | `user_id` | When the owner removes a collaborator |
| `MemberLeft` | `user_id` | When a collaborator leaves |
| `TodoAssigned` | `todo_id`, `title`, `assignee_id` (nullable), `previous_assignee_id` (nullable) | Once for each todo, including trashed ones, that is unassigned when its assignee is removed or leaves. S5 also emits it when a todo is assigned |

An invitation that expires emits no event.

When one change emits several events, their order by `seq` is:

- Project trash: each `InviteCancelled`, then `ProjectTrashed`
- Removing or leaving: each `TodoAssigned`, then `MemberRemoved` or `MemberLeft`

## S5 event types

| Type | Data fields | Emitted |
|---|---|---|
| `TodoCreated` | `todo_id`, `title`, `status`, `priority`, `due_date` (nullable) | When a todo is created |
| `TodoUpdated` | `todo_id`, `title`, `priority`, `due_date` (nullable), all after the change | On every successful todo edit, even if no value differs |
| `TodoMoved` | `todo_id`, `title`, `status`, `previous_status` | When a todo is moved or reordered. The statuses are equal for a reorder |
| `TodoAssigned` | As in the S4 table | Also when a todo is created with an assignee, and when an edit changes the assignee, including to nobody |
| `TodoTrashed` | `todo_id`, `title` | When one todo is moved to the trash |
| `TodoRestored` | `todo_id`, `title`, `status` | When one todo is restored from the trash |
| `TodoPurged` | `todo_id`, `title`, `reason` (`manual` or `retention`) | When a trashed todo is permanently deleted, by the owner (`manual`) or by the automatic purge 30 days after it was trashed (`retention`). Its activity rows stay |
| `SubtaskAdded` | `todo_id`, `subtask_id`, `title` | When a subtask is added |
| `SubtaskUpdated` | `todo_id`, `subtask_id`, `title` (the new one) | When an edit sends `title`, even if the value doesn't change |
| `SubtaskToggled` | `todo_id`, `subtask_id`, `title`, `done` | When an edit sends `done`, even if the value doesn't change |
| `SubtaskMoved` | `todo_id`, `subtask_id`, `title` | When a subtask is reordered |
| `SubtaskDeleted` | `todo_id`, `subtask_id`, `title` | When a subtask is deleted |
| `ProjectRestored` | `name` | When a project is restored from the trash. Its todos get no events of their own |

Permanently deleting a project emits no event, because its activity rows are deleted with it.

When one change emits several events, their order by `seq` is:

- Creating a todo: `TodoCreated`, then `TodoAssigned`
- Editing a todo: `TodoUpdated`, then `TodoAssigned`
- Editing a subtask: `SubtaskUpdated`, then `SubtaskToggled`, if the edit sends both

The `actor_id` of `TodoPurged` is the caller for a manual purge. The automatic purge has no caller, so its `actor_id` is the todo's `deleted_by`, the user who trashed it, and `reason` tells the two apart.
