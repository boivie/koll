// How history entries read in the activity log and in "since you last
// looked". The words come from the server (each entry's one-line text);
// this only decides what stands out.

export type EntryLike = {
  kind: string;
  human_owned_by_agent?: boolean;
};

// Mark is why an entry stands out: a completion that was refused (missing
// fields), or an agent changing a step a human owns, which nothing may do
// silently.
export type Mark = 'failed' | 'agent-edit' | undefined;

export function entryMark(e: EntryLike): Mark {
  if (e.kind === 'step.completion_failed') return 'failed';
  if (e.human_owned_by_agent) return 'agent-edit';
  return undefined;
}

// chronological flattens the activity log's pages, fetched newest page
// first (each page oldest first), into one list, oldest first.
export function chronological<T>(pages: readonly { entries?: T[] | null }[]) {
  return [...pages].reverse().flatMap((p) => p.entries ?? []);
}

// sinceCount is how many entries a "since you last looked" page shows.
export function sinceCount(
  tasks: readonly { entries?: unknown[] | null }[] | null | undefined
): number {
  return (tasks ?? []).reduce((n, t) => n + (t.entries?.length ?? 0), 0);
}
