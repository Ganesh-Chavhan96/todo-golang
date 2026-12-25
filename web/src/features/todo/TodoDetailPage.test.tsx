import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router';
import { describe, expect, it } from 'vitest';
import type { Todo } from '../../api/types.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { TodoDetailPage } from './TodoDetailPage.tsx';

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

describe('todo detail', () => {
  it('reloads and tells the user when the version is stale', async () => {
    let current = todo;
    const calls = mockFetch((call) => {
      if (call.method === 'PATCH') {
        current = { ...todo, title: 'Learn Go well', version: 4 };
        return apiError(409, 'conflict', 'The resource was changed.');
      }
      if (call.path === '/api/v1/todos/t1') return json(current);
      return json({ items: [], next_cursor: null });
    });
    render(
      <MemoryRouter initialEntries={['/todos/t1']}>
        <Routes>
          <Route path="/todos/:todoId" element={<TodoDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    const user = userEvent.setup();
    const title = await screen.findByLabelText('Title');

    await user.clear(title);
    await user.type(title, 'Learn Rust');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByText(/changed by someone else/)).toBeInTheDocument();
    expect(screen.getByLabelText('Title')).toHaveValue('Learn Go well');
    expect(calls.find((call) => call.method === 'PATCH')?.body).toEqual({
      version: 3,
      title: 'Learn Rust',
    });
  });

  it('moves the todo to trash and goes back to the board', async () => {
    const calls = mockFetch((call) => {
      if (call.method === 'DELETE') return new Response(null, { status: 204 });
      if (call.path === '/api/v1/todos/t1') return json(todo);
      return json({ items: [], next_cursor: null });
    });
    renderAt('/todos/t1', '/todos/:todoId', <TodoDetailPage />);

    await userEvent.click(await screen.findByRole('button', { name: 'Move to trash' }));

    expect(await screen.findByText('Another screen')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'DELETE')).toBe(true);
  });
});
