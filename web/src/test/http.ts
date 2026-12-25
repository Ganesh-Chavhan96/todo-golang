// A mocked fetch for the unit tests.
import { vi } from 'vitest';
import type { ErrorCode, FieldIssue, TokenResponse } from '../api/types.ts';

export interface Call {
  method: string;
  path: string;
  authorization: string | null;
  body: unknown;
}

export function mockFetch(handler: (call: Call) => Response | Promise<Response>) {
  const calls: Call[] = [];
  vi.stubGlobal('fetch', async (path: string, init: RequestInit = {}) => {
    const call: Call = {
      method: init.method ?? 'GET',
      path,
      authorization: new Headers(init.headers).get('Authorization'),
      body: typeof init.body === 'string' ? (JSON.parse(init.body) as unknown) : undefined,
    };
    calls.push(call);
    return handler(call);
  });
  return calls;
}

export const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });

export const apiError = (
  status: number,
  code: ErrorCode,
  message: string,
  details: FieldIssue[] = [],
  headers: Record<string, string> = {},
) => json({ error: { code, message, request_id: 'req-1', details } }, status, headers);

export const tokens = (n: number): TokenResponse => ({
  access_token: `access-${n}`,
  token_type: 'Bearer',
  expires_in: 900,
  refresh_token: `refresh-${n}`,
  refresh_expires_in: 604800,
});
