import { describe, expect, it, vi } from 'vitest';
import { apiError, json, mockFetch, tokens, type Call } from '../test/http.ts';
import { logout } from './auth.ts';
import { request } from './client.ts';
import { getAccessToken, getRefreshToken, onSessionEnd, startSession } from './session.ts';

const REFRESH = '/api/v1/auth/refresh';
const unauthenticated = () => apiError(401, 'unauthenticated', 'Sign in to continue.');

/** Accepts only the token of the second session. */
const expired = (call: Call) => {
  if (call.path === REFRESH) return json(tokens(2));
  return call.authorization === 'Bearer access-2' ? json({ ok: true }) : unauthenticated();
};

describe('refresh', () => {
  it('sends one refresh for concurrent 401 responses and retries each request', async () => {
    startSession(tokens(1));
    const calls = mockFetch(expired);

    const results = await Promise.all(['/a', '/b', '/c'].map((path) => request(path)));

    expect(results).toEqual([{ ok: true }, { ok: true }, { ok: true }]);
    const refreshes = calls.filter((call) => call.path === REFRESH);
    expect(refreshes).toHaveLength(1);
    expect(refreshes[0]?.body).toEqual({ refresh_token: 'refresh-1' });
    expect(getRefreshToken()).toBe('refresh-2');
  });

  it('does not refresh again for a 401 that arrives after the refresh', async () => {
    startSession(tokens(1));
    let release: () => void = () => undefined;
    const late = new Promise<void>((resolve) => (release = resolve));
    let slowAttempts = 0;
    const calls = mockFetch(async (call) => {
      if (call.path === '/slow' && slowAttempts++ === 0) {
        await late;
        return unauthenticated();
      }
      return expired(call);
    });

    const slow = request('/slow');
    await request('/fast');
    release();

    await expect(slow).resolves.toEqual({ ok: true });
    expect(calls.filter((call) => call.path === REFRESH)).toHaveLength(1);
  });

  it('retries only once', async () => {
    startSession(tokens(1));
    const calls = mockFetch((call) =>
      call.path === REFRESH ? json(tokens(2)) : unauthenticated(),
    );

    await expect(request('/a')).rejects.toMatchObject({ status: 401 });
    expect(calls.map((call) => call.path)).toEqual(['/a', REFRESH, '/a']);
  });

  it('ends the session when the refresh token is revoked', async () => {
    startSession(tokens(1));
    const ended = vi.fn();
    const stop = onSessionEnd(ended);
    mockFetch(() => unauthenticated());

    await expect(request('/a')).rejects.toMatchObject({ status: 401 });

    expect(ended).toHaveBeenCalledTimes(1);
    expect(getAccessToken()).toBeNull();
    expect(getRefreshToken()).toBeNull();
    stop();
  });

  it.each([400, 401])('ends the session when the refresh is rejected with %i', async (status) => {
    startSession(tokens(1));
    const ended = vi.fn();
    const stop = onSessionEnd(ended);
    mockFetch((call) =>
      call.path === REFRESH
        ? apiError(status, 'unauthenticated', 'Invalid refresh token.')
        : unauthenticated(),
    );

    await expect(request('/a')).rejects.toMatchObject({ status: 401 });

    expect(ended).toHaveBeenCalledTimes(1);
    expect(getRefreshToken()).toBeNull();
    stop();
  });

  it.each([
    ['a network error', () => Promise.reject(new TypeError('Failed to fetch'))],
    ['500', () => apiError(500, 'internal', 'Internal error.')],
    ['503', () => apiError(503, 'unavailable', 'Unavailable.')],
    ['a gateway error page', () => new Response('<html>', { status: 502 })],
  ])('keeps the session when the refresh fails with %s', async (_name, failure) => {
    vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    startSession(tokens(1));
    const ended = vi.fn();
    const stop = onSessionEnd(ended);
    let down = true;
    const calls = mockFetch((call) => (call.path === REFRESH && down ? failure() : expired(call)));

    const results = await Promise.allSettled([request('/a'), request('/b')]);

    for (const result of results) {
      expect(result).toMatchObject({
        status: 'rejected',
        reason: { message: 'Signing you in is temporarily unavailable. Try again.' },
      });
    }
    expect(calls.filter((call) => call.path === REFRESH)).toHaveLength(1);
    expect(ended).not.toHaveBeenCalled();
    expect(getRefreshToken()).toBe('refresh-1');

    down = false;
    await expect(request('/a')).resolves.toEqual({ ok: true });
    expect(getRefreshToken()).toBe('refresh-2');
    stop();
  });

  it('logs out with the refresh token that is current at send time', async () => {
    startSession(tokens(1));
    const calls = mockFetch((call) => {
      if (call.path === REFRESH) return json(tokens(2));
      if (call.authorization !== 'Bearer access-2') return unauthenticated();
      return new Response(null, { status: 204 });
    });

    await logout();

    expect(calls.at(-1)?.body).toEqual({ refresh_token: 'refresh-2' });
    expect(getRefreshToken()).toBeNull();
  });
});

describe('rate limit', () => {
  it('repeats a GET once after Retry-After', async () => {
    vi.useFakeTimers();
    let attempts = 0;
    mockFetch(() =>
      attempts++ === 0
        ? apiError(429, 'rate_limited', 'Too many requests.', [], { 'Retry-After': '2' })
        : json({ ok: true }),
    );

    const result = request('/a');
    await vi.advanceTimersByTimeAsync(2000);

    await expect(result).resolves.toEqual({ ok: true });
    expect(attempts).toBe(2);
    vi.useRealTimers();
  });

  it('does not repeat a POST', async () => {
    const calls = mockFetch(() =>
      apiError(429, 'rate_limited', 'Too many requests.', [], { 'Retry-After': '2' }),
    );

    await expect(request('/a', { method: 'POST', body: {} })).rejects.toMatchObject({
      retryAfter: 2,
    });
    expect(calls).toHaveLength(1);
  });
});
