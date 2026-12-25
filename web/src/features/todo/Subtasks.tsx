import { useCallback, useState, type SyntheticEvent } from 'react';
import { mergePage } from '../../api/pages.ts';
import { createSubtask, deleteSubtask, listSubtasks, updateSubtask } from '../../api/todos.ts';
import type { Subtask } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { useAction } from '../../components/useAction.ts';
import { usePagedList } from '../../components/usePagedList.ts';

export function Subtasks({ todoId }: { todoId: string }) {
  const fetchPage = useCallback((cursor?: string) => listSubtasks(todoId, cursor), [todoId]);
  const { items, setItems, loading, error, hasMore, loadMore, retry } = usePagedList(fetchPage);
  const { pending, failure, run } = useAction();
  const [title, setTitle] = useState('');
  const done = items.filter((item) => item.done).length;

  const onAdd = (event: SyntheticEvent) => {
    event.preventDefault();
    void run(async () => {
      const created = await createSubtask(todoId, { title });
      setItems((current) => mergePage(current, [created]));
      setTitle('');
    });
  };

  const toggle = (subtask: Subtask) =>
    void run(async () => {
      const saved = await updateSubtask(subtask.id, { done: !subtask.done });
      setItems((current) => current.map((item) => (item.id === saved.id ? saved : item)));
    });

  const remove = (subtask: Subtask) =>
    void run(async () => {
      await deleteSubtask(subtask.id);
      setItems((current) => current.filter((item) => item.id !== subtask.id));
    });

  return (
    <section className="panel" aria-labelledby="subtasks-heading">
      <h2 id="subtasks-heading">Subtasks</h2>
      {!hasMore && items.length > 0 && (
        <p className="meta">
          {done} of {items.length} done
        </p>
      )}
      <ul className="list">
        {items.map((subtask) => (
          <li key={subtask.id} className="subtask">
            <label>
              <input
                type="checkbox"
                checked={subtask.done}
                disabled={pending}
                onChange={() => toggle(subtask)}
              />
              <span className={subtask.done ? 'done' : undefined}>{subtask.title}</span>
            </label>
            <button
              type="button"
              aria-label={`Delete subtask ${subtask.title}`}
              disabled={pending}
              onClick={() => remove(subtask)}
            >
              Delete
            </button>
          </li>
        ))}
      </ul>
      {loading && <p role="status">Loading…</p>}
      <ErrorMessage error={error} />
      {error !== null && (
        <button type="button" onClick={retry}>
          Retry
        </button>
      )}
      {hasMore && !loading && (
        <button type="button" onClick={loadMore}>
          Load more
        </button>
      )}
      <form onSubmit={onAdd}>
        <label>
          New subtask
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
          Add subtask
        </button>
      </form>
    </section>
  );
}
