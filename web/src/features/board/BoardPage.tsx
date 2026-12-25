import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router';
import { getProject } from '../../api/projects.ts';
import type { Project } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { Board } from './Board.tsx';

function ProjectBoard({ projectId }: { projectId: string }) {
  const [project, setProject] = useState<Project | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    getProject(projectId).then(setProject, setError);
  }, [projectId]);

  if (error !== null) {
    return (
      <>
        <h1>Project unavailable</h1>
        <ErrorMessage error={error} />
        <Link to="/">Back to your projects</Link>
      </>
    );
  }
  if (!project) return <p role="status">Loading…</p>;
  return (
    <>
      <h1>{project.name}</h1>
      {project.description !== '' && <p>{project.description}</p>}
      <Board projectId={projectId} />
    </>
  );
}

export function BoardPage() {
  const { projectId = '' } = useParams();
  return <ProjectBoard key={projectId} projectId={projectId} />;
}
