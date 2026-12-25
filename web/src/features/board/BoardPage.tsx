import { useNavigate, useParams } from 'react-router';
import { deleteProject } from '../../api/projects.ts';
import type { Project } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { useAction } from '../../components/useAction.ts';
import { ProjectShell } from '../projects/ProjectShell.tsx';
import { Board } from './Board.tsx';

function TrashProject({ project }: { project: Project }) {
  const { pending, failure, run } = useAction();
  const navigate = useNavigate();

  const onClick = () => {
    const question = `Move "${project.name}" and its todos to trash? Pending invitations are cancelled.`;
    if (!window.confirm(question)) return;
    void run(async () => {
      await deleteProject(project.id);
      await navigate('/');
    });
  };

  return (
    <>
      <ErrorMessage error={failure?.error} />
      <button type="button" disabled={pending} onClick={onClick}>
        Move project to trash
      </button>
    </>
  );
}

export function BoardPage() {
  const { projectId = '' } = useParams();
  return (
    <ProjectShell key={projectId} projectId={projectId} title={(project) => project.name}>
      {(project) => (
        <>
          {project.description !== '' && <p>{project.description}</p>}
          <Board projectId={projectId} />
          {project.role === 'owner' && <TrashProject project={project} />}
        </>
      )}
    </ProjectShell>
  );
}
