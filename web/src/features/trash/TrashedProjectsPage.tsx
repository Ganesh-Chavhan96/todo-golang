import { listTrashedProjects, purgeProject, restoreProject } from '../../api/trash.ts';
import { PageHeading } from '../../components/PageHeading.tsx';
import { usePagedList } from '../../components/usePagedList.ts';
import { TrashList } from './TrashList.tsx';

export function TrashedProjectsPage() {
  const projects = usePagedList(listTrashedProjects);
  return (
    <>
      <PageHeading>Trashed projects</PageHeading>
      <TrashList
        list={projects}
        describe={(project) => ({
          name: project.name,
          deletedAt: project.deleted_at,
          canManage: project.role === 'owner',
        })}
        restore={restoreProject}
        purge={purgeProject}
        empty="No trashed projects."
      />
    </>
  );
}
