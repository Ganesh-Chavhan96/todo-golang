import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router';
import { ApiError } from '../../api/errors.ts';
import { listAllMembers } from '../../api/projects.ts';
import { getTodo, updateTodo } from '../../api/todos.ts';
import type { Member, Todo, TodoUpdate } from '../../api/types.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { useAction } from '../../components/useAction.ts';
import { Subtasks } from './Subtasks.tsx';
import { TodoForm } from './TodoForm.tsx';

const CONFLICT_NOTICE =
  "This todo was changed by someone else. The latest version is shown, and your changes weren't saved.";

function TodoDetail({ todoId }: { todoId: string }) {
  // The form starts over whenever the revision rises.
  const [loaded, setLoaded] = useState<{ todo: Todo; revision: number } | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [members, setMembers] = useState<Member[]>([]);
  const [membersError, setMembersError] = useState<unknown>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { pending, failure, run } = useAction();

  const show = (todo: Todo) =>
    setLoaded((current) => ({ todo, revision: (current?.revision ?? 0) + 1 }));

  useEffect(() => {
    getTodo(todoId).then((todo) => setLoaded({ todo, revision: 0 }), setLoadError);
  }, [todoId]);

  const projectId = loaded?.todo.project_id;
  useEffect(() => {
    if (projectId === undefined) return;
    listAllMembers(projectId).then(setMembers, setMembersError);
  }, [projectId]);

  const save = (update: TodoUpdate) =>
    void run(async () => {
      setNotice(null);
      try {
        show(await updateTodo(todoId, update));
        setNotice('Saved.');
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 409)) throw error;
        show(await getTodo(todoId));
        setNotice(CONFLICT_NOTICE);
      }
    });

  if (loadError !== null) {
    return (
      <>
        <h1>Todo unavailable</h1>
        <ErrorMessage error={loadError} />
        <Link to="/">Back to your projects</Link>
      </>
    );
  }
  if (!loaded) return <p role="status">Loading…</p>;
  const { todo, revision } = loaded;
  return (
    <>
      <Link to={`/projects/${todo.project_id}`}>Back to the board</Link>
      <h1>{todo.title}</h1>
      {notice !== null && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}
      <ErrorMessage error={failure?.error} />
      <ErrorMessage error={membersError} />
      <TodoForm key={revision} todo={todo} members={members} pending={pending} onSave={save} />
      <Subtasks todoId={todo.id} />
    </>
  );
}

export function TodoDetailPage() {
  const { todoId = '' } = useParams();
  return <TodoDetail key={todoId} todoId={todoId} />;
}
