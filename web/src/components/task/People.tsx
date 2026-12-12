import { $api } from '../../api/client';
import { useHandle } from '../../api/me';
import { usePresenceOf } from '../../api/presence';
import { useMember } from '../../api/task';
import { Part } from '../../ui';
import { Avatar, Name } from '../Avatar';

// Who is involved in the task, and which of them are online now: its
// driver, whoever owns or holds a step still to do or has a question on it
// to answer, a member in a session on it, and anyone who changed it. Online
// ones come first, so a glance says whether anyone is there; the line under
// each says what they are to the task and, for the others, when they were
// last seen.
export function People({ board, task }: { board: string; task: string }) {
  const me = useHandle();
  const member = useMember(board);
  const presence = usePresenceOf();
  const q = $api.useQuery('get', '/api/v1/boards/{board}/tasks/{task}/people', {
    params: { path: { board, task } },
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
          const roles = [
            p.driver && 'driver',
            p.open_steps === 1 && '1 step to do',
            p.open_steps > 1 && `${p.open_steps} steps to do`,
            p.asked && 'a question to answer',
          ].filter((r): r is string => !!r);
          if (roles.length === 0) roles.push('took part');
          const note = p.handle === me ? undefined : presence(p.handle)?.note;
          return (
            <li
              key={p.handle}
              className="flex items-center gap-2.5 rounded-xl px-2.5 py-1.5"
            >
              <Avatar who={p.handle} member={member(p.handle)} size={20} />
              <div className="min-w-0 flex-1">
                <p className="truncate text-[15px] leading-5">
                  <Name who={p.handle} member={member(p.handle)} me={me} />
                </p>
                <p className="truncate text-[13px] text-ink-3">
                  {[...roles, note].filter(Boolean).join(' · ')}
                </p>
              </div>
            </li>
          );
        })}
      </ul>
    </Part>
  );
}
