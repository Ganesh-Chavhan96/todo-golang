import { request, withQuery } from './client.ts';
import type { Project, Todo, TrashedProjectPage, TrashedTodoPage } from './types.ts';

const todoPath = (id: string) => `/api/v1/trash/todos/${encodeURIComponent(id)}`;
const projectPath = (id: string) => `/api/v1/trash/projects/${encodeURIComponent(id)}`;

export function listTrashedTodos(projectId: string, cursor?: string): Promise<TrashedTodoPage> {
  const path = `/api/v1/projects/${encodeURIComponent(projectId)}/trash`;
  return request<TrashedTodoPage>(withQuery(path, { cursor }));
}

export function restoreTodo(id: string): Promise<Todo> {
  return request<Todo>(`${todoPath(id)}/restore`, { method: 'POST' });
}

export function purgeTodo(id: string): Promise<undefined> {
  return request<undefined>(todoPath(id), { method: 'DELETE' });
}

export function listTrashedProjects(cursor?: string): Promise<TrashedProjectPage> {
  return request<TrashedProjectPage>(withQuery('/api/v1/trash/projects', { cursor }));
}

export function restoreProject(id: string): Promise<Project> {
  return request<Project>(`${projectPath(id)}/restore`, { method: 'POST' });
}

export function purgeProject(id: string): Promise<undefined> {
  return request<undefined>(projectPath(id), { method: 'DELETE' });
}
