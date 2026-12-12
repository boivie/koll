import { $api } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import { usePresenceOf } from '../../api/presence';
import { useMember, type Task } from '../../api/task';
import { useNow } from '../../now';
import { ago } from '../../time';
import { Part } from '../../ui';
import { Avatar, Name } from '../Avatar';
import { attentionText } from './attention';

// Who is involved in the task, each once, with what they are to it: its
// driver, whoever owns or holds a step still to do or has a question on it
// to answer, whoever is asked to look at it (and why), a member in a
// session on it, and anyone who changed it. Online ones come first, so a
// glance says whether anyone is there; the others say when they were last
// seen. Your own reasons to look are in the For you box, not here.
export function People({ task }: { task: Task }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(task.board);
  const presence = usePresenceOf();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks/{task}/people', {
    params: { path: { board: task.board, task: task.slug } },
  });
  const people = q.data?.people ?? [];
  if (people.length === 0) return null;
  // You are online, looking at it; the others by what presence says.
  const online = (h: string) => h === me || !!presence(h)?.online;
  const shown = [...people].sort(
    (a, b) => Number(online(b.handle)) - Number(online(a.handle))
  );
  const onlineCount = people.filter((p) => online(p.handle)).length;
  return (
    <Part
      title="People"
      count={
        <>
          {people.length}
          {onlineCount > 0 && (
            <span className="text-ok"> · {onlineCount} online</span>
          )}
        </>
      }
    >
      <ul className="-mx-2.5">
        {shown.map((p) => {
          const looks =
            p.handle === me
              ? []
              : task.attention.filter((a) => a.member === p.handle);
          const roles = [
            p.driver && 'driver',
            p.open_steps === 1 && '1 step to do',
            p.open_steps > 1 && `${p.open_steps} steps to do`,
            p.asked && 'a question to answer',
            p.asked_to_look &&
              p.handle !== me &&
              looks.length === 0 &&
              'asked to look',
          ].filter((r): r is string => !!r);
          if (roles.length === 0 && looks.length === 0) roles.push('took part');
          const note = p.handle === me ? undefined : presence(p.handle)?.note;
          return (
            <li
              key={p.handle}
              className="flex items-start gap-2.5 rounded-xl px-2.5 py-1.5"
            >
              <Avatar
                who={p.handle}
                member={member(p.handle)}
                size={20}
                className="mt-px"
              />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[15px] leading-5">
                  <Name who={p.handle} member={member(p.handle)} me={me} />
                </p>
                <p className="text-[13px] leading-5 text-ink-3">
                  {[...roles, note].filter(Boolean).join(' · ')}
                </p>
                {looks.map((a) => (
                  <p
                    key={a.id}
                    className="text-[13px] leading-5 break-words text-ink-3"
                  >
                    <span className="text-ink-2">Asked to look:</span>{' '}
                    {attentionText(a, task, now, tz)} ·{' '}
                    {ago(new Date(a.created_at), now, tz)}
                  </p>
                ))}
              </div>
            </li>
          );
        })}
      </ul>
    </Part>
  );
}
