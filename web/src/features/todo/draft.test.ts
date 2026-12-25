import { describe, expect, it } from 'vitest';
import type { Todo } from '../../api/types.ts';
import { buildUpdate, toDraft } from './draft.ts';

// Built from local time, so the tests pass in any time zone.
const due = new Date(2026, 11, 31, 9, 5).toISOString();

const todo: Todo = {
  id: 't1',
  project_id: 'p1',
  title: 'Learn Go',
  description: '',
  status: 'pending',
  priority: 'medium',
  due_date: due,
  assignee_id: 'u2',
  creator_id: 'u1',
  position: 1024,
  version: 3,
  subtask_progress: { done: 0, total: 0 },
  created_at: '2026-12-23T12:00:00Z',
  updated_at: '2026-12-23T12:00:00Z',
};

describe('todo draft', () => {
  it('shows the due date in local time and leaves it out when unchanged', () => {
    const draft = toDraft(todo);

    expect(draft.due).toBe('2026-12-31T09:05');
    expect(buildUpdate(todo, draft)).toBeNull();
  });

  it('sends a changed due date as UTC', () => {
    expect(buildUpdate(todo, { ...toDraft(todo), due: '2027-01-02T18:30' })).toEqual({
      version: 3,
      due_date: new Date(2027, 0, 2, 18, 30).toISOString(),
    });
  });

  it('sends null to clear the due date and the assignee', () => {
    expect(buildUpdate(todo, { ...toDraft(todo), due: '', assignee: '' })).toEqual({
      version: 3,
      due_date: null,
      assignee_id: null,
    });
  });
});
