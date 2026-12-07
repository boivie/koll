import { useState } from 'react';
import { IconHistory } from '@tabler/icons-react';
import { $api } from '../../api/client';
import { chronological } from '../../history';
import { Button, ErrorNote, Heading, Loading } from '../../ui';
import { HistoryRow } from '../HistoryRow';

const PAGE = 50;

// The task's activity log: every change with its reason, refused
// completions included, oldest first. It is folded until asked for, then
// shows the newest page, with older pages one tap away.
export function Activity({ board, task }: { board: string; task: string }) {
  const [open, setOpen] = useState(false);
  return (
    <section>
      <Heading>Activity</Heading>
      {open ? (
        <Log board={board} task={task} />
      ) : (
        <Button className="w-full" onClick={() => setOpen(true)}>
          <IconHistory size={16} aria-hidden />
          Show the activity log
        </Button>
      )}
    </section>
  );
}

function Log({ board, task }: { board: string; task: string }) {
  const q = $api.useInfiniteQuery(
    'get',
    '/api/v1/boards/{board}/tasks/{task}/history',
    { params: { path: { board, task }, query: { limit: PAGE } } },
    {
      pageParamName: 'before',
      initialPageParam: 0,
      // No before means there is no older page.
      getNextPageParam: (last) => last.before || undefined,
    }
  );
  if (q.isPending) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const entries = chronological(q.data.pages);
  return (
    <div className="rounded-2xl bg-surface p-1.5 shadow-card">
      {q.hasNextPage && (
        <button
          type="button"
          disabled={q.isFetchingNextPage}
          onClick={() => void q.fetchNextPage()}
          className="w-full rounded-lg px-2.5 py-2 text-left text-sm font-medium text-primary hover:bg-sunken/70 disabled:opacity-50"
        >
          {q.isFetchingNextPage ? 'Loading…' : 'Show earlier'}
        </button>
      )}
      {entries.length === 0 ? (
        <p className="px-2.5 py-2 text-sm text-ink-3">Nothing yet.</p>
      ) : (
        <ul>
          {entries.map((e) => (
            <HistoryRow key={e.id} entry={e} task={`${board}/${task}`} />
          ))}
        </ul>
      )}
    </div>
  );
}
