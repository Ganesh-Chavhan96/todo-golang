import { createContext, useContext } from 'react';
import type { LoginRequest, User } from '../../api/types.ts';

/** "unavailable": there is a session, but it couldn't be restored just now. */
export type AuthStatus = 'loading' | 'anonymous' | 'authenticated' | 'unavailable';

export interface AuthContextValue {
  status: AuthStatus;
  /** Null while anonymous, and if the profile couldn't be loaded. */
  user: User | null;
  signIn: (credentials: LoginRequest) => Promise<void>;
  signOut: () => Promise<void>;
  /** Restores the session again, after "unavailable". */
  retry: () => void;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error('useAuth needs an AuthProvider');
  return value;
}
