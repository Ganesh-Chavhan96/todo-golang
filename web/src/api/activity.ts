import { request, withQuery } from './client.ts';
import type { ActivityPage } from './types.ts';

export function listActivity(projectId: string, cursor?: string): Promise<ActivityPage> {
  const path = `/api/v1/projects/${encodeURIComponent(projectId)}/activity`;
  return request<ActivityPage>(withQuery(path, { cursor }));
}
