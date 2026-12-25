import { useCallback, useState, type SyntheticEvent } from 'react';
import { isStale } from '../../api/errors.ts';
import {
  cancelInvitation,
  createInvitation,
  listProjectInvitations,
} from '../../api/invitations.ts';
import type { Invitation } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { focusMainHeading } from '../../components/focus.ts';
import { ListStatus } from '../../components/ListStatus.tsx';
import { useAction } from '../../components/useAction.ts';
import { usePagedList } from '../../components/usePagedList.ts';

/** Invite form and invitations of a project. Owner only. */
export function ProjectInvitations({ projectId }: { projectId: string }) {
  const fetchPage = useCallback(
    (cursor?: string) => listProjectInvitations(projectId, cursor),
    [projectId],
  );
  const invitations = usePagedList(fetchPage);
  const invite = useAction();
  const cancel = useAction();
  const [identifier, setIdentifier] = useState('');

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    void invite.run(async () => {
      const created = await createInvitation(projectId, { identifier: identifier.trim() });
      // The list is newest first.
      invitations.setItems((current) => [created, ...current]);
      setIdentifier('');
    });
  };

  const onCancel = (invitation: Invitation) =>
    void cancel.run(async () => {
      try {
        await cancelInvitation(projectId, invitation.id);
        invitations.setItems((current) =>
          current.map((item) =>
            item.id === invitation.id ? { ...item, status: 'cancelled' } : item,
          ),
        );
        focusMainHeading();
      } catch (error) {
        if (isStale(error)) invitations.reload();
        throw error;
      }
    });

  return (
    <section className="panel" aria-labelledby="invitations-heading">
      <h2 id="invitations-heading">Invitations</h2>
      <form onSubmit={onSubmit}>
        <label>
          Email or username
          <input
            required
            minLength={3}
            maxLength={254}
            value={identifier}
            onChange={(event) => setIdentifier(event.target.value)}
          />
        </label>
        <ErrorMessage error={invite.failure?.error} />
        <button type="submit" disabled={invite.pending}>
          Send invitation
        </button>
      </form>
      <ErrorMessage error={cancel.failure?.error} />
      <ul className="list">
        {invitations.items.map((invitation) => (
          <li key={invitation.id} className="row">
            <span>
              {invitation.invitee.display_name} <span className="meta">{invitation.status}</span>
            </span>
            {invitation.status === 'pending' && (
              <button
                type="button"
                aria-label={`Cancel invitation for ${invitation.invitee.display_name}`}
                disabled={cancel.pending}
                onClick={() => onCancel(invitation)}
              >
                Cancel
              </button>
            )}
          </li>
        ))}
      </ul>
      <ListStatus list={invitations} empty="No invitations yet." />
    </section>
  );
}
