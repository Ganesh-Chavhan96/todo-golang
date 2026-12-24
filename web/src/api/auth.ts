import { request } from './client.ts';
import { endSession, getRefreshToken, startSession } from './session.ts';
import type { LoginRequest, RegisterRequest, TokenResponse, User } from './types.ts';

export async function login(body: LoginRequest): Promise<void> {
  const tokens = await request<TokenResponse>('/api/v1/auth/login', {
    method: 'POST',
    body,
    auth: false,
  });
  startSession(tokens);
}

export function register(body: RegisterRequest): Promise<User> {
  return request<User>('/api/v1/auth/register', { method: 'POST', body, auth: false });
}

export function getMe(): Promise<User> {
  return request<User>('/api/v1/auth/me');
}

/** Ends the local session even if the server can't be told. */
export async function logout(): Promise<void> {
  try {
    await request<undefined>('/api/v1/auth/logout', {
      method: 'POST',
      // Read per attempt: a refresh before the retry rotates the token.
      body: () => ({ refresh_token: getRefreshToken() ?? '' }),
    });
  } finally {
    endSession();
  }
}
