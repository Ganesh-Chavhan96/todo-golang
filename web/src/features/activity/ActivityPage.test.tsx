import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { ada, project } from '../../test/data.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { ActivityPage } from './ActivityPage.tsx';

const event = (seq: number, title: string) => ({
  event_id: `e${seq}`,
  type: 'TodoCreated',
  version: 1,
  project_id: 'p1',
  actor_id: 'u1',
  occurred_at: '2026-12-23T12:00:00Z',
  seq,
  data: { title },
});

function server(activity: (path: string) => Response) {
  return mockFetch((call) => {
    if (call.path === '/api/v1/projects/p1') return json(project);
    if (call.path.includes('/activity')) return activity(call.path);
    if (call.path.includes('/members')) {
      return json({ items: [{ user: ada, role: 'owner' }], next_cursor: null });
    }
    return json({ items: [], next_cursor: null });
  });
}

const open = () =>
  renderAt('/projects/p1/activity', '/projects/:projectId/activity', <ActivityPage />);

describe('activity feed', () => {
  it('shows the newest first and loads more with the cursor', async () => {
    server((path) =>
      path.endsWith('cursor=next')
        ? json({ items: [event(1, 'First')], next_cursor: null })
        : json({ items: [event(2, 'Second')], next_cursor: 'next' }),
    );
    open();

    expect(await screen.findByText('Ada created "Second"')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Load more' }));

    expect(await screen.findByText('Ada created "First"')).toBeInTheDocument();
    expect(screen.getAllByRole('listitem').map((item) => item.textContent)).toEqual([
      expect.stringContaining('Second'),
      expect.stringContaining('First'),
    ]);
  });

  it('says so when the feed is not available to the user', async () => {
    server(() => apiError(404, 'not_found', 'Not found.'));
    open();

    expect(await screen.findByText(/^Activity is not available\./)).toBeInTheDocument();
  });

  it('loads the names again on refresh', async () => {
    let name = 'Ada';
    mockFetch((call) => {
      if (call.path === '/api/v1/projects/p1') return json(project);
      if (call.path.includes('/activity')) {
        return json({ items: [event(1, 'First')], next_cursor: null });
      }
      if (call.path.includes('/members')) {
        const user = { ...ada, display_name: name };
        return json({ items: [{ user, role: 'owner' }], next_cursor: null });
      }
      return json({ items: [], next_cursor: null });
    });
    open();
    expect(await screen.findByText('Ada created "First"')).toBeInTheDocument();

    name = 'Countess';
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }));

    expect(await screen.findByText('Countess created "First"')).toBeInTheDocument();
  });

  it('shows another error with a retry', async () => {
    server(() => apiError(500, 'internal', 'Something broke.'));
    open();

    expect(await screen.findByRole('alert')).toHaveTextContent('Something broke.');
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });
});
