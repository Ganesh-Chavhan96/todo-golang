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
