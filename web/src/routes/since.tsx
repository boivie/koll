import { createFileRoute, Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { IconChecks, IconHistory } from '@tabler/icons-react';
import { $api, splitPath } from '../api/client';
import { HistoryRow } from '../components/HistoryRow';
import { BoardMark } from '../components/BoardMark';
import { sinceCount } from '../history';
import {
  Count,
  Empty,
  ErrorLine,
  ErrorNote,
  Heading,
  Lines,
  Loading,
  Page,
} from '../ui';

export const Route = createFileRoute('/since')({ component: Since });

// What changed on the member's boards since they last marked it seen,
// grouped by task, without their own changes. Nothing is marked seen by
// looking: the member marks what the page shows, up to its last_id, so a
// change that arrives while the page is open is not skipped (the page
// refetches on live updates, and last_id moves with what is shown).
function Since() {
  const qc = useQueryClient();
  const q = $api.useQuery('get', '/api/v1/me/since');
  const seen = $api.useMutation('post', '/api/v1/me/since/seen', {
    onSuccess: () =>
      qc.invalidateQueries({
        predicate: (x) => x.queryKey[1] === '/api/v1/me/since',
      }),
  });
  const tasks = q.data?.tasks ?? [];
  const count = sinceCount(tasks);
  const lastId = q.data?.last_id ?? 0;
  const cursor = q.data?.cursor ?? 0;

  // A page that went through entries yet shows none (only the member's own
  // changes and bookkeeping) has nothing to read: it is marked seen by
  // itself, so a long run of one's own changes never hides what follows.
  const autoMarked = useRef(0);
  const { mutate } = seen;
  useEffect(() => {
    if (
      q.data &&
      count === 0 &&
      lastId > cursor &&
      autoMarked.current < lastId
    ) {
      autoMarked.current = lastId;
      mutate({ body: { up_to: lastId } });
    }
  }, [q.data, count, lastId, cursor, mutate]);

  return (
    <Page
      title="Since you last looked"
      count={count}
      sub="Changes on your boards by others, oldest first"
    >
      {q.isPending ? (
        <Loading />
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : count === 0 ? (
        <Empty
          icon={<IconHistory size={32} stroke={1.5} />}
          title="You are up to date"
        >
          Steps completed, plan changes, Decisions and comments by others show
          up here until you mark them as seen.
        </Empty>
      ) : (
        <>
          {tasks.map((t) => {
            const { board, task } = splitPath(t.task);
            return (
              <section key={t.task}>
                <Heading>
                  <Link
                    to="/$board/$task"
                    params={{ board, task }}
                    className="-mx-2 flex min-w-0 items-center gap-2 rounded-full px-2 py-1 transition-colors hover:bg-sunken"
                  >
                    <BoardMark slug={board} size={20} />
                    <span className="truncate">{t.title}</span>
                  </Link>
                  <Count n={t.entries?.length ?? 0} />
                </Heading>
                <Lines>
                  {(t.entries ?? []).map((e) => (
                    <HistoryRow key={e.id} entry={e} task={t.task} />
                  ))}
                </Lines>
              </section>
            );
          })}
          {/* Kept in reach while the list scrolls: a small pill floating
              over the foot of the page, not a bar across it. */}
          <div className="pointer-events-none sticky bottom-20 flex flex-col items-center md:bottom-6">
            <button
              type="button"
              disabled={seen.isPending}
              onClick={() => seen.mutate({ body: { up_to: lastId } })}
              className="pointer-events-auto inline-flex h-10 items-center gap-2 rounded-full bg-ink px-4 text-sm font-medium text-surface shadow-lg transition-opacity active:opacity-90 disabled:opacity-60"
            >
              <IconChecks size={17} aria-hidden />
              {q.data?.more
                ? `Mark ${count} as seen, show more`
                : `Mark ${count === 1 ? 'it' : `all ${count}`} as seen`}
            </button>
            <div className="pointer-events-auto rounded-full bg-canvas px-3">
              <ErrorLine error={seen.error ?? undefined} />
            </div>
          </div>
        </>
      )}
    </Page>
  );
}
