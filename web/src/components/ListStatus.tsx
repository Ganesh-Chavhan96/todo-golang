import { ErrorMessage } from './ErrorMessage.tsx';

interface Props {
  list: {
    items: readonly unknown[];
    loading: boolean;
    error: unknown;
    hasMore: boolean;
    loadMore: () => void;
    retry: () => void;
  };
  empty: string;
}

/** What goes below a paged list: loading, error, empty and "Load more". */
export function ListStatus({ list, empty }: Props) {
  const { items, loading, error, hasMore, loadMore, retry } = list;
  return (
    <>
      {loading && <p role="status">Loading…</p>}
      <ErrorMessage error={error} />
      {error !== null && (
        <button type="button" onClick={retry}>
          Retry
        </button>
      )}
      {!loading && error === null && !hasMore && items.length === 0 && <p>{empty}</p>}
      {hasMore && !loading && error === null && (
        <button type="button" onClick={loadMore}>
          Load more
        </button>
      )}
    </>
  );
}
