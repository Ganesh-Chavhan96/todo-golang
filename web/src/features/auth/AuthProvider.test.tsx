import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { getRefreshToken } from '../../api/session.ts';
import { App } from '../../App.tsx';
import { apiError, json, mockFetch, tokens } from '../../test/http.ts';

/** Opens the app as after a reload: only the refresh token is left. */
function reload() {
  sessionStorage.setItem('todo.refresh_token', 'refresh-1');
  render(
    <MemoryRouter>
      <App />
    </MemoryRouter>,
  );
}

describe('session restore', () => {
  it('offers a retry while the refresh is unavailable', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    let down = true;
    mockFetch((call) => {
      if (call.path === '/api/v1/auth/refresh') {
        return down ? apiError(503, 'unavailable', 'Unavailable.') : json(tokens(2));
      }
      if (call.path === '/api/v1/auth/me') return json({ display_name: 'Asha' });
      return json({ items: [], next_cursor: null });
    });
    reload();

    expect(await screen.findByRole('alert')).toHaveTextContent('temporarily unavailable');
    expect(getRefreshToken()).toBe('refresh-1');

    down = false;
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByRole('heading', { name: 'Your projects' })).toBeInTheDocument();
    expect(getRefreshToken()).toBe('refresh-2');
  });

  it('shows the login page when the refresh token is rejected', async () => {
    mockFetch(() => apiError(401, 'unauthenticated', 'Invalid refresh token.'));
    reload();

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument();
    expect(getRefreshToken()).toBeNull();
  });
});
