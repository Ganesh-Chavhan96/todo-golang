import type { Invitation, Project } from '../api/types.ts';

const time = '2026-12-23T12:00:00Z';

export const project: Project = {
  id: 'p1',
  owner_id: 'u1',
  name: 'Learning',
  description: '',
  role: 'owner',
  shared: true,
  created_at: time,
  updated_at: time,
};

export const ada = { id: 'u1', username: 'ada', display_name: 'Ada' };
export const sam = { id: 'u2', username: 'sam', display_name: 'Sam' };

export const invitation: Invitation = {
  id: 'i1',
  project_id: 'p1',
  project_name: 'Learning',
  inviter: ada,
  invitee: sam,
  status: 'pending',
  expires_at: '2026-12-30T12:00:00Z',
  created_at: time,
  responded_at: null,
};
