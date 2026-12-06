import { createFileRoute } from '@tanstack/react-router';
import { IconCircleCheck } from '@tabler/icons-react';
import { $api, type schemas } from '../api/client';
import { useTimeZone } from '../api/me';
import { useNow } from '../now';
import { ago } from '../time';
import { ItemLink } from '../components/ItemLink';
import { Due, Empty, ErrorNote, Group, Loading, Page, Pill } from '../ui';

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
          icon={<IconCircleCheck size={36} stroke={1.5} />}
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

const attentionLabel: Record<string, string> = {
  mention: 'Mentioned',
  steering: 'Steering',
  unattended: 'Unattended',
  driver: 'You drive it',
  manual: 'Asked to look',
};

function QueueRow({ item }: { item: Item }) {
  const tz = useTimeZone();
  const now = useNow();
  const since = ago(new Date(item.since), now, tz);

  return (
    <li>
      <ItemLink path={item.path} overdue={item.overdue}>
        <p className="truncate text-xs text-ink-3">{item.task_title}</p>
        {item.kind !== 'attention' || item.path !== item.task ? (
          <p className="mt-0.5 font-medium leading-snug">{item.title}</p>
        ) : null}

        {item.kind === 'ask' && item.prompt && (
          <p className="mt-1.5 line-clamp-3 border-l-2 border-primary/40 pl-2.5 text-[15px] text-ink-2">
            {item.prompt}
          </p>
        )}
        {item.kind === 'attention' && (
          <p className="mt-0.5 line-clamp-2 text-[15px] text-ink-2">
            {item.attention_text || item.reason}
          </p>
        )}

        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          {item.kind === 'ask' && (
            <Pill tone="primary">asked by {item.asked_by}</Pill>
          )}
          {item.kind === 'running' && (
            <Pill tone="primary">yours, in progress</Pill>
          )}
          {item.kind === 'ready' && <Pill>{item.reason}</Pill>}
          {item.kind === 'attention' && (
            <Pill>
              {attentionLabel[item.attention_reason ?? ''] ?? 'Attention'}
            </Pill>
          )}
          <Due due={item.due} overdue={item.overdue} />
          <span className="ml-auto text-xs text-ink-3 tabular-nums">
            {since}
          </span>
        </div>
      </ItemLink>
    </li>
  );
}
