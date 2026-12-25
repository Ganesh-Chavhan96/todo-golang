import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { Subtask } from '../../api/types.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { Subtasks } from './Subtasks.tsx';

const subtask: Subtask = {
  id: 's1',
  todo_id: 't1',
  title: 'Read the tour',
  done: false,
  position: 1024,
  created_at: '2026-12-23T12:00:00Z',
  updated_at: '2026-12-23T12:00:00Z',
};

const page = (...items: Subtask[]) => json({ items, next_cursor: null });

const open = () => render(<Subtasks todoId="t1" />);

describe('subtask panel', () => {
  it('lists the subtasks and the progress', async () => {
    mockFetch(() => page(subtask, { ...subtask, id: 's2', title: 'Write code', done: true }));
    open();

    expect(await screen.findByRole('checkbox', { name: 'Read the tour' })).not.toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Write code' })).toBeChecked();
    expect(screen.getByText('1 of 2 done')).toBeInTheDocument();
  });

  it('adds a subtask', async () => {
    const calls = mockFetch((call) =>
      call.method === 'POST' ? json({ ...subtask, id: 's2', title: 'Write code' }, 201) : page(),
    );
    open();
    const input = screen.getByLabelText('New subtask');

    await userEvent.type(input, 'Write code');
    await userEvent.click(screen.getByRole('button', { name: 'Add subtask' }));

    expect(await screen.findByRole('checkbox', { name: 'Write code' })).toBeInTheDocument();
    expect(input).toHaveValue('');
    expect(calls.find((call) => call.method === 'POST')).toMatchObject({
      path: '/api/v1/todos/t1/subtasks',
      body: { title: 'Write code' },
    });
  });

  it('toggles a subtask', async () => {
    const calls = mockFetch((call) =>
      call.method === 'PATCH' ? json({ ...subtask, done: true }) : page(subtask),
    );
    open();
    const checkbox = await screen.findByRole('checkbox', { name: 'Read the tour' });

    await userEvent.click(checkbox);

    expect(await screen.findByText('1 of 1 done')).toBeInTheDocument();
    expect(checkbox).toBeChecked();
    expect(calls.find((call) => call.method === 'PATCH')).toMatchObject({
      path: '/api/v1/subtasks/s1',
      body: { done: true },
    });
  });

  it('deletes a subtask', async () => {
    const calls = mockFetch((call) =>
      call.method === 'DELETE' ? new Response(null, { status: 204 }) : page(subtask),
    );
    open();

    await userEvent.click(
      await screen.findByRole('button', { name: 'Delete subtask Read the tour' }),
    );

    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ method: 'DELETE', path: '/api/v1/subtasks/s1' });
  });

  it('shows a load error and loads again on retry', async () => {
    let attempts = 0;
    mockFetch(() =>
      attempts++ === 0 ? apiError(500, 'internal', 'Something broke.') : page(subtask),
    );
    open();

    expect(await screen.findByRole('alert')).toHaveTextContent('Something broke.');
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByRole('checkbox', { name: 'Read the tour' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('shows a failed change and keeps the subtask as it was', async () => {
    mockFetch((call) =>
      call.method === 'PATCH' ? apiError(404, 'not_found', 'Not found.') : page(subtask),
    );
    open();
    const checkbox = await screen.findByRole('checkbox', { name: 'Read the tour' });

    await userEvent.click(checkbox);

    expect(await screen.findByRole('alert')).toHaveTextContent('Not found.');
    expect(checkbox).not.toBeChecked();
  });

  it('keeps the focus and the other controls while a checkbox saves', async () => {
    let answer: (response: Response) => void = () => {};
    const calls = mockFetch((call) =>
      call.method === 'PATCH'
        ? new Promise<Response>((resolve) => (answer = resolve))
        : page(subtask),
    );
    open();
    const checkbox = await screen.findByRole('checkbox', { name: 'Read the tour' });

    await userEvent.click(checkbox);
    await userEvent.click(checkbox);

    expect(checkbox).toBeEnabled();
    expect(checkbox).toHaveFocus();
    expect(screen.getByRole('button', { name: 'Add subtask' })).toBeEnabled();
    expect(calls.filter((call) => call.method === 'PATCH')).toHaveLength(1);

    answer(json({ ...subtask, done: true }));
    expect(await screen.findByText('1 of 1 done')).toBeInTheDocument();
    expect(checkbox).toHaveFocus();
  });
});
