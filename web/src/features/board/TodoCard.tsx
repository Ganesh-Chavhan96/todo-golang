import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { Link } from 'react-router';
import type { Todo } from '../../api/types.ts';

export function TodoCard({ todo, disabled }: { todo: Todo; disabled: boolean }) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: todo.id, disabled });
  const { done, total } = todo.subtask_progress;

  return (
    <li
      ref={setNodeRef}
      className={isDragging ? 'card dragging' : 'card'}
      style={{ transform: CSS.Translate.toString(transform), transition }}
    >
      <button
        type="button"
        className="handle"
        ref={setActivatorNodeRef}
        aria-label={`Move ${todo.title}`}
        {...attributes}
        {...listeners}
      >
        ⠿
      </button>
      <div>
        <Link to={`/todos/${todo.id}`}>{todo.title}</Link>
        <p className="meta">
          {todo.priority} priority
          {todo.due_date ? ` · due ${new Date(todo.due_date).toLocaleDateString()}` : ''}
          {total > 0 ? ` · ${done} of ${total} done` : ''}
        </p>
      </div>
    </li>
  );
}
