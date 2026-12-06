import createFetchClient from 'openapi-fetch';
import createClient from 'openapi-react-query';
import type { components, paths } from './schema';

// The typed client for the API. The browser's session cookie authenticates
// every call, and a fetch POST carries the page's Origin, which the server
// checks on every cookie-authenticated change.
const fetchClient = createFetchClient<paths>({ baseUrl: '/' });

export const $api = createClient(fetchClient);
export { fetchClient };

export type schemas = components['schemas'];
export type ApiError = schemas['ErrorResponse'];

// errText is what to tell a person about a failed call: the server's own
// message when it sent one (they are written to be read), else a generic one.
export function errText(err: unknown): string {
  if (err && typeof err === 'object' && 'message' in err) {
    const m = (err as { message?: unknown }).message;
    if (typeof m === 'string' && m) return m;
  }
  return 'Something went wrong. Try again.';
}

// errCode is the stable code of a failed call (not_found, missing_fields, …).
export function errCode(err: unknown): string | undefined {
  if (err && typeof err === 'object' && 'code' in err) {
    const c = (err as { code?: unknown }).code;
    if (typeof c === 'string') return c;
  }
  return undefined;
}

// splitPath turns a step's or a task's path (board/task[/step]) into the
// route parameters it is reached at.
export function splitPath(path: string): {
  board: string;
  task: string;
  step?: string;
} {
  const [board = '', task = '', step] = path.split('/');
  return { board, task, step };
}
