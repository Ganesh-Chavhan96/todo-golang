import { useCallback } from 'react';
import { useParams } from 'react-router';
import { listTrashedTodos, purgeTodo, restoreTodo } from '../../api/trash.ts';
import type { Project } from '../../api/types.ts';
import { usePagedList } from '../../components/usePagedList.ts';
import { ProjectShell } from '../projects/ProjectShell.tsx';
import { TrashList } from './TrashList.tsx';

function TrashedTodos({ project }: { project: Project }) {
  const fetchPage = useCallback(
    (cursor?: string) => listTrashedTodos(project.id, cursor),
    [project.id],
  );
  const todos = usePagedList(fetchPage);
  return (
    <TrashList
      list={todos}
      describe={(todo) => ({
        name: todo.title,
        deletedAt: todo.deleted_at,
        canManage: project.role === 'owner',
      })}
      restore={restoreTodo}
      purge={purgeTodo}
      empty="The trash is empty."
    />
  );
}

export function ProjectTrashPage() {
  const { projectId = '' } = useParams();
  return (
    <ProjectShell
      key={projectId}
      projectId={projectId}
      title={(project) => `Trash of ${project.name}`}
    >
      {(project) => <TrashedTodos project={project} />}
    </ProjectShell>
  );
}
