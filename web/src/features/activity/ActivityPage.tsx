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
 */
function useNames({ id, role }: Project): ReadonlyMap<string, string> {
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
  }, [id, role]);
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
  const names = useNames(project);

  // The project loaded, so a 404 here means that the server has no feed.
  if (events.error instanceof ApiError && events.error.status === 404) {
    return <p>Activity isn't available yet.</p>;
  }
  return (
    <>
      <p>
        <button type="button" onClick={events.reload} disabled={events.loading}>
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
