import { createFileRoute } from '@tanstack/react-router';
import {
  IconAt,
  IconCircleCheck,
  IconClockExclamation,
  IconCornerUpLeft,
  IconEye,
  IconMessage,
  IconFlag,
  IconSteeringWheel,
  type Icon,
} from '@tabler/icons-react';
import { $api, splitPath, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { useNow } from '../now';
import { ago, readableTimes } from '../time';
import { plainText } from '../text';
import { ItemLink } from '../components/ItemLink';
import { Who } from '../components/Avatar';
import { StepMark, type MarkState } from '../components/step/StepState';
import {
  DueNote,
  Empty,
  ErrorNote,
  Group,
  Line,
  LineSub,
  Loading,
  Page,
} from '../ui';

export const Route = createFileRoute('/')({ component: NeedsMe });

type Item = schemas['QueueItem'];

// The queue in the order a person acts on it: questions put to them first
// (someone is blocked on the answer), then steps they already hold, then
// ready steps, then the tasks they are asked to look at. Within a group the
// server's order holds: due date, then age.
const groups: { kind: Item['kind']; title: string }[] = [
  { kind: 'ask', title: 'Questions for you' },
  { kind: 'running', title: 'In your hands' },
  { kind: 'ready', title: 'Ready for you' },
  { kind: 'attention', title: 'Look at' },
];

function NeedsMe() {
  const q = $api.useQuery('get', '/api/v1/me/needs');
  const items = q.data?.items ?? [];
  const overdue = items.filter((i) => i.overdue).length;

  return (
    <Page
      title="Needs me"
      count={items.length}
      sub={
        overdue > 0 ? (
          <span className="font-medium text-err">{overdue} overdue</span>
        ) : undefined
      }
    >
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : items.length === 0 ? (
        <Empty
          icon={<IconCircleCheck size={32} stroke={1.5} />}
          title="Nothing needs you right now"
        >
          Questions, steps and mentions for you show up here as they happen.
        </Empty>
      ) : (
        groups.map((g) => {
          const rows = items.filter((i) => i.kind === g.kind);
          if (rows.length === 0) return null;
          return (
            <Group key={g.kind} title={g.title} count={rows.length}>
              {rows.map((it) => (
                <QueueRow
                  key={`${it.kind}:${it.path}:${it.wait_id ?? it.attention_id ?? ''}`}
                  item={it}
                />
              ))}
            </Group>
          );
        })
      )}
    </Page>
  );
}

// Why a task is in Look at, as a word and a mark of its own: these lines
// ask the member to look, not to do a step, so they are not drawn as steps.
const attention: Record<string, { label: string; icon: Icon }> = {
  mention: { label: 'Mentioned', icon: IconAt },
  steering: { label: 'Steering', icon: IconMessage },
  unattended: { label: 'Nothing is moving', icon: IconFlag },
  driver: { label: 'You drive it', icon: IconSteeringWheel },
  manual: { label: 'Asked to look', icon: IconEye },
  overdue: { label: 'Late', icon: IconClockExclamation },
  pushed_back: { label: 'Came back no', icon: IconCornerUpLeft },
};

// sentence starts a line of text with a capital, as the server's reasons
// ("all steps done: …") do not.
const sentence = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);

const markOf: Record<Exclude<Item['kind'], 'attention'>, MarkState> = {
  ask: 'asked',
  running: 'running',
  ready: 'ready',
};

// A line of the queue: the step's mark (every one here is the member's
// turn, so all are drawn in iris; a wait step to look at is its diamond,
// red once it is late), its title, and under it the question asked, then
// the task and when it is due. How long it has waited is on the right. An
// overdue Attention item (a watcher's wait or someone's answer is late) is
// marked in red, the one place Look at spends colour.
function QueueRow({ item }: { item: Item }) {
  const tz = useTimeZone();
  const now = useNow();
  const { board } = splitPath(item.path);
  const look =
    item.kind === 'attention'
      ? (attention[item.attention_reason ?? ''] ?? {
          label: 'Look at it',
          icon: IconEye,
        })
      : undefined;
  const onTask = item.kind === 'attention' && item.path === item.task;
  // A step in a round is there because something came back no: what came
  // back is what its work is about.
  const text =
    item.kind === 'ask'
      ? item.prompt
      : item.kind === 'attention'
        ? item.attention_text && readableTimes(item.attention_text, now, tz)
        : item.round && item.pushed_back
          ? `Round ${item.round.number}: ${item.pushed_back.note}`
          : undefined;
  const looking = item.kind === 'ready' && item.step_kind === 'wait';

  return (
    <li>
      <ItemLink path={item.path}>
        <Line
          mark={
            look ? (
              <look.icon
                size={17}
                stroke={1.75}
                className={
                  item.attention_reason === 'overdue'
                    ? 'text-err'
                    : 'text-ink-3'
                }
                aria-label={look.label}
              />
            ) : looking ? (
              <StepMark
                state={item.overdue ? 'late' : 'ready'}
                kind="wait"
                tone={item.overdue ? 'late' : 'mine'}
              />
            ) : (
              <StepMark
                state={markOf[item.kind as keyof typeof markOf]}
                kind="human"
                tone="mine"
              />
            )
          }
          title={onTask ? item.task_title : item.title}
          meta={
            <time dateTime={item.since}>
              {ago(new Date(item.since), now, tz)}
            </time>
          }
        >
          {text && (
            <span className="mt-1 line-clamp-2 text-sm leading-[1.45] text-ink-2">
              {sentence(plainText(text))}
            </span>
          )}
          <LineSub>
            {item.kind === 'ask' && item.asked_by && (
              <>
                Asked by <Who who={item.asked_by} board={board} />
              </>
            )}
            {look && !text && look.label}
            {looking && !item.overdue && (
              <span className="font-medium text-primary">Did it happen?</span>
            )}
            {item.kind === 'running' &&
              item.session &&
              `In session ${item.session}`}
            {item.kind === 'ready' && item.owner === 'human' && 'Any human'}
            {item.due && <DueNote due={item.due} overdue={item.overdue} />}
            {!onTask && item.task_title}
          </LineSub>
        </Line>
      </ItemLink>
    </li>
  );
}
