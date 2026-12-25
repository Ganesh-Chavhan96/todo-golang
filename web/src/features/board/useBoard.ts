import { useCallback, useEffect, useRef, useState } from 'react';
import { errorMessage } from '../../api/errors.ts';
import { mergePage } from '../../api/pages.ts';
import { createTodo, listTodos, moveTodo } from '../../api/todos.ts';
import type { Todo, TodoStatus } from '../../api/types.ts';
import { computeDrop, type ColumnIds, type Drop } from './drop.ts';
import { STATUSES } from './statuses.ts';

export interface Column {
  items: Todo[];
  cursor: string | null;
  loading: boolean;
  error: unknown;
}

export type Columns = Record<TodoStatus, Column>;

const emptyColumn = (): Column => ({ items: [], cursor: null, loading: true, error: null });

export function useBoard(projectId: string) {
  const [columns, setColumns] = useState<Columns>(() => ({
    pending: emptyColumn(),
    in_progress: emptyColumn(),
    done: emptyColumn(),
  }));
  const [moving, setMoving] = useState(false);
  const [moveError, setMoveError] = useState<string | null>(null);

  const patch = useCallback((status: TodoStatus, change: (column: Column) => Partial<Column>) => {
    setColumns((current) => ({
      ...current,
      [status]: { ...current[status], ...change(current[status]) },
    }));
  }, []);

  // Only the latest load of a column may change it.
  const latest = useRef<Record<TodoStatus, number>>({ pending: 0, in_progress: 0, done: 0 });

  const loadColumn = useCallback(
    async (status: TodoStatus, cursor?: string) => {
      const id = ++latest.current[status];
      patch(status, () => ({ loading: true, error: null }));
      try {
        const page = await listTodos(projectId, status, cursor);
        if (id !== latest.current[status]) return;
        patch(status, (column) => ({
          items: cursor === undefined ? page.items : mergePage(column.items, page.items),
          cursor: page.next_cursor,
          loading: false,
        }));
      } catch (error) {
        if (id !== latest.current[status]) return;
        patch(status, () => ({ loading: false, error }));
      }
    },
    [projectId, patch],
  );

  const reload = useCallback(
    () => Promise.all(STATUSES.map((status) => loadColumn(status))),
    [loadColumn],
  );

  useEffect(() => {
    void reload();
  }, [reload]);

  const addTodo = useCallback(
    async (status: TodoStatus, title: string) => {
      const todo = await createTodo(projectId, { title, status });
      // New todos go to the end of their column.
      patch(status, (column) => ({ items: mergePage(column.items, [todo]) }));
    },
    [projectId, patch],
  );

  /**
   * Shows the new order at once. If the server refuses, puts the previous order
   * back and reloads the board.
   */
  const drop = async (dropped: Drop) => {
    const idsOf = (status: TodoStatus) => columns[status].items.map((todo) => todo.id);
    const ids: ColumnIds = {
      pending: idsOf('pending'),
      in_progress: idsOf('in_progress'),
      done: idsOf('done'),
    };
    const result = computeDrop(ids, dropped);
    if (!result) return;
    const { from, to, order, move } = result;
    const todo = columns[from].items.find((item) => item.id === dropped.activeId);
    if (!todo) return;

    const byId = new Map(columns[to].items.map((item) => [item.id, item]));
    byId.set(todo.id, { ...todo, status: to });
    const previous = columns;
    setColumns((current) => ({
      ...current,
      [from]: {
        ...current[from],
        items: current[from].items.filter((item) => item.id !== todo.id),
      },
      [to]: { ...current[to], items: order.flatMap((id) => byId.get(id) ?? []) },
    }));

    setMoving(true);
    setMoveError(null);
    try {
      const saved = await moveTodo(todo.id, move);
      patch(to, (column) => ({
        items: column.items.map((item) => (item.id === saved.id ? saved : item)),
      }));
    } catch (error) {
      setMoveError(`Couldn't move "${todo.title}": ${errorMessage(error)}`);
      // Restore first: the reload can fail too.
      patch(from, () => ({ items: previous[from].items }));
      patch(to, () => ({ items: previous[to].items }));
      await reload();
    } finally {
      setMoving(false);
    }
  };

  return { columns, loadColumn, addTodo, drop, moving, moveError };
}
