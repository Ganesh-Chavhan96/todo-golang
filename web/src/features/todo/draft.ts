import type { Priority, Todo, TodoUpdate } from '../../api/types.ts';

/** The values of the edit form. */
export interface Draft {
  title: string;
  description: string;
  priority: Priority;
  /** A datetime-local value in the browser's time zone, or "" for none. */
  due: string;
  /** A user ID, or "" for unassigned. */
  assignee: string;
}

const pad = (value: number) => String(value).padStart(2, '0');

export function toLocalInput(utc: string | null | undefined): string {
  if (!utc) return '';
  const d = new Date(utc);
  const date = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  return `${date}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function toDraft(todo: Todo): Draft {
  return {
    title: todo.title,
    description: todo.description,
    priority: todo.priority,
    due: toLocalInput(todo.due_date),
    assignee: todo.assignee_id ?? '',
  };
}

/** The PATCH body with only the changed fields, or null if nothing changed. */
export function buildUpdate(todo: Todo, draft: Draft): TodoUpdate | null {
  const before = toDraft(todo);
  const update: TodoUpdate = { version: todo.version };
  if (draft.title.trim() !== before.title) update.title = draft.title.trim();
  if (draft.description !== before.description) update.description = draft.description;
  if (draft.priority !== before.priority) update.priority = draft.priority;
  if (draft.due !== before.due) {
    update.due_date = draft.due === '' ? null : new Date(draft.due).toISOString();
  }
  if (draft.assignee !== before.assignee) update.assignee_id = draft.assignee || null;
  return Object.keys(update).length > 1 ? update : null;
}
