import type * as DndKit from '@dnd-kit/core';
import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createElement } from 'react';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { Todo } from '../../api/types.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { Board } from './Board.tsx';

// jsdom has no layout, so a drag can't be simulated. The real DndContext is
// rendered, and the test calls its drop handler.
const dnd = vi.hoisted(() => ({
  onDragEnd: undefined as ((event: DndKit.DragEndEvent) => void) | undefined,
}));
vi.mock('@dnd-kit/core', async (importOriginal) => {
  const actual = await importOriginal<typeof DndKit>();
  return {
    ...actual,
    DndContext: (props: DndKit.DndContextProps) => {
      dnd.onDragEnd = (event) => props.onDragEnd?.(event);
      return createElement(actual.DndContext, props);
    },
  };
});

const todo: Todo = {
  id: 't1',
  project_id: 'p1',
  title: 'Learn Go',
  description: '',
  status: 'pending',
  priority: 'medium',
  due_date: null,
  assignee_id: null,
  creator_id: 'u1',
  position: 1024,
  version: 3,
  subtask_progress: { done: 0, total: 0 },
  created_at: '2026-12-23T12:00:00Z',
  updated_at: '2026-12-23T12:00:00Z',
};

/**
 * A board with the given pending todos. moveResult answers the move request.
 * reloadResult, if given, answers the column loads that follow the move.
 */
async function open(
  moveResult: Promise<Response>,
  { pending = [todo], reloadResult }: { pending?: Todo[]; reloadResult?: () => Response } = {},
) {
  let moved = false;
  const calls = mockFetch((call) => {
    if (call.method === 'POST') {
      moved = true;
      return moveResult;
    }
    if (moved && reloadResult) return reloadResult();
    const items = call.path.includes('status=pending') ? pending : [];
    return json({ items, next_cursor: null });
  });
  render(
    <MemoryRouter>
      <Board projectId="p1" />
    </MemoryRouter>,
  );
  await screen.findByRole('link', { name: 'Learn Go' });
  return calls;
}

const column = (name: string) => within(screen.getByRole('region', { name }));

function dropOnDone() {
  act(() => {
    dnd.onDragEnd?.({
      active: { id: 't1', rect: { current: { translated: null } } },
      over: { id: 'column:done', rect: { top: 0, height: 0 } },
    } as unknown as DndKit.DragEndEvent);
  });
}

function deferred() {
  let resolve: (response: Response) => void = () => undefined;
  const promise = new Promise<Response>((done) => (resolve = done));
  return { promise, resolve };
}

describe('board move', () => {
  it('shows the new column at once and keeps it when the server agrees', async () => {
    const move = deferred();
    const calls = await open(move.promise);

    dropOnDone();

    // The server hasn't answered yet.
    expect(column('Done').getByRole('link', { name: 'Learn Go' })).toBeInTheDocument();
    expect(column('Pending').queryByRole('link')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Move Learn Go' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );

    await act(async () => {
      move.resolve(json({ ...todo, status: 'done', title: 'Learn Go (saved)', version: 4 }));
      await move.promise;
    });

    expect(
      await column('Done').findByRole('link', { name: 'Learn Go (saved)' }),
    ).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(calls.filter((call) => call.method === 'POST')).toEqual([
      expect.objectContaining({ path: '/api/v1/todos/t1/move', body: { status: 'done' } }),
    ]);
  });

  it.each([
    [409, 'conflict', 'The resource was changed.'],
    [404, 'not_found', 'The todo was not found.'],
    [500, 'internal', 'Something broke.'],
  ] as const)('rolls back and shows the error after %i', async (status, code, message) => {
    const move = deferred();
    await open(move.promise);

    dropOnDone();
    expect(column('Done').getByRole('link', { name: 'Learn Go' })).toBeInTheDocument();

    move.resolve(apiError(status, code, message));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      `Couldn't move "Learn Go": ${message}`,
    );
    expect(await column('Pending').findByRole('link', { name: 'Learn Go' })).toBeInTheDocument();
    expect(column('Done').queryByRole('link')).not.toBeInTheDocument();
  });

  it('restores the previous order when the reload fails too', async () => {
    const move = deferred();
    const other: Todo = { ...todo, id: 't2', title: 'Learn SQL', position: 2048 };
    await open(move.promise, {
      pending: [todo, other],
      reloadResult: () => apiError(500, 'internal', 'Reload broke.'),
    });
    const titles = () =>
      column('Pending')
        .queryAllByRole('link')
        .map((link) => link.textContent);

    dropOnDone();
    expect(titles()).toEqual(['Learn SQL']);

    move.resolve(apiError(500, 'internal', 'Move broke.'));

    // Each column reports its own failed load.
    expect(await screen.findAllByText('Reload broke.')).toHaveLength(3);
    expect(screen.getByText(`Couldn't move "Learn Go": Move broke.`)).toBeInTheDocument();
    expect(titles()).toEqual(['Learn Go', 'Learn SQL']);
    expect(column('Done').queryByRole('link')).not.toBeInTheDocument();
  });

  it('ignores a slow "Load more" that answers after a reload', async () => {
    const more = deferred();
    let moved = false;
    mockFetch((call) => {
      if (call.method === 'POST') {
        moved = true;
        return apiError(500, 'internal', 'Move broke.');
      }
      if (call.path.includes('cursor=')) return more.promise;
      if (!call.path.includes('status=pending')) return json({ items: [], next_cursor: null });
      // The reload after the failed move has no further page.
      return json({ items: [todo], next_cursor: moved ? null : 'c2' });
    });
    render(
      <MemoryRouter>
        <Board projectId="p1" />
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Load more' }));

    dropOnDone();
    expect(await screen.findByRole('alert')).toHaveTextContent('Move broke.');
    expect(await column('Pending').findByRole('link', { name: 'Learn Go' })).toBeInTheDocument();

    await act(async () => {
      more.resolve(
        json({ items: [{ ...todo, id: 't2', title: 'Stale todo' }], next_cursor: 'c3' }),
      );
      await more.promise;
    });

    expect(screen.queryByRole('link', { name: 'Stale todo' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
  });
});
