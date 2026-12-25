import { Link, Route, Routes } from 'react-router';
import { AuthProvider } from './features/auth/AuthProvider.tsx';
import { LoginPage } from './features/auth/LoginPage.tsx';
import { RegisterPage } from './features/auth/RegisterPage.tsx';
import { RequireAuth } from './features/auth/RequireAuth.tsx';
import { BoardPage } from './features/board/BoardPage.tsx';
import { ProjectListPage } from './features/projects/ProjectListPage.tsx';
import { TodoDetailPage } from './features/todo/TodoDetailPage.tsx';
import { ActivityPage } from './features/activity/ActivityPage.tsx';
import { InboxPage } from './features/invitations/InboxPage.tsx';
import { MembersPage } from './features/members/MembersPage.tsx';
import { ProjectTrashPage } from './features/trash/ProjectTrashPage.tsx';
import { TrashedProjectsPage } from './features/trash/TrashedProjectsPage.tsx';
import { PageHeading } from './components/PageHeading.tsx';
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
            <Route path="/projects/:projectId/members" element={<MembersPage />} />
            <Route path="/projects/:projectId/activity" element={<ActivityPage />} />
            <Route path="/projects/:projectId/trash" element={<ProjectTrashPage />} />
            <Route path="/invitations" element={<InboxPage />} />
            <Route path="/trash" element={<TrashedProjectsPage />} />
            <Route path="/todos/:todoId" element={<TodoDetailPage />} />
            <Route
              path="*"
              element={
                <>
                  <PageHeading>Page not found</PageHeading>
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
