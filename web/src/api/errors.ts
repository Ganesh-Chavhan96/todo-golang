import type { ErrorBody, ErrorCode, FieldIssue } from './types.ts';

/** "network": no response. "unknown": a response without the API error shape. */
export type ApiErrorCode = ErrorCode | 'network' | 'unknown';

export class ApiError extends Error {
  override readonly name = 'ApiError';
  readonly status: number;
  readonly code: ApiErrorCode;
  readonly details: readonly FieldIssue[];
  readonly requestId: string | undefined;
  /** Seconds, from the Retry-After header. */
  readonly retryAfter: number | undefined;

  constructor(init: {
    status: number;
    code: ApiErrorCode;
    message: string;
    details?: readonly FieldIssue[];
    requestId?: string;
    retryAfter?: number;
  }) {
    super(init.message);
    this.status = init.status;
    this.code = init.code;
    this.details = init.details ?? [];
    this.requestId = init.requestId;
    this.retryAfter = init.retryAfter;
  }
}

function isErrorBody(value: unknown): value is ErrorBody {
  if (typeof value !== 'object' || value === null || !('error' in value)) return false;
  const { error } = value;
  return (
    typeof error === 'object' &&
    error !== null &&
    'code' in error &&
    typeof error.code === 'string' &&
    'message' in error &&
    typeof error.message === 'string'
  );
}

function parseRetryAfter(header: string | null): number | undefined {
  const seconds = Number(header);
  return Number.isInteger(seconds) && seconds > 0 ? seconds : undefined;
}

export async function toApiError(response: Response): Promise<ApiError> {
  const body: unknown = await response.json().catch(() => undefined);
  const retryAfter = parseRetryAfter(response.headers.get('Retry-After'));
  const known = isErrorBody(body) ? body.error : undefined;
  return new ApiError({
    status: response.status,
    code: known?.code ?? 'unknown',
    message: known?.message ?? `The request failed with status ${response.status}.`,
    details: Array.isArray(known?.details) ? known.details : [],
    requestId: known?.request_id,
    retryAfter,
  });
}

/** The item is gone or has changed, so the list that shows it is out of date. */
export function isStale(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.status === 409);
}

/** A message for the user, for anything that was thrown. */
export function errorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) return 'Something went wrong.';
  if (error.status === 429) {
    const wait = error.retryAfter;
    return wait === undefined
      ? 'Too many requests. Try again shortly.'
      : `Too many requests. Try again in ${wait} ${wait === 1 ? 'second' : 'seconds'}.`;
  }
  return error.message;
}
