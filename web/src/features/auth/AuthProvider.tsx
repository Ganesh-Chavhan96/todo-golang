import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import * as authApi from '../../api/auth.ts';
import { getRefreshToken, onSessionEnd, refreshSession } from '../../api/session.ts';
import type { LoginRequest, User } from '../../api/types.ts';
import { AuthContext, type AuthStatus } from './auth-context.ts';

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>(() =>
    getRefreshToken() === null ? 'anonymous' : 'loading',
  );
  const [user, setUser] = useState<User | null>(null);

  const loadUser = useCallback(async () => {
    try {
      setUser(await authApi.getMe());
    } catch (error) {
      // The name in the header is optional. A lost session is handled elsewhere.
      console.warn("Couldn't load the profile", error);
    }
  }, []);

  useEffect(
    () =>
      onSessionEnd(() => {
        setUser(null);
        setStatus('anonymous');
      }),
    [],
  );

  // After a reload only the refresh token is left.
  useEffect(() => {
    if (getRefreshToken() === null) return;
    void refreshSession().then(async (refreshed) => {
      if (!refreshed) return;
      setStatus('authenticated');
      await loadUser();
    });
  }, [loadUser]);

  const signIn = useCallback(
    async (credentials: LoginRequest) => {
      await authApi.login(credentials);
      setStatus('authenticated');
      await loadUser();
    },
    [loadUser],
  );

  const value = useMemo(
    () => ({ status, user, signIn, signOut: authApi.logout }),
    [status, user, signIn],
  );

  return <AuthContext value={value}>{children}</AuthContext>;
}
