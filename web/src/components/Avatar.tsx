import { IconSparkles, IconUser } from '@tabler/icons-react';
import { useHandle } from '../api/me';
import { usePresence } from '../api/presence';
import { useMember, type MemberRef } from '../api/task';
import { kindOf, ownerText } from '../task/logic';

// Who does a piece of work, at a glance. People are round and warm, with
// their initials; agents are a cool rounded square with a spark. A pool
// ("any human", "any agent") is the same shape drawn as a dashed outline:
// it is for one of them, not yet for anyone in particular.
export function Avatar({
  who,
  member,
  size = 22,
  className = '',
}: {
  who: string; // a handle, or the pool "human" or "agent"
  member?: MemberRef; // the member `who` names, when it is one
  size?: number;
  className?: string;
}) {
  const pool = who === 'human' || who === 'agent';
  const agent = pool ? who === 'agent' : member?.kind === 'agent';
  // Your own presence goes without saying: no dot on your avatar.
  const me = useHandle();
  const seen = usePresence(who);
  const presence = who === me ? undefined : seen;
  const name = pool
    ? `any ${who}`
    : `${member?.display_name || who}${agent ? ', agent' : ''}${presence ? `, ${presence.note}` : ''}`;
  const shape = agent ? 'rounded-[30%]' : 'rounded-full';
  const tone = pool
    ? `border border-dashed ${agent ? 'border-on-agent-soft/50 text-on-agent-soft' : 'border-on-human-soft/50 text-on-human-soft'}`
    : agent
      ? 'bg-agent-soft text-on-agent-soft'
      : 'bg-human-soft text-on-human-soft';
  const icon = Math.round(size * 0.6);
  const dot = Math.max(6, Math.round(size * 0.34));
  return (
    <span
      role="img"
      aria-label={name}
      title={name}
      style={{ width: size, height: size, fontSize: size * 0.42 }}
      className={`relative inline-flex shrink-0 items-center justify-center leading-none font-semibold ${shape} ${tone} ${className}`}
    >
      {presence?.online && (
        // Online: a small green dot on the corner, ringed in the canvas so it
        // stands off the avatar it sits on.
        <span
          aria-hidden
          style={{ width: dot, height: dot }}
          className="absolute -right-0.5 -bottom-0.5 z-10 rounded-full bg-ok ring-2 ring-canvas"
        />
      )}
      {agent ? (
        <IconSparkles size={icon} stroke={1.75} aria-hidden />
      ) : pool ? (
        <IconUser size={icon} stroke={1.75} aria-hidden />
      ) : (
        initials(member?.display_name || who)
      )}
    </span>
  );
}

// Who a piece of work is with, as a few overlapping avatars on the
// surface they sit on; more than `max` end in a count.
export function Avatars({
  who,
  member,
  size = 20,
  max = 3,
  on = 'surface',
}: {
  who: string[];
  member: (handle: string) => MemberRef | undefined;
  size?: number;
  max?: number;
  on?: 'surface' | 'canvas'; // what they sit on, which parts one from the next
}) {
  const ring = on === 'canvas' ? 'ring-2 ring-canvas' : 'ring-2 ring-surface';
  const shown = who.length > max ? who.slice(0, max - 1) : who;
  const more = who.length - shown.length;
  return (
    <span className="flex shrink-0 items-center -space-x-1">
      {shown.map((w) => (
        <Avatar
          key={w}
          who={w}
          member={member(w)}
          size={size}
          className={ring}
        />
      ))}
      {more > 0 && (
        <span
          style={{ height: size, minWidth: size }}
          className={`inline-flex items-center justify-center rounded-full bg-sunken px-1 text-[11px] font-semibold text-ink-2 ${ring}`}
        >
          +{more}
        </span>
      )}
    </span>
  );
}

// Who, in a line's small print: a name, with a spark before an agent's.
// `board` is where to look the handle up.
export function Who({ who, board }: { who: string; board: string }) {
  const me = useHandle();
  const member = useMember(board);
  const seen = usePresence(who);
  if (!who) return <>Unassigned</>;
  const agent = kindOf(who, member(who)) === 'agent';
  const online = who !== me && seen?.online;
  return (
    // Baseline-aligned, the spark centred: the name then sits on the line
    // of the words around it.
    <span className="inline-flex min-w-0 items-baseline gap-1">
      {agent && (
        <IconSparkles
          size={13}
          stroke={1.75}
          className="shrink-0 self-center text-agent"
          aria-label="agent"
        />
      )}
      <span className="truncate">{ownerText(who, me)}</span>
      {online && (
        <span
          role="img"
          aria-label={seen.note}
          title={seen.note}
          className="size-1.5 shrink-0 self-center rounded-full bg-ok"
        />
      )}
    </span>
  );
}

// A member's name in running text, tinted as their Avatar is: the same
// warm or cool, so a name and its mark read as one.
export function Name({
  who,
  member,
  me,
}: {
  who: string;
  member?: MemberRef;
  me?: string;
}) {
  if (who === me) return <span className="font-medium text-ink-2">you</span>;
  const pool = who === 'human' || who === 'agent';
  const agent = pool ? who === 'agent' : member?.kind === 'agent';
  return (
    <span
      className={`font-medium ${agent ? 'text-on-agent-soft' : 'text-on-human-soft'}`}
    >
      {pool ? `any ${who}` : who}
    </span>
  );
}

// initials are one or two letters for a name: "Ada Lovelace" is AL,
// "victor" is V.
function initials(name: string): string {
  const words = name.split(/[\s._-]+/).filter(Boolean);
  const first = (w: string) => [...w][0]?.toUpperCase() ?? '';
  return words.length > 1
    ? first(words[0]) + first(words[words.length - 1])
    : first(words[0] ?? '?');
}
