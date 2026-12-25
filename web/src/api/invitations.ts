import { request, withQuery } from './client.ts';
import type { Invitation, InvitationCreate, InvitationPage } from './types.ts';

const inbox = (id: string) => `/api/v1/invitations/${encodeURIComponent(id)}`;
const ofProject = (projectId: string) =>
  `/api/v1/projects/${encodeURIComponent(projectId)}/invitations`;

export function listMyInvitations(cursor?: string): Promise<InvitationPage> {
  return request<InvitationPage>(withQuery('/api/v1/invitations', { cursor }));
}

export function acceptInvitation(id: string): Promise<Invitation> {
  return request<Invitation>(`${inbox(id)}/accept`, { method: 'POST' });
}

export function declineInvitation(id: string): Promise<Invitation> {
  return request<Invitation>(`${inbox(id)}/decline`, { method: 'POST' });
}

export function listProjectInvitations(
  projectId: string,
  cursor?: string,
  limit?: number,
): Promise<InvitationPage> {
  return request<InvitationPage>(withQuery(ofProject(projectId), { cursor, limit }));
}

export function createInvitation(projectId: string, body: InvitationCreate): Promise<Invitation> {
  return request<Invitation>(ofProject(projectId), { method: 'POST', body });
}

export function cancelInvitation(projectId: string, id: string): Promise<undefined> {
  return request<undefined>(`${ofProject(projectId)}/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}
