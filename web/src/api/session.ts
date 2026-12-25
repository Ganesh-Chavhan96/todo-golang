// Holds the tokens. The access token stays in memory. The refresh token is in
// sessionStorage, so that a reload keeps the session and closing the tab ends it.
import { ApiError, toApiError } from './errors.ts';
import type { RefreshRequest, TokenResponse } from './types.ts';

const REFRESH_KEY = 'todo.refresh_token';

let accessToken: string | null = null;
// Rises when the session starts or ends, so that a late refresh response of an
// old session is dropped.
let epoch = 0;
let inflight: Promise<boolean> | null = null;
const endListeners = new Set<() => void>();

export const getAccessToken = (): string | null => accessToken;
export const getRefreshToken = (): string | null => sessionStorage.getItem(REFRESH_KEY);
export const getEpoch = (): number => epoch;

function store(tokens: TokenResponse): void {
  accessToken = tokens.access_token;
  sessionStorage.setItem(REFRESH_KEY, tokens.refresh_token);
}

export function startSession(tokens: TokenResponse): void {
  epoch += 1;
  store(tokens);
}

export function endSession(): void {
  epoch += 1;
  accessToken = null;
  sessionStorage.removeItem(REFRESH_KEY);
  for (const listener of endListeners) listener();
}

export function onSessionEnd(listener: () => void): () => void {
  endListeners.add(listener);
  return () => endListeners.delete(listener);
}

export const REFRESH_UNAVAILABLE = 'Signing you in is temporarily unavailable. Try again.';

/**
 * Rotates the tokens. Only one request is in flight at a time, because using a
 * refresh token twice revokes its whole family. Resolves to false if there is
 * no session, or the server rejects the refresh token, which ends the session.
 * Rejects with an ApiError after any other failure, and keeps the refresh token,
 * so that the next call tries again.
 */
export function refreshSession(): Promise<boolean> {
  inflight ??= rotate().finally(() => {
    inflight = null;
  });
  return inflight;
}

async function rotate(): Promise<boolean> {
  const refreshToken = getRefreshToken();
  if (refreshToken === null) {
    endSession();
    return false;
  }
  const startedIn = epoch;
  try {
    const body: RefreshRequest = { refresh_token: refreshToken };
    const response = await fetch('/api/v1/auth/refresh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    // 400 and 401 are the only answers that condemn the token itself.
    if (response.status === 400 || response.status === 401) {
      if (epoch === startedIn) endSession();
      return false;
    }
    if (!response.ok) throw await toApiError(response);
    const tokens = (await response.json()) as TokenResponse;
    if (epoch !== startedIn) return false;
    store(tokens);
    return true;
  } catch (error) {
    if (epoch !== startedIn) return false;
    console.warn('Token refresh failed', error);
    const cause = error instanceof ApiError ? error : undefined;
    throw new ApiError({
      status: cause?.status ?? 0,
      code: cause?.code ?? 'network',
      message: REFRESH_UNAVAILABLE,
      requestId: cause?.requestId,
      retryAfter: cause?.retryAfter,
    });
  }
}
