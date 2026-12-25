import { useState, type SyntheticEvent } from 'react';
import { Link, Navigate, useLocation } from 'react-router';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { PageHeading } from '../../components/PageHeading.tsx';
import { useAction } from '../../components/useAction.ts';
import { useAuth } from './auth-context.ts';

export interface LoginState {
  from?: string;
  registered?: string;
}

export function LoginPage() {
  const { status, signIn } = useAuth();
  const state = (useLocation().state ?? {}) as LoginState;
  const [identifier, setIdentifier] = useState(state.registered ?? '');
  const [password, setPassword] = useState('');
  const { pending, failure, run } = useAction();

  if (status === 'authenticated') return <Navigate to={state.from ?? '/'} replace />;

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    void run(() => signIn({ identifier: identifier.trim(), password }));
  };

  return (
    <main className="narrow">
      <PageHeading>Log in</PageHeading>
      {state.registered !== undefined && <p role="status">Account created. You can log in now.</p>}
      <form onSubmit={onSubmit}>
        <label>
          Email or username
          <input
            name="identifier"
            autoComplete="username"
            required
            value={identifier}
            onChange={(event) => setIdentifier(event.target.value)}
          />
        </label>
        <label>
          Password
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            required
            maxLength={128}
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </label>
        <ErrorMessage error={failure?.error} />
        <button type="submit" disabled={pending}>
          Log in
        </button>
      </form>
      <p>
        No account? <Link to="/register">Register</Link>
      </p>
    </main>
  );
}
