import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Project } from '../../api/types.ts';
import { ada, invitation, project, sam } from '../../test/data.ts';
import { apiError, json, mockFetch, type Call } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { MembersPage } from './MembersPage.tsx';

const members = [
  { user: ada, role: 'owner', joined_at: project.created_at },
  { user: sam, role: 'collaborator', joined_at: project.created_at },
];

function server(role: Project['role'], change: (call: Call) => Response) {
  return mockFetch((call) => {
    if (call.method !== 'GET') return change(call);
    if (call.path === '/api/v1/projects/p1') return json({ ...project, role });
    if (call.path.includes('/invitations')) {
      return json({ items: [invitation], next_cursor: null });
    }
    return json({ items: members, next_cursor: null });
  });
}

const open = () =>
  renderAt('/projects/p1/members', '/projects/:projectId/members', <MembersPage />);
const noContent = () => new Response(null, { status: 204 });

describe('member management', () => {
  it('lets the owner invite, cancel and remove', async () => {
    const calls = server('owner', (call) =>
      call.method === 'POST'
        ? json({ ...invitation, id: 'i2', invitee: { ...sam, display_name: 'Kim' } }, 201)
        : noContent(),
    );
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    open();
    const user = userEvent.setup();

    await user.type(await screen.findByLabelText('Email or username'), 'kim@example.com');
    await user.click(screen.getByRole('button', { name: 'Send invitation' }));
    expect(
      await screen.findByRole('button', { name: 'Cancel invitation for Kim' }),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Cancel invitation for Sam' }));
    expect(await screen.findByText('cancelled')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Remove Sam' }));
    expect(screen.queryByRole('button', { name: 'Remove Sam' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Leave project' })).not.toBeInTheDocument();
    expect(calls.filter((call) => call.method !== 'GET')).toMatchObject([
      { path: '/api/v1/projects/p1/invitations', body: { identifier: 'kim@example.com' } },
      { method: 'DELETE', path: '/api/v1/projects/p1/invitations/i1' },
      { method: 'DELETE', path: '/api/v1/projects/p1/members/u2' },
    ]);
  });

  it('shows why an invitation was refused', async () => {
    server('owner', () => apiError(409, 'conflict', 'The user is already a member.'));
    open();
    const user = userEvent.setup();

    await user.type(await screen.findByLabelText('Email or username'), 'sam');
    await user.click(screen.getByRole('button', { name: 'Send invitation' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('The user is already a member.');
  });

  it('only lets a collaborator leave', async () => {
    const calls = server('collaborator', noContent);
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    open();

    await userEvent.click(await screen.findByRole('button', { name: 'Leave project' }));

    expect(await screen.findByText('Another screen')).toBeInTheDocument();
    expect(confirm).toHaveBeenCalledOnce();
    expect(calls.at(-1)).toMatchObject({ method: 'POST', path: '/api/v1/projects/p1/leave' });
    expect(calls.some((call) => call.path.includes('/invitations'))).toBe(false);
  });

  it('hides the owner actions from a collaborator', async () => {
    server('collaborator', noContent);
    open();

    expect(await screen.findByText('Sam')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove Sam' })).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Email or username')).not.toBeInTheDocument();
  });
});
