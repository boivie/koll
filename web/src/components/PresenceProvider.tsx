import type { ReactNode } from 'react';
import { $api } from '../api/client';
import { useTimeZone } from '../api/me';
import { PresenceContext, presenceOf } from '../api/presence';
import { useNow } from '../now';
import { ago } from '../time';

// PresenceProvider tells every Avatar under it whether its member is online
// on a board, or on one task of it when `task` is given. A member is online
// on a task when it is online itself (a live stream open, or a request in the
// last five minutes) or in a task session on that task; on the board, in a
// session on any of its tasks. Presence moves without history, so the live
// stream says nothing of it: it is reread every 30 seconds.
export function PresenceProvider({
  board,
  task,
  children,
}: {
  board: string;
  task?: string; // the task's slug
  children: ReactNode;
}) {
  const now = useNow();
  const tz = useTimeZone();
  const q = $api.useQuery(
    'get',
    '/api/v1/boards/{board}/presence',
    { params: { path: { board } } },
    { refetchInterval: 30_000 }
  );
  const here = task ? `${board}/${task}` : undefined;
  const members = q.data?.members;
  const lookup = (handle: string) => {
    const m = members?.find((p) => p.handle === handle);
    return m && presenceOf(m, here, (t) => ago(t, now, tz));
  };
  return (
    <PresenceContext.Provider value={q.data ? lookup : undefined}>
      {children}
    </PresenceContext.Provider>
  );
}
