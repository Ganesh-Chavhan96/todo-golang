import { request, withQuery } from './client.ts';
import type { Member, MemberPage, Project, ProjectCreate, ProjectPage } from './types.ts';

const path = (id: string) => `/api/v1/projects/${encodeURIComponent(id)}`;

export function listProjects(cursor?: string): Promise<ProjectPage> {
  return request<ProjectPage>(withQuery('/api/v1/projects', { cursor }));
}

export function createProject(body: ProjectCreate): Promise<Project> {
  return request<Project>('/api/v1/projects', { method: 'POST', body });
}

export function getProject(id: string): Promise<Project> {
  return request<Project>(path(id));
}

export function deleteProject(id: string): Promise<undefined> {
  return request<undefined>(path(id), { method: 'DELETE' });
}

export function listMembers(projectId: string, cursor?: string): Promise<MemberPage> {
  return request<MemberPage>(withQuery(`${path(projectId)}/members`, { cursor }));
}

export function removeMember(projectId: string, userId: string): Promise<undefined> {
  return request<undefined>(`${path(projectId)}/members/${encodeURIComponent(userId)}`, {
    method: 'DELETE',
  });
}

export function leaveProject(projectId: string): Promise<undefined> {
  return request<undefined>(`${path(projectId)}/leave`, { method: 'POST' });
}

export async function listAllMembers(projectId: string): Promise<Member[]> {
  const members: Member[] = [];
  let cursor: string | undefined;
  do {
    const page = await request<MemberPage>(
      withQuery(`${path(projectId)}/members`, { cursor, limit: 100 }),
    );
    members.push(...page.items);
    cursor = page.next_cursor ?? undefined;
  } while (cursor);
  return members;
}
