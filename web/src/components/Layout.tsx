import { NavLink, Outlet, useNavigate } from 'react-router';
import { useAuth } from '../features/auth/auth-context.ts';
import { useAction } from './useAction.ts';

export function Layout() {
  const { user, signOut } = useAuth();
  const { pending, run } = useAction();
  const navigate = useNavigate();

  const onLogout = () =>
    void run(async () => {
      // The local session ends even when the server call fails.
      await signOut().catch((error: unknown) => {
        console.warn('Logout was not confirmed by the server', error);
      });
      await navigate('/login', { replace: true });
    });

  return (
    <>
      <header className="topbar">
        <nav aria-label="Main">
          <NavLink to="/" end>
            Projects
          </NavLink>
          <NavLink to="/invitations">Invitations</NavLink>
          <NavLink to="/trash">Trashed projects</NavLink>
        </nav>
        <div>
          {user && <span>{user.display_name}</span>}
          <button type="button" onClick={onLogout} disabled={pending}>
            Log out
          </button>
        </div>
      </header>
      <main>
        <Outlet />
      </main>
    </>
  );
}
