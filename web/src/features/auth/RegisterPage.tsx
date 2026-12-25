import { useState, type SyntheticEvent } from 'react';
import { Link, Navigate, useNavigate } from 'react-router';
import { register } from '../../api/auth.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { PageHeading } from '../../components/PageHeading.tsx';
import { useAction } from '../../components/useAction.ts';
import { useAuth } from './auth-context.ts';
import type { LoginState } from './LoginPage.tsx';

export function RegisterPage() {
  const { status } = useAuth();
  const navigate = useNavigate();
  const { pending, failure, run } = useAction();
  const [form, setForm] = useState({ email: '', username: '', display_name: '', password: '' });

  if (status === 'authenticated') return <Navigate to="/" replace />;

  const field = (name: keyof typeof form) => ({
    name,
    value: form[name],
    onChange: (event: { target: { value: string } }) =>
      setForm((current) => ({ ...current, [name]: event.target.value })),
  });

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    void run(async () => {
      const { display_name, ...required } = form;
      const user = await register(
        display_name.trim() === '' ? required : { ...required, display_name },
      );
      const state: LoginState = { registered: user.username };
      await navigate('/login', { state });
    });
  };

  return (
    <main className="narrow">
      <PageHeading>Register</PageHeading>
      <form onSubmit={onSubmit}>
        <label>
          Email
          <input {...field('email')} type="email" autoComplete="email" required maxLength={254} />
        </label>
        <label>
          Username (3 to 32 letters, digits or underscores)
          <input
            {...field('username')}
            autoComplete="username"
            required
            pattern="[A-Za-z0-9_]{3,32}"
          />
        </label>
        <label>
          Display name (optional)
          <input {...field('display_name')} autoComplete="name" maxLength={64} />
        </label>
        <label>
          Password (at least 8 characters)
          <input
            {...field('password')}
            type="password"
            autoComplete="new-password"
            required
            minLength={8}
            maxLength={128}
          />
        </label>
        <ErrorMessage error={failure?.error} />
        <button type="submit" disabled={pending}>
          Register
        </button>
      </form>
      <p>
        Have an account? <Link to="/login">Log in</Link>
      </p>
    </main>
  );
}
