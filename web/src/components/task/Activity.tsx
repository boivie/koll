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
    <div className="overflow-hidden rounded-2xl bg-surface shadow-card">
      {q.hasNextPage && (
        <button
          type="button"
          disabled={q.isFetchingNextPage}
          onClick={() => void q.fetchNextPage()}
          className="w-full border-b border-hairline px-4 py-3 text-sm font-medium text-primary hover:bg-sunken disabled:opacity-50"
        >
          {q.isFetchingNextPage ? 'Loading…' : 'Show earlier'}
        </button>
      )}
      {entries.length === 0 ? (
        <p className="px-4 py-3 text-sm text-ink-3">Nothing yet.</p>
      ) : (
        <ul className="divide-y divide-hairline">
          {entries.map((e) => (
            <HistoryRow key={e.id} entry={e} />
          ))}
        </ul>
      )}
    </div>
  );
}
