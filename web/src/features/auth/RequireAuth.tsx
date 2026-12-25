import { Navigate, Outlet, useLocation } from 'react-router';
import { REFRESH_UNAVAILABLE } from '../../api/session.ts';
import { useAuth } from './auth-context.ts';

export function RequireAuth() {
  const { status, retry } = useAuth();
  const location = useLocation();
  if (status === 'loading') return <p role="status">Loading…</p>;
  if (status === 'unavailable') {
    return (
      <main className="narrow">
        <div className="error" role="alert">
          <p>{REFRESH_UNAVAILABLE}</p>
        </div>
        <button type="button" onClick={retry}>
          Retry
        </button>
      </main>
    );
  }
  if (status === 'anonymous') {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  return <Outlet />;
}
