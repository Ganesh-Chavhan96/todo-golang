import { useEffect, useState, type ReactNode } from 'react';
import { Link, NavLink } from 'react-router';
import { getProject } from '../../api/projects.ts';
import type { Project } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { PageHeading } from '../../components/PageHeading.tsx';

interface Props {
  projectId: string;
  title: (project: Project) => string;
  children: (project: Project) => ReactNode;
}

/** The heading and navigation shared by the screens of one project. */
export function ProjectShell({ projectId, title, children }: Props) {
  const [project, setProject] = useState<Project | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    getProject(projectId).then(setProject, setError);
  }, [projectId]);

  if (error !== null) {
    return (
      <>
        <PageHeading>Project unavailable</PageHeading>
        <ErrorMessage error={error} />
        <Link to="/">Back to your projects</Link>
      </>
    );
  }
  if (!project) return <p role="status">Loading…</p>;
  const base = `/projects/${projectId}`;
  return (
    <>
      <PageHeading>{title(project)}</PageHeading>
      <nav aria-label="Project">
        <NavLink to={base} end>
          Board
        </NavLink>
        <NavLink to={`${base}/members`}>Members</NavLink>
        <NavLink to={`${base}/activity`}>Activity</NavLink>
        <NavLink to={`${base}/trash`}>Trash</NavLink>
      </nav>
      {children(project)}
    </>
  );
}
