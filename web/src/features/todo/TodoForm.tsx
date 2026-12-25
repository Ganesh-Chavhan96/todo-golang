import { useState, type SyntheticEvent } from 'react';
import type { Member, Priority, Todo, TodoUpdate } from '../../api/types.ts';
import { buildUpdate, toDraft, type Draft } from './draft.ts';

// A Record over the generated enum: a new priority in the spec fails the build here.
const PRIORITY_LABELS: Record<Priority, string> = { low: 'Low', medium: 'Medium', high: 'High' };

interface Props {
  todo: Todo;
  members: Member[];
  pending: boolean;
  onSave: (update: TodoUpdate) => void;
}

export function TodoForm({ todo, members, pending, onSave }: Props) {
  const [draft, setDraft] = useState<Draft>(() => toDraft(todo));
  const set = (change: Partial<Draft>) => setDraft((current) => ({ ...current, ...change }));
  const update = buildUpdate(todo, draft);
  const assigneeKnown = members.some((member) => member.user.id === draft.assignee);

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    if (update) onSave(update);
  };

  return (
    <form className="panel" onSubmit={onSubmit} aria-label="Edit todo">
      <label>
        Title
        <input
          required
          pattern=".*\S.*"
          maxLength={200}
          value={draft.title}
          onChange={(event) => set({ title: event.target.value })}
        />
      </label>
      <label>
        Description
        <textarea
          rows={5}
          maxLength={5000}
          value={draft.description}
          onChange={(event) => set({ description: event.target.value })}
        />
      </label>
      <label>
        Priority
        <select
          value={draft.priority}
          onChange={(event) => set({ priority: event.target.value as Priority })}
        >
          {Object.entries(PRIORITY_LABELS).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <label>
        Due date
        <input
          type="datetime-local"
          value={draft.due}
          onChange={(event) => set({ due: event.target.value })}
        />
      </label>
      <label>
        Assignee
        <select value={draft.assignee} onChange={(event) => set({ assignee: event.target.value })}>
          <option value="">Unassigned</option>
          {draft.assignee !== '' && !assigneeKnown && (
            <option value={draft.assignee}>Unknown member</option>
          )}
          {members.map(({ user }) => (
            <option key={user.id} value={user.id}>
              {user.display_name} ({user.username})
            </option>
          ))}
        </select>
      </label>
      <button type="submit" disabled={pending || update === null}>
        Save
      </button>
    </form>
  );
}
