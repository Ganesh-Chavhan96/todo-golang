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

The relay (S6-1) builds the envelope from the row:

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

## Later event types

| Type | Data fields |
|---|---|
| `ProjectRestored` | Defined in S5/S6 |
| `TodoCreated`, `TodoUpdated`, `TodoMoved`, `TodoTrashed`, `TodoRestored` | Defined in S5/S6 |
| `SubtaskAdded`, `SubtaskToggled`, `SubtaskDeleted` | Defined in S5/S6 |
