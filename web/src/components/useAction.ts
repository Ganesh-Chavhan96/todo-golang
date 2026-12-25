import { useCallback, useState } from 'react';
import { errorMessage } from '../api/errors.ts';

export interface ActionError {
  message: string;
  error: unknown;
}

/** Tracks one user action: whether it is running and why it failed. */
export function useAction() {
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<ActionError | null>(null);

  const run = useCallback(async (action: () => Promise<void>): Promise<boolean> => {
    setPending(true);
    setFailure(null);
    try {
      await action();
      return true;
    } catch (error) {
      setFailure({ message: errorMessage(error), error });
      return false;
    } finally {
      setPending(false);
    }
  }, []);

  return { pending, failure, run };
}
