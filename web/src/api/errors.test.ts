import { describe, expect, it, vi } from 'vitest';
import { apiError } from '../test/http.ts';
import { request } from './client.ts';
import { ApiError, errorMessage, toApiError } from './errors.ts';

describe('toApiError', () => {
  it('maps the error body', async () => {
    const details = [{ field: 'title', issue: 'must be 1 to 200 characters' }];

    const error = await toApiError(
      apiError(400, 'validation_failed', 'The request is invalid.', details),
    );

    expect(error).toMatchObject({
      status: 400,
      code: 'validation_failed',
      message: 'The request is invalid.',
      requestId: 'req-1',
      details,
    });
  });

  it('reads Retry-After on 429', async () => {
    const error = await toApiError(
      apiError(429, 'rate_limited', 'Too many requests.', [], { 'Retry-After': '12' }),
    );

    expect(error.retryAfter).toBe(12);
    expect(errorMessage(error)).toBe('Too many requests. Try again in 12 seconds.');
  });

  it('copes with a response that is not JSON, such as from the proxy', async () => {
    const error = await toApiError(new Response('404 page not found', { status: 404 }));

    expect(error).toMatchObject({ status: 404, code: 'unknown', details: [] });
    expect(error.message).toBe('The request failed with status 404.');
  });

  it('maps a failed fetch to a network error', async () => {
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('Failed to fetch')));

    const failure = request('/a');

    await expect(failure).rejects.toBeInstanceOf(ApiError);
    await expect(failure).rejects.toMatchObject({ status: 0, code: 'network' });
  });

  it('hides the text of unexpected errors', () => {
    expect(errorMessage(new TypeError('boom'))).toBe('Something went wrong.');
  });
});
