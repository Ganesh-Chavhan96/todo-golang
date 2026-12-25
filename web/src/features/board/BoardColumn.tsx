import { useDroppable } from '@dnd-kit/core';
import { SortableContext, verticalListSortingStrategy } from '@dnd-kit/sortable';
import { useState, type SyntheticEvent } from 'react';
import type { TodoStatus } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { useAction } from '../../components/useAction.ts';
import { columnDropId } from './drop.ts';
import { STATUS_LABELS } from './statuses.ts';
import { TodoCard } from './TodoCard.tsx';
import type { Column } from './useBoard.ts';

interface Props {
  status: TodoStatus;
  column: Column;
  moving: boolean;
  onAdd: (status: TodoStatus, title: string) => Promise<void>;
  onLoad: (status: TodoStatus, cursor?: string) => Promise<void>;
}

export function BoardColumn({ status, column, moving, onAdd, onLoad }: Props) {
  const { items, cursor, loading, error } = column;
  const label = STATUS_LABELS[status];
  const unavailable = loading || error !== null;
  const { setNodeRef, isOver } = useDroppable({
    id: columnDropId(status),
    disabled: unavailable,
  });
  const [title, setTitle] = useState('');
  const { pending, failure, run } = useAction();

  const onSubmit = (event: SyntheticEvent) => {
    event.preventDefault();
    void run(async () => {
      await onAdd(status, title);
      setTitle('');
    });
  };

  return (
    <section
      ref={setNodeRef}
      className={isOver ? 'column over' : 'column'}
      aria-labelledby={`heading-${status}`}
    >
      <h2 id={`heading-${status}`}>{label}</h2>
      <SortableContext items={items.map((todo) => todo.id)} strategy={verticalListSortingStrategy}>
        <ul className="list">
          {items.map((todo) => (
            <TodoCard key={todo.id} todo={todo} disabled={moving} />
          ))}
        </ul>
      </SortableContext>
      {loading && <p role="status">Loading…</p>}
      {!unavailable && items.length === 0 && <p className="meta">No todos.</p>}
      <ErrorMessage error={error} />
      {error !== null && (
        <button type="button" onClick={() => void onLoad(status, cursor ?? undefined)}>
          Retry
        </button>
      )}
      {cursor !== null && !unavailable && (
        <button type="button" onClick={() => void onLoad(status, cursor)}>
          Load more
        </button>
      )}
      <form onSubmit={onSubmit}>
        <label>
          New todo in {label}
          <input
            required
            pattern=".*\S.*"
            maxLength={200}
            value={title}
            onChange={(event) => setTitle(event.target.value)}
          />
        </label>
        <ErrorMessage error={failure?.error} />
        <button type="submit" disabled={pending}>
          Add
        </button>
      </form>
    </section>
  );
}
