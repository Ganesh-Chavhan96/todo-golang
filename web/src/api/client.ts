import { ApiError, toApiError } from './errors.ts';
import { getAccessToken, getEpoch, refreshSession } from './session.ts';

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'DELETE';
  /** A function is read again for each attempt. */
  body?: object | (() => object);
  /** False for the endpoints that take no access token. */
  auth?: boolean;
  signal?: AbortSignal;
}

// A GET that is rate limited is repeated once if the wait is at most this long.
const MAX_AUTO_RETRY_SECONDS = 5;

async function send(path: string, options: RequestOptions): Promise<Response> {
  const { method = 'GET', body, auth = true, signal } = options;
  const headers = new Headers({ Accept: 'application/json' });
  const token = getAccessToken();
  if (auth && token !== null) headers.set('Authorization', `Bearer ${token}`);
  const init: RequestInit = { method, headers };
  if (signal) init.signal = signal;
  if (body !== undefined) {
    headers.set('Content-Type', 'application/json');
    init.body = JSON.stringify(typeof body === 'function' ? body() : body);
  }
  try {
    return await fetch(path, init);
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError({
      status: 0,
      code: 'network',
      message: "Couldn't reach the server. Check your connection.",
    });
  }
}

async function sendAuthorized(path: string, options: RequestOptions): Promise<Response> {
  const usedToken = getAccessToken();
  const usedEpoch = getEpoch();
  const response = await send(path, options);
  if (response.status !== 401 || options.auth === false || getEpoch() !== usedEpoch) {
    return response;
  }
  // Another request may have refreshed already while this one was in flight.
  const current = getAccessToken();
  const refreshed = (current !== null && current !== usedToken) || (await refreshSession());
  return refreshed ? send(path, options) : response;
}

/** Calls the API and returns the JSON body, or undefined for 204. */
export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  let response = await sendAuthorized(path, options);
  if (response.status === 429 && (options.method ?? 'GET') === 'GET') {
    const wait = Number(response.headers.get('Retry-After'));
    if (wait > 0 && wait <= MAX_AUTO_RETRY_SECONDS) {
      await new Promise((resolve) => setTimeout(resolve, wait * 1000));
      response = await sendAuthorized(path, options);
    }
  }
  if (!response.ok) throw await toApiError(response);
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

export function withQuery(
  path: string,
  query: Record<string, string | number | undefined>,
): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined) params.set(key, String(value));
  }
  const search = params.toString();
  return search === '' ? path : `${path}?${search}`;
}
