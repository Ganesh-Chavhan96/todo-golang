import { Link, Route, Routes } from 'react-router';
import { AuthProvider } from './features/auth/AuthProvider.tsx';
import { LoginPage } from './features/auth/LoginPage.tsx';
import { RegisterPage } from './features/auth/RegisterPage.tsx';
import { RequireAuth } from './features/auth/RequireAuth.tsx';
import { BoardPage } from './features/board/BoardPage.tsx';
import { ProjectListPage } from './features/projects/ProjectListPage.tsx';
import { TodoDetailPage } from './features/todo/TodoDetailPage.tsx';
import { Layout } from './components/Layout.tsx';

export function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route element={<RequireAuth />}>
          <Route element={<Layout />}>
            <Route index element={<ProjectListPage />} />
            <Route path="/projects/:projectId" element={<BoardPage />} />
            <Route path="/todos/:todoId" element={<TodoDetailPage />} />
            <Route
              path="*"
              element={
                <>
                  <h1>Page not found</h1>
                  <Link to="/">Go to your projects</Link>
                </>
              }
            />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  );
}
