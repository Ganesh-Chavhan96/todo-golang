import { useCallback, useEffect, useState } from 'react';
import { useParams } from 'react-router';
import { listActivity } from '../../api/activity.ts';
import { ApiError } from '../../api/errors.ts';
import { listProjectInvitations } from '../../api/invitations.ts';
import { listAllMembers } from '../../api/projects.ts';
import type { Project } from '../../api/types.ts';
import { ListStatus } from '../../components/ListStatus.tsx';
import { usePagedList } from '../../components/usePagedList.ts';
import { ProjectShell } from '../projects/ProjectShell.tsx';
import { formatActivity } from './format.ts';

/**
 * Display names by user ID: the members, and for the owner also the invitees,
 * who include former members. Names are optional, so failures are only logged.
 * A new version loads them again.
 */
function useNames({ id, role }: Project, version: number): ReadonlyMap<string, string> {
  const [names, setNames] = useState<ReadonlyMap<string, string>>(new Map());
  useEffect(() => {
    const add = (users: { id: string; display_name: string }[]) =>
      setNames(
        (current) =>
          new Map([...current, ...users.map((user) => [user.id, user.display_name] as const)]),
      );
    const failed = (error: unknown) => console.warn("Couldn't load names", error);
    listAllMembers(id).then((members) => add(members.map((member) => member.user)), failed);
    if (role === 'owner') {
      listProjectInvitations(id, undefined, 100).then(
        (page) => add(page.items.map((invitation) => invitation.invitee)),
        failed,
      );
    }
  }, [id, role, version]);
  return names;
}

function Feed({ project }: { project: Project }) {
  const fetchPage = useCallback(
    async (cursor?: string) => {
      const page = await listActivity(project.id, cursor);
      return { ...page, items: page.items.map((event) => ({ ...event, id: event.event_id })) };
    },
    [project.id],
  );
  const events = usePagedList(fetchPage);
  const [version, setVersion] = useState(0);
  const names = useNames(project, version);
  const refresh = () => {
    events.reload();
    setVersion((current) => current + 1);
  };

  // The project loaded, so a 404 here means that it has since been moved to the
  // trash or that the user is no longer a member.
  if (events.error instanceof ApiError && events.error.status === 404) {
    return <p>Activity is not available. You may no longer have access to this project.</p>;
  }
  return (
    <>
      <p>
        <button type="button" onClick={refresh} disabled={events.loading}>
          Refresh
        </button>
      </p>
      <ol className="list">
        {events.items.map((event) => (
          <li key={event.id} className="panel">
            {formatActivity(event, names)}
            <p className="meta">
              <time dateTime={event.occurred_at}>
                {new Date(event.occurred_at).toLocaleString()}
              </time>
            </p>
          </li>
        ))}
      </ol>
      <ListStatus list={events} empty="No activity yet." />
    </>
  );
}

export function ActivityPage() {
  const { projectId = '' } = useParams();
  return (
    <ProjectShell
      key={projectId}
      projectId={projectId}
      title={(project) => `Activity in ${project.name}`}
    >
      {(project) => <Feed project={project} />}
    </ProjectShell>
  );
}
