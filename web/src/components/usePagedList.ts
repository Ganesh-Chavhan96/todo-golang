import { useCallback, useEffect, useRef, useState } from 'react';
import { mergePage } from '../api/pages.ts';

interface Page<T> {
  items: T[];
  next_cursor: string | null;
}

/** A cursor paginated list. fetchPage must be stable, or the list reloads. */
export function usePagedList<T extends { id: string }>(
  fetchPage: (cursor?: string) => Promise<Page<T>>,
) {
  const [items, setItems] = useState<T[]>([]);
  const [cursor, setCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  // Only the latest request may change the list.
  const latest = useRef(0);

  // Sets state only in the callbacks, so that an effect may call it.
  const fetchInto = useCallback(
    (from?: string) => {
      const id = ++latest.current;
      fetchPage(from).then(
        (page) => {
          if (id !== latest.current) return;
          setItems((current) => (from === undefined ? page.items : mergePage(current, page.items)));
          setCursor(page.next_cursor);
          setLoading(false);
        },
        (cause: unknown) => {
          if (id !== latest.current) return;
          setError(cause);
          setLoading(false);
        },
      );
    },
    [fetchPage],
  );

  useEffect(() => {
    fetchInto();
  }, [fetchInto]);

  const load = () => {
    setLoading(true);
    setError(null);
    fetchInto(cursor ?? undefined);
  };

  /** Starts again from the first page. */
  const reload = () => {
    setCursor(null);
    setLoading(true);
    setError(null);
    fetchInto();
  };

  return {
    items,
    setItems,
    loading,
    error,
    hasMore: cursor !== null,
    loadMore: load,
    retry: load,
    reload,
  };
}
