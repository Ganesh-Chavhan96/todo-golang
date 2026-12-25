import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { Project } from '../../api/types.ts';
import { project } from '../../test/data.ts';
import { json, mockFetch } from '../../test/http.ts';
import { renderAt } from '../../test/render.tsx';
import { BoardPage } from './BoardPage.tsx';

function server(role: Project['role']) {
  return mockFetch((call) => {
    if (call.method === 'DELETE') return new Response(null, { status: 204 });
    if (call.path === '/api/v1/projects/p1') return json({ ...project, role });
    return json({ items: [], next_cursor: null });
  });
}

const open = () => renderAt('/projects/p1', '/projects/:projectId', <BoardPage />);
const button = { name: 'Move project to trash' };

describe('project page', () => {
  it('lets the owner move the project to trash after a confirmation', async () => {
    const calls = server('owner');
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    open();

    await userEvent.click(await screen.findByRole('button', button));

    expect(await screen.findByText('Another screen')).toBeInTheDocument();
    expect(calls.some((call) => call.method === 'DELETE')).toBe(true);
  });

  it('hides it from a collaborator and names the document', async () => {
    server('collaborator');
    open();

    expect(await screen.findByRole('heading', { level: 1 })).toHaveTextContent('Learning');
    await waitFor(() => expect(document.title).toBe('Learning · Todo-Golang'));
    expect(screen.queryByRole('button', button)).not.toBeInTheDocument();
  });
});
