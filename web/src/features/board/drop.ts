import { arrayMove } from '@dnd-kit/sortable';
import type { TodoMove, TodoStatus } from '../../api/types.ts';
import { STATUSES } from './statuses.ts';

export type ColumnIds = Record<TodoStatus, readonly string[]>;

const COLUMN_PREFIX = 'column:';
export const columnDropId = (status: TodoStatus) => `${COLUMN_PREFIX}${status}`;

export interface Drop {
  activeId: string;
  /** A todo ID, or the drop ID of a column. */
  overId: string;
  /** True if the todo was dropped on the lower half of another one. */
  below: boolean;
}

export interface DropResult {
  from: TodoStatus;
  to: TodoStatus;
  /** The new order of the target column. */
  order: string[];
  /** The request body for the move operation. */
  move: TodoMove;
}

const statusOf = (columns: ColumnIds, id: string): TodoStatus | undefined =>
  STATUSES.find((status) => columnDropId(status) === id || columns[status].includes(id));

/**
 * Turns a drop into the new order and the move request, or null if nothing
 * changes. The position is given relative to a loaded neighbor, so that it is
 * also right when the column has more pages.
 */
export function computeDrop(columns: ColumnIds, drop: Drop): DropResult | null {
  const { activeId, overId, below } = drop;
  const from = statusOf(columns, activeId);
  const to = statusOf(columns, overId);
  if (from === undefined || to === undefined) return null;

  const target = columns[to];
  const overIndex = target.indexOf(overId);
  let order: string[];
  if (from === to) {
    if (activeId === overId) return null;
    const activeIndex = target.indexOf(activeId);
    const newIndex = overIndex === -1 ? target.length - 1 : overIndex;
    if (newIndex === activeIndex) return null;
    order = arrayMove([...target], activeIndex, newIndex);
  } else {
    const index = overIndex === -1 ? target.length : overIndex + (below ? 1 : 0);
    order = target.toSpliced(index, 0, activeId);
  }

  const index = order.indexOf(activeId);
  const next = order[index + 1];
  const previous = order[index - 1];
  const move: TodoMove =
    next !== undefined
      ? { status: to, before_id: next }
      : previous !== undefined
        ? { status: to, after_id: previous }
        : { status: to };
  return { from, to, order, move };
}
