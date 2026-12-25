import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Project } from '../../api/types.ts';
import { project } from '../../test/data.ts';
import { apiError, json, mockFetch } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { ProjectTrashPage } from './ProjectTrashPage.tsx';
import { TrashedProjectsPage } from './TrashedProjectsPage.tsx';

const deletion = { deleted_at: '2026-12-24T12:00:00Z', deleted_by: 'u1' };
const todo = { id: 't1', title: 'Old todo', ...deletion };

function todoServer(role: Project['role'], change = () => new Response(null, { status: 204 })) {
  return mockFetch((call) => {
    if (call.method !== 'GET') return change();
    if (call.path === '/api/v1/projects/p1') return json({ ...project, role });
    return json({ items: [todo], next_cursor: null });
  });
}

const openTodos = () =>
  renderAt('/projects/p1/trash', '/projects/:projectId/trash', <ProjectTrashPage />);
const purge = 'Delete Old todo permanently';

describe('project trash', () => {
  it('deletes permanently only after a confirmation', async () => {
    const calls = todoServer('owner');
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true);
    openTodos();
    const button = await screen.findByRole('button', { name: purge });

    await userEvent.click(button);
    expect(calls.some((call) => call.method === 'DELETE')).toBe(false);
    expect(screen.getByText('Old todo')).toBeInTheDocument();

    await userEvent.click(button);
    expect(await screen.findByText('The trash is empty.')).toBeInTheDocument();
    expect(confirm).toHaveBeenLastCalledWith(expect.stringContaining("can't be undone"));
    expect(calls.at(-1)).toMatchObject({ method: 'DELETE', path: '/api/v1/trash/todos/t1' });
  });

  it('restores a todo', async () => {
    const calls = todoServer('owner', () => json(todo));
    openTodos();

    await userEvent.click(await screen.findByRole('button', { name: 'Restore Old todo' }));

    expect(await screen.findByText('The trash is empty.')).toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ path: '/api/v1/trash/todos/t1/restore' });
  });

  it('shows a refusal', async () => {
    todoServer('owner', () => apiError(403, 'forbidden', 'Only the project owner can do this.'));
    openTodos();

    await userEvent.click(await screen.findByRole('button', { name: 'Restore Old todo' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Only the project owner');
  });

  it('hides the actions from a collaborator', async () => {
    todoServer('collaborator');
    openTodos();

    expect(await screen.findByText('Old todo')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Restore|permanently/ })).not.toBeInTheDocument();
  });
});

describe('trashed projects', () => {
  const open = () => renderAt('/trash', '/trash', <TrashedProjectsPage />);
  const trashed = { ...project, ...deletion };
  const theirs = { ...trashed, id: 'p2', name: 'Theirs', role: 'collaborator' };

  it('offers the actions only for owned projects, and restores', async () => {
    const calls = mockFetch((call) =>
      call.method === 'POST'
        ? json(project)
        : json({ items: [trashed, theirs], next_cursor: null }),
    );
    open();

    await userEvent.click(await screen.findByRole('button', { name: 'Restore Learning' }));

    expect(screen.queryByText('Learning')).not.toBeInTheDocument();
    expect(screen.getByText('Theirs')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Theirs/ })).not.toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ path: '/api/v1/trash/projects/p1/restore' });
  });

  it('deletes permanently after a confirmation', async () => {
    const calls = mockFetch((call) =>
      call.method === 'DELETE'
        ? new Response(null, { status: 204 })
        : json({ items: [trashed], next_cursor: null }),
    );
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    open();

    await userEvent.click(
      await screen.findByRole('button', { name: 'Delete Learning permanently' }),
    );

    expect(await screen.findByText('No trashed projects.')).toBeInTheDocument();
    expect(calls.at(-1)).toMatchObject({ path: '/api/v1/trash/projects/p1' });
  });

  it('shows a load error', async () => {
    mockFetch(() => apiError(503, 'unavailable', 'The service is temporarily unavailable.'));
    open();

    expect(await screen.findByRole('alert')).toHaveTextContent('temporarily unavailable');
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });
});
