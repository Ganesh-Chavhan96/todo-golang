import { useState } from 'react';
import { Link } from 'react-router';
import { isStale } from '../../api/errors.ts';
import { acceptInvitation, declineInvitation, listMyInvitations } from '../../api/invitations.ts';
import type { Invitation } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { focusMainHeading } from '../../components/focus.ts';
import { ListStatus } from '../../components/ListStatus.tsx';
import { PageHeading } from '../../components/PageHeading.tsx';
import { useAction } from '../../components/useAction.ts';
import { usePagedList } from '../../components/usePagedList.ts';

export function InboxPage() {
  const invitations = usePagedList(listMyInvitations);
  const { pending, failure, run } = useAction();
  const [joined, setJoined] = useState<Invitation | null>(null);

  const respond = (invitation: Invitation, answer: typeof acceptInvitation) =>
    void run(async () => {
      setJoined(null);
      try {
        const saved = await answer(invitation.id);
        invitations.setItems((current) =>
          current.map((item) => (item.id === saved.id ? saved : item)),
        );
        if (saved.status === 'accepted') setJoined(saved);
        focusMainHeading();
      } catch (error) {
        if (isStale(error)) invitations.reload();
        throw error;
      }
    });

  return (
    <>
      <PageHeading>Invitations</PageHeading>
      {joined !== null && (
        <p className="notice" role="status">
          You joined <Link to={`/projects/${joined.project_id}`}>{joined.project_name}</Link>.
        </p>
      )}
      <ErrorMessage error={failure?.error} />
      <ul className="list">
        {invitations.items.map((invitation) => (
          <li key={invitation.id} className="panel row">
            <div>
              <strong>{invitation.project_name}</strong>
              <p className="meta">
                From {invitation.inviter.display_name} · {invitation.status}
                {invitation.status === 'pending' &&
                  ` · expires ${new Date(invitation.expires_at).toLocaleDateString()}`}
              </p>
            </div>
            {invitation.status === 'pending' && (
              <div className="actions">
                <button
                  type="button"
                  aria-label={`Accept invitation to ${invitation.project_name}`}
                  disabled={pending}
                  onClick={() => respond(invitation, acceptInvitation)}
                >
                  Accept
                </button>
                <button
                  type="button"
                  aria-label={`Decline invitation to ${invitation.project_name}`}
                  disabled={pending}
                  onClick={() => respond(invitation, declineInvitation)}
                >
                  Decline
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
      <ListStatus list={invitations} empty="You have no invitations." />
    </>
  );
}
