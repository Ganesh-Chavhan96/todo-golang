import { describe, expect, it } from 'vitest';
import type { ActivityEvent, EventType } from '../../api/types.ts';
import { formatActivity } from './format.ts';

const names = new Map([
  ['u1', 'Ada'],
  ['u2', 'Sam'],
]);

const event = (type: EventType, data: ActivityEvent['data']): ActivityEvent => ({
  event_id: 'e1',
  type,
  version: 1,
  project_id: 'p1',
  actor_id: 'u1',
  occurred_at: '2026-12-23T12:00:00Z',
  seq: 1,
  data,
});

const name = { name: 'Learning' };
const title = { title: 'Go' };
const invitee = { invitee_id: 'u2' };

// A Record, so that every EventType needs a case.
const cases: Record<EventType, [ActivityEvent['data'], string]> = {
  ProjectCreated: [name, 'Ada created the project "Learning"'],
  ProjectUpdated: [name, 'Ada updated the project "Learning"'],
  ProjectTrashed: [name, 'Ada moved the project "Learning" to trash'],
  ProjectRestored: [name, 'Ada restored the project "Learning"'],
  MemberInvited: [invitee, 'Ada invited Sam'],
  InviteAccepted: [invitee, 'Ada accepted an invitation and joined the project'],
  InviteDeclined: [invitee, 'Ada declined an invitation'],
  InviteCancelled: [invitee, 'Ada cancelled the invitation for Sam'],
  MemberRemoved: [{ user_id: 'u2' }, 'Ada removed Sam from the project'],
  MemberLeft: [{ user_id: 'u1' }, 'Ada left the project'],
  TodoCreated: [title, 'Ada created "Go"'],
  TodoUpdated: [title, 'Ada edited "Go"'],
  TodoMoved: [
    { ...title, status: 'done', previous_status: 'pending' },
    'Ada moved "Go" from Pending to Done',
  ],
  TodoAssigned: [{ ...title, assignee_id: 'u2' }, 'Ada assigned "Go" to Sam'],
  TodoTrashed: [title, 'Ada moved "Go" to trash'],
  TodoRestored: [{ ...title, status: 'in_progress' }, 'Ada restored "Go" to In progress'],
  TodoPurged: [{ ...title, reason: 'manual' }, 'Ada permanently deleted "Go"'],
  SubtaskAdded: [title, 'Ada added the subtask "Go"'],
  SubtaskUpdated: [title, 'Ada renamed a subtask to "Go"'],
  SubtaskToggled: [{ ...title, done: true }, 'Ada marked the subtask "Go" as done'],
  SubtaskMoved: [title, 'Ada reordered the subtask "Go"'],
  SubtaskDeleted: [title, 'Ada deleted the subtask "Go"'],
};

describe('activity lines', () => {
  it.each(Object.entries(cases))('%s', (type, [data, line]) => {
    expect(formatActivity(event(type as EventType, data), names)).toBe(line);
  });

  it('covers reorder, unassign, automatic purge, unchecking and unknown users', () => {
    const line = (type: EventType, data: ActivityEvent['data']) =>
      formatActivity(event(type, data), names);
    expect(line('TodoMoved', { ...title, status: 'done', previous_status: 'done' })).toBe(
      'Ada reordered "Go" in Done',
    );
    expect(line('TodoAssigned', { ...title, assignee_id: null })).toBe('Ada unassigned "Go"');
    expect(line('TodoPurged', { ...title, reason: 'retention' })).toBe(
      '"Go" was deleted automatically after 30 days in the trash',
    );
    expect(line('SubtaskToggled', { ...title, done: false })).toContain('as not done');
    expect(formatActivity(event('MemberInvited', invitee), new Map())).toBe(
      'Someone invited a user',
    );
  });
});
