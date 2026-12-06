// Which cached queries a live message makes stale. A message lists history
// entries (never their content); the queries they touch are reread through
// the API, which stays the one source of truth.

export type LiveEntry = {
  id: number;
  board: string;
  task: string; // board/task
  step?: string; // board/task/step
  kind: string;
};

// touches reports whether the query with this key (openapi-react-query's
// [method, path, init]) may read what the entries changed: every query of
// the member's own views (/me/needs, /me/waiting, /me/since, ...), and a
// board's or a task's queries when an entry is on that board or task, and
// an artifact read by id (which names no board) when an artifact changed.
export function touches(
  key: readonly unknown[],
  entries: LiveEntry[]
): boolean {
  const [, path, init] = key;
  if (typeof path !== 'string') return false;
  if (path.startsWith('/api/v1/me/')) return true;
  if (path.startsWith('/api/v1/artifacts/')) {
    return entries.some((e) => e.kind.startsWith('artifact.'));
  }
  const params = (init as { params?: { path?: Record<string, unknown> } })
    ?.params?.path;
  const board = params?.board;
  if (typeof board !== 'string') return false;
  const task = params?.task;
  if (typeof task !== 'string') return entries.some((e) => e.board === board);
  return entries.some((e) => e.task === `${board}/${task}`);
}
