import { ApiError, errorMessage } from '../api/errors.ts';

export function ErrorMessage({ error }: { error: unknown }) {
  if (error === null || error === undefined) return null;
  const details = error instanceof ApiError ? error.details : [];
  return (
    <div className="error" role="alert">
      <p>{errorMessage(error)}</p>
      {details.length > 0 && (
        <ul>
          {details.map(({ field, issue }) => (
            <li key={`${field}:${issue}`}>
              {field}: {issue}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
