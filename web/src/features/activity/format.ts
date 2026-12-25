import type { ActivityEvent, EventType } from '../../api/types.ts';
import { STATUS_LABELS } from '../board/statuses.ts';

interface Words {
  actor: string;
  /** The display name of a user ID in the event data. */
  user: (key: string) => string;
  /** The quoted title or name in the event data. */
  quoted: (key: 'title' | 'name') => string;
  data: ActivityEvent['data'];
}

const column = (status: unknown) =>
  typeof status === 'string' && status in STATUS_LABELS
    ? STATUS_LABELS[status as keyof typeof STATUS_LABELS]
    : 'another column';

// A Record, so that a new EventType doesn't compile without a line here.
const LINES: Record<EventType, (words: Words) => string> = {
  ProjectCreated: (w) => `${w.actor} created the project ${w.quoted('name')}`,
  ProjectUpdated: (w) => `${w.actor} updated the project ${w.quoted('name')}`,
  ProjectTrashed: (w) => `${w.actor} moved the project ${w.quoted('name')} to trash`,
  ProjectRestored: (w) => `${w.actor} restored the project ${w.quoted('name')}`,
  MemberInvited: (w) => `${w.actor} invited ${w.user('invitee_id')}`,
  InviteAccepted: (w) => `${w.actor} accepted an invitation and joined the project`,
  InviteDeclined: (w) => `${w.actor} declined an invitation`,
  InviteCancelled: (w) => `${w.actor} cancelled the invitation for ${w.user('invitee_id')}`,
  MemberRemoved: (w) => `${w.actor} removed ${w.user('user_id')} from the project`,
  MemberLeft: (w) => `${w.actor} left the project`,
  TodoCreated: (w) => `${w.actor} created ${w.quoted('title')}`,
  TodoUpdated: (w) => `${w.actor} edited ${w.quoted('title')}`,
  TodoMoved: (w) =>
    w.data.status === w.data.previous_status
      ? `${w.actor} reordered ${w.quoted('title')} in ${column(w.data.status)}`
      : `${w.actor} moved ${w.quoted('title')} from ${column(w.data.previous_status)} to ${column(w.data.status)}`,
  TodoAssigned: (w) =>
    w.data.assignee_id === null
      ? `${w.actor} unassigned ${w.quoted('title')}`
      : `${w.actor} assigned ${w.quoted('title')} to ${w.user('assignee_id')}`,
  TodoTrashed: (w) => `${w.actor} moved ${w.quoted('title')} to trash`,
  TodoRestored: (w) => `${w.actor} restored ${w.quoted('title')} to ${column(w.data.status)}`,
  // The automatic purge has no caller, so its actor isn't named.
  TodoPurged: (w) =>
    w.data.reason === 'retention'
      ? `${w.quoted('title')} was deleted automatically after 30 days in the trash`
      : `${w.actor} permanently deleted ${w.quoted('title')}`,
  SubtaskAdded: (w) => `${w.actor} added the subtask ${w.quoted('title')}`,
  SubtaskUpdated: (w) => `${w.actor} renamed a subtask to ${w.quoted('title')}`,
  SubtaskToggled: (w) =>
    `${w.actor} marked the subtask ${w.quoted('title')} as ${w.data.done === true ? 'done' : 'not done'}`,
  SubtaskMoved: (w) => `${w.actor} reordered the subtask ${w.quoted('title')}`,
  SubtaskDeleted: (w) => `${w.actor} deleted the subtask ${w.quoted('title')}`,
};

/** One readable line for an event. names maps user IDs to display names. */
export function formatActivity(event: ActivityEvent, names: ReadonlyMap<string, string>): string {
  const { data } = event;
  const nameOf = (id: unknown) => (typeof id === 'string' ? names.get(id) : undefined);
  const words: Words = {
    data,
    actor: nameOf(event.actor_id) ?? 'Someone',
    user: (key) => nameOf(data[key]) ?? 'a user',
    quoted: (key) => (typeof data[key] === 'string' ? `"${data[key]}"` : 'an item'),
  };
  // The server may be newer than this build.
  const line = LINES[event.type] as ((words: Words) => string) | undefined;
  return line ? line(words) : `${words.actor} changed the project`;
}
