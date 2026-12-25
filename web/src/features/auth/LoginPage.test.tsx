import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { getAccessToken, getRefreshToken } from '../../api/session.ts';
import { App } from '../../App.tsx';
import { apiError, json, mockFetch, tokens } from '../../test/http.ts';

const open = () =>
  render(
    <MemoryRouter initialEntries={['/login']}>
      <App />
    </MemoryRouter>,
  );

async function submit(identifier: string, password: string) {
  const user = userEvent.setup();
  await user.type(screen.getByLabelText('Email or username'), identifier);
  await user.type(screen.getByLabelText('Password'), password);
  await user.click(screen.getByRole('button', { name: 'Log in' }));
}

describe('login form', () => {
  it('logs in and shows the projects', async () => {
    const calls = mockFetch((call) => {
      if (call.path === '/api/v1/auth/login') return json(tokens(1));
      if (call.path === '/api/v1/auth/me') return json({ display_name: 'Asha' });
      return json({ items: [], next_cursor: null });
    });
    open();

    await submit('asha', 'correct-horse-battery');

    expect(await screen.findByRole('heading', { name: 'Your projects' })).toBeInTheDocument();
    expect(calls[0]).toMatchObject({
      method: 'POST',
      body: { identifier: 'asha', password: 'correct-horse-battery' },
      authorization: null,
    });
    expect(getAccessToken()).toBe('access-1');
    expect(getRefreshToken()).toBe('refresh-1');
  });

  it('shows the error of a wrong password without refreshing', async () => {
    const calls = mockFetch(() => apiError(401, 'unauthenticated', 'invalid credentials'));
    open();

    await submit('asha', 'wrong');

    expect(await screen.findByRole('alert')).toHaveTextContent('invalid credentials');
    expect(calls).toHaveLength(1);
  });
});
