import {
  closestCorners,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  pointerWithin,
  useSensor,
  useSensors,
  type Announcements,
  type CollisionDetection,
  type DragEndEvent,
  type UniqueIdentifier,
} from '@dnd-kit/core';
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import { BoardColumn } from './BoardColumn.tsx';
import { columnDropId } from './drop.ts';
import { STATUS_LABELS, STATUSES } from './statuses.ts';
import { useBoard, type Columns } from './useBoard.ts';

// The pointer decides which card or column is meant. Cards come before the
// column that contains them. The keyboard has no pointer, so it uses corners.
const collisionDetection: CollisionDetection = (args) => {
  const within = pointerWithin(args);
  if (within.length === 0) return closestCorners(args);
  const cards = within.filter(({ id }) => !STATUSES.some((status) => columnDropId(status) === id));
  return cards.length > 0 ? cards : within;
};

function announcements(columns: Columns): Announcements {
  const name = (id: UniqueIdentifier) => {
    const column = STATUSES.find((status) => columnDropId(status) === id);
    if (column) return `the ${STATUS_LABELS[column]} column`;
    const todo = STATUSES.flatMap((status) => columns[status].items).find((item) => item.id === id);
    return todo?.title ?? 'a todo';
  };
  return {
    onDragStart: ({ active }) => `Picked up ${name(active.id)}.`,
    onDragOver: ({ active, over }) =>
      over ? `${name(active.id)} is over ${name(over.id)}.` : undefined,
    onDragEnd: ({ active, over }) =>
      over ? `Dropped ${name(active.id)} on ${name(over.id)}.` : `Dropped ${name(active.id)}.`,
    onDragCancel: ({ active }) => `Stopped moving ${name(active.id)}.`,
  };
}

export function Board({ projectId }: { projectId: string }) {
  const { columns, loadColumn, addTodo, drop, moving, moveError } = useBoard(projectId);
  const sensors = useSensors(
    // A small distance keeps a click on the handle from starting a drag.
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const onDragEnd = ({ active, over }: DragEndEvent) => {
    if (!over) return;
    const moved = active.rect.current.translated;
    const below = moved !== null && moved.top > over.rect.top + over.rect.height / 2;
    void drop({ activeId: String(active.id), overId: String(over.id), below });
  };

  return (
    <>
      {moveError !== null && (
        <div className="error" role="alert">
          <p>{moveError}</p>
        </div>
      )}
      <DndContext
        sensors={sensors}
        collisionDetection={collisionDetection}
        onDragEnd={onDragEnd}
        accessibility={{ announcements: announcements(columns) }}
      >
        <div className="board">
          {STATUSES.map((status) => (
            <BoardColumn
              key={status}
              status={status}
              column={columns[status]}
              moving={moving}
              onAdd={addTodo}
              onLoad={loadColumn}
            />
          ))}
        </div>
      </DndContext>
    </>
  );
}
