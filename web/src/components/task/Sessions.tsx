import { $api } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import { useAfterWrite, useMember } from '../../api/task';
import { useNow } from '../../now';
import { ago, moment } from '../../time';
import { ConfirmButton, ErrorLine, Part } from '../../ui';
import { Avatar, Name } from '../Avatar';

// The task's live sessions: the agents running on it now (koll session start),
// each by member and label, when it started and when it was last heard
// from, and a way for a person to end one. Starting a session writes no
// history, so the live stream says nothing of it: the list is also reread
// every minute, as often as its last-seen time moves.
export function Sessions({ board, task }: { board: string; task: string }) {
  const tz = useTimeZone();
  const now = useNow();
  const me = useHandle();
  const member = useMember(board);
  const afterWrite = useAfterWrite(board, task);
  const q = $api.useQuery(
    'get',
    '/api/v1/boards/{board}/tasks/{task}/sessions',
    { params: { path: { board, task } } },
    { refetchInterval: 60_000 }
  );
  const end = $api.useMutation('post', '/api/v1/task-sessions/{id}/end', {
    onSettled: () => void afterWrite(),
  });
  const sessions = q.data?.sessions ?? [];
  if (sessions.length === 0) return null;
  return (
    <Part title="Sessions" count={sessions.length}>
      <ul className="-mx-2.5">
        {sessions.map((s) => (
          <li
            key={s.id}
            className="flex items-center gap-2.5 rounded-xl px-2.5 py-1.5"
          >
            <Avatar who={s.member} member={member(s.member)} size={20} />
            <div className="min-w-0 flex-1">
              <p className="truncate text-[15px] leading-5">
                <Name who={s.member} member={member(s.member)} me={me} />
                <span className="text-ink-3"> in </span>
                <span className="font-[450] text-ink">
                  {s.label || `#${s.id}`}
                </span>
              </p>
              <p className="text-[13px] text-ink-3">
                started {moment(new Date(s.created_at), now, tz)} · last seen{' '}
                {ago(new Date(s.last_seen_at), now, tz)}
              </p>
            </div>
            <ConfirmButton
              confirm="End session"
              disabled={end.isPending}
              onConfirm={() => end.mutate({ params: { path: { id: s.id } } })}
            >
              End
            </ConfirmButton>
          </li>
        ))}
      </ul>
      <ErrorLine error={end.error ?? undefined} />
    </Part>
  );
}
