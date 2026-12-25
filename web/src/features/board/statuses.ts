import type { TodoStatus } from '../../api/types.ts';

// A Record over the generated enum: a new status in the spec fails the build here.
export const STATUS_LABELS: Record<TodoStatus, string> = {
  pending: 'Pending',
  in_progress: 'In progress',
  done: 'Done',
};

/** Column order. */
export const STATUSES = Object.keys(STATUS_LABELS) as TodoStatus[];
