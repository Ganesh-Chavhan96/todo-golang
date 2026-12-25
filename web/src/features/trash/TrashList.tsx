import { isStale } from '../../api/errors.ts';
import { ErrorMessage } from '../../components/ErrorMessage.tsx';
import { focusMainHeading } from '../../components/focus.ts';
import { ListStatus } from '../../components/ListStatus.tsx';
import { useAction } from '../../components/useAction.ts';
import type { usePagedList } from '../../components/usePagedList.ts';

interface Item {
  id: string;
  name: string;
  deletedAt: string;
  canManage: boolean;
}

interface Props<T extends { id: string }> {
  list: ReturnType<typeof usePagedList<T>>;
  describe: (entry: T) => Omit<Item, 'id'>;
  restore: (id: string) => Promise<unknown>;
  purge: (id: string) => Promise<unknown>;
  empty: string;
}

/** Trashed items with restore and, after a confirmation, permanent delete. */
export function TrashList<T extends { id: string }>(props: Props<T>) {
  const { list, describe, restore, purge, empty } = props;
  const { pending, failure, run } = useAction();

  const act = (id: string, action: (id: string) => Promise<unknown>) =>
    void run(async () => {
      try {
        await action(id);
        list.setItems((current) => current.filter((item) => item.id !== id));
        focusMainHeading();
      } catch (error) {
        if (isStale(error)) list.reload();
        throw error;
      }
    });

  const onPurge = (id: string, name: string) => {
    if (window.confirm(`Permanently delete "${name}"? This can't be undone.`)) act(id, purge);
  };

  return (
    <>
      <p className="meta">Items are deleted automatically after 30 days.</p>
      <ErrorMessage error={failure?.error} />
      <ul className="list">
        {list.items.map((entry) => {
          const { name, deletedAt, canManage } = describe(entry);
          return (
            <li key={entry.id} className="panel row">
              <div>
                <strong>{name}</strong>
                <p className="meta">Deleted {new Date(deletedAt).toLocaleString()}</p>
              </div>
              {canManage && (
                <div className="actions">
                  <button
                    type="button"
                    aria-label={`Restore ${name}`}
                    disabled={pending}
                    onClick={() => act(entry.id, restore)}
                  >
                    Restore
                  </button>
                  <button
                    type="button"
                    aria-label={`Delete ${name} permanently`}
                    disabled={pending}
                    onClick={() => onPurge(entry.id, name)}
                  >
                    Delete permanently
                  </button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
      <ListStatus list={list} empty={empty} />
    </>
  );
}
