import { request, withQuery } from './client.ts';
import type {
  Subtask,
  SubtaskCreate,
  SubtaskPage,
  SubtaskUpdate,
  Todo,
  TodoCreate,
  TodoMove,
  TodoPage,
  TodoStatus,
  TodoUpdate,
} from './types.ts';

const todoPath = (id: string) => `/api/v1/todos/${encodeURIComponent(id)}`;
const subtaskPath = (id: string) => `/api/v1/subtasks/${encodeURIComponent(id)}`;
const projectTodos = (projectId: string) =>
  `/api/v1/projects/${encodeURIComponent(projectId)}/todos`;

export function listTodos(
  projectId: string,
  status: TodoStatus,
  cursor?: string,
): Promise<TodoPage> {
  return request<TodoPage>(
    withQuery(projectTodos(projectId), { status, sort: 'position', cursor }),
  );
}

export function createTodo(projectId: string, body: TodoCreate): Promise<Todo> {
  return request<Todo>(projectTodos(projectId), { method: 'POST', body });
}

export function getTodo(id: string): Promise<Todo> {
  return request<Todo>(todoPath(id));
}

export function updateTodo(id: string, body: TodoUpdate): Promise<Todo> {
  return request<Todo>(todoPath(id), { method: 'PATCH', body });
}

export function moveTodo(id: string, body: TodoMove): Promise<Todo> {
  return request<Todo>(`${todoPath(id)}/move`, { method: 'POST', body });
}

export function deleteTodo(id: string): Promise<undefined> {
  return request<undefined>(todoPath(id), { method: 'DELETE' });
}

export function listSubtasks(todoId: string, cursor?: string): Promise<SubtaskPage> {
  return request<SubtaskPage>(withQuery(`${todoPath(todoId)}/subtasks`, { cursor }));
}

export function createSubtask(todoId: string, body: SubtaskCreate): Promise<Subtask> {
  return request<Subtask>(`${todoPath(todoId)}/subtasks`, { method: 'POST', body });
}

export function updateSubtask(id: string, body: SubtaskUpdate): Promise<Subtask> {
  return request<Subtask>(subtaskPath(id), { method: 'PATCH', body });
}

export function deleteSubtask(id: string): Promise<undefined> {
  return request<undefined>(subtaskPath(id), { method: 'DELETE' });
}
