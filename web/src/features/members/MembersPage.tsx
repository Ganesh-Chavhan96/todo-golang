import { useCallback } from 'react';
import { useNavigate, useParams } from 'react-router';
import { isStale } from '../../api/errors.ts';
import { leaveProject, listMembers, removeMember } from '../../api/projects.ts';
import type { Member, Project } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { focusMainHeading } from '../../components/focus.ts';
import { ListStatus } from '../../components/ListStatus.tsx';
import { useAction } from '../../components/useAction.ts';
import { usePagedList } from '../../components/usePagedList.ts';
import { ProjectShell } from '../projects/ProjectShell.tsx';
import { ProjectInvitations } from './ProjectInvitations.tsx';

function Members({ project }: { project: Project }) {
  const fetchPage = useCallback(
    async (cursor?: string) => {
      const page = await listMembers(project.id, cursor);
      return { ...page, items: page.items.map((member) => ({ ...member, id: member.user.id })) };
    },
    [project.id],
  );
  const members = usePagedList(fetchPage);
  const { pending, failure, run } = useAction();
  const navigate = useNavigate();
  const isOwner = project.role === 'owner';

  const remove = ({ user }: Member) => {
    const question = `Remove ${user.display_name} from "${project.name}"? Their todos become unassigned.`;
    if (!window.confirm(question)) return;
    void run(async () => {
      try {
        await removeMember(project.id, user.id);
        members.setItems((current) => current.filter((item) => item.id !== user.id));
        focusMainHeading();
      } catch (error) {
        if (isStale(error)) members.reload();
        throw error;
      }
    });
  };

  const leave = () => {
    if (!window.confirm(`Leave "${project.name}"? You need a new invitation to come back.`)) return;
    void run(async () => {
      await leaveProject(project.id);
      await navigate('/');
    });
  };

  return (
    <>
      <ErrorMessage error={failure?.error} />
      <ul className="list">
        {members.items.map((member) => (
          <li key={member.id} className="panel row">
            <span>
              {member.user.display_name}{' '}
              <span className="meta">
                {member.user.username} · {member.role}
              </span>
            </span>
            {isOwner && member.role === 'collaborator' && (
              <button
                type="button"
                aria-label={`Remove ${member.user.display_name}`}
                disabled={pending}
                onClick={() => remove(member)}
              >
                Remove
              </button>
            )}
          </li>
        ))}
      </ul>
      <ListStatus list={members} empty="No members." />
      {isOwner ? (
        <ProjectInvitations projectId={project.id} />
      ) : (
        <button type="button" disabled={pending} onClick={leave}>
          Leave project
        </button>
      )}
    </>
  );
}

export function MembersPage() {
  const { projectId = '' } = useParams();
  return (
    <ProjectShell
      key={projectId}
      projectId={projectId}
      title={(project) => `Members of ${project.name}`}
    >
      {(project) => <Members project={project} />}
    </ProjectShell>
  );
}
