import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { invitation } from '../../test/data.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { InboxPage } from './InboxPage.tsx';

const open = () => renderAt('/invitations', '/invitations', <InboxPage />);
const page = (...items: unknown[]) => json({ items, next_cursor: null });
const accept = 'Accept invitation to Learning';

describe('invitation inbox', () => {
  it('accepts an invitation and links to the project', async () => {
    const calls = mockFetch((call) =>
      call.method === 'POST' ? json({ ...invitation, status: 'accepted' }) : page(invitation),
    );
    open();

    await userEvent.click(await screen.findByRole('button', { name: accept }));

    expect(await screen.findByRole('link', { name: 'Learning' })).toHaveAttribute(
      'href',
      '/projects/p1',
    );
    expect(screen.queryByRole('button', { name: accept })).not.toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ path: '/api/v1/invitations/i1/accept' });
  });

  it('declines an invitation', async () => {
    const calls = mockFetch((call) =>
      call.method === 'POST' ? json({ ...invitation, status: 'declined' }) : page(invitation),
    );
    open();

    await userEvent.click(
      await screen.findByRole('button', { name: 'Decline invitation to Learning' }),
    );

    expect(await screen.findByText(/declined/)).toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ path: '/api/v1/invitations/i1/decline' });
  });

  it('shows a conflict and reloads the list', async () => {
    let current = invitation;
    mockFetch((call) => {
      if (call.method === 'GET') return page(current);
      current = { ...invitation, status: 'cancelled' };
      return apiError(409, 'conflict', "The invitation isn't pending.");
    });
    open();

    await userEvent.click(await screen.findByRole('button', { name: accept }));

    expect(await screen.findByText(/cancelled/)).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent("The invitation isn't pending.");
    expect(screen.queryByRole('button', { name: accept })).not.toBeInTheDocument();
  });
});
