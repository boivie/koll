import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useId, useState } from 'react';
import { IconSelector, IconSparkles } from '@tabler/icons-react';
import { $api } from '../api/client';
import { useMe } from '../api/me';
import { DueInput } from '../components/plan/inputs';
import { Button, ErrorLine, Page } from '../ui';

type Search = { board?: string };

export const Route = createFileRoute('/new')({
  component: NewTask,
  validateSearch: (s: Record<string, unknown>): Search => ({
    board: typeof s.board === 'string' && s.board ? s.board : undefined,
  }),
});

type Kind = 'sentence' | 'blank';

const kinds: { kind: Kind; label: string; hint: string }[] = [
  {
    kind: 'sentence',
    label: 'Describe it',
    hint: 'An agent reads it, scopes the task and proposes a plan.',
  },
  { kind: 'blank', label: 'Blank', hint: 'A title; you add the steps.' },
];

// Creating a task, as a composer: where it goes and how it starts are
// small controls along the top, the writing gets the room, and when it is
// due and Create sit at the foot. One sentence is scoped into a plan by an
// agent (the starter template); a blank task gets a title, and the person
// adds its steps.
function NewTask() {
  const search = Route.useSearch();
  const navigate = useNavigate();
  const uid = useId();
  const me = useMe();
  const boards = (me.data?.boards ?? []).filter((b) => !b.archived_at);
  const [board, setBoard] = useState(search.board ?? '');
  const chosen = boards.some((b) => b.slug === board)
    ? board
    : (boards[0]?.slug ?? '');
  const [kind, setKind] = useState<Kind>('sentence');
  const [text, setText] = useState('');
  const [due, setDue] = useState('');
  const create = $api.useMutation('post', '/api/v1/boards/{board}/tasks', {
    onSuccess: (t) =>
      void navigate({
        to: '/$board/$task',
        params: { board: t.board, task: t.slug },
      }),
  });

  const submit = () => {
    const words = text.trim();
    if (!words || !chosen) return;
    create.mutate({
      params: { path: { board: chosen } },
      body:
        kind === 'sentence'
          ? { sentence: words, due: due.trim() || undefined }
          : { title: words, due: due.trim() || undefined },
    });
  };

  const writing =
    'block w-full resize-none bg-transparent px-4 text-[17px] leading-relaxed text-ink outline-none placeholder:text-ink-3';

  return (
    <Page title="New task">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
        className="rounded-[28px] bg-surface shadow-lift"
      >
        <div className="flex flex-wrap items-center gap-2 px-3.5 pt-3.5">
          {boards.length > 1 ? (
            <label className="relative inline-flex">
              <span className="sr-only">Board</span>
              <select
                value={chosen}
                onChange={(e) => setBoard(e.target.value)}
                className="h-9 appearance-none rounded-full bg-sunken pr-8 pl-3.5 text-sm font-medium text-ink-2 outline-none hover:bg-sunken-2 focus-visible:ring-2 focus-visible:ring-primary/40"
              >
                {boards.map((b) => (
                  <option key={b.slug} value={b.slug}>
                    {b.name}
                  </option>
                ))}
              </select>
              <IconSelector
                size={14}
                className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-ink-3"
                aria-hidden
              />
            </label>
          ) : (
            boards[0] && (
              <span className="flex h-9 items-center rounded-full bg-sunken px-3.5 text-sm font-medium text-ink-2">
                {boards[0].name}
              </span>
            )
          )}
          <div
            role="radiogroup"
            aria-label="Start from"
            className="ml-auto flex rounded-full bg-sunken p-1"
          >
            {kinds.map((k) => (
              <button
                key={k.kind}
                type="button"
                role="radio"
                aria-checked={kind === k.kind}
                onClick={() => setKind(k.kind)}
                className={`inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-sm font-medium transition-colors ${kind === k.kind ? 'bg-surface text-ink shadow-[0_1px_2px_oklch(0.3_0.05_285/0.12)]' : 'text-ink-3 hover:text-ink-2'}`}
              >
                {k.kind === 'sentence' && (
                  <IconSparkles
                    size={15}
                    className={kind === k.kind ? 'text-agent' : ''}
                    aria-hidden
                  />
                )}
                {k.label}
              </button>
            ))}
          </div>
        </div>

        <label htmlFor={`${uid}-text`} className="sr-only">
          {kind === 'sentence' ? 'What do you want done?' : 'Title'}
        </label>
        {kind === 'sentence' ? (
          <textarea
            id={`${uid}-text`}
            rows={4}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) submit();
            }}
            placeholder="What do you want done? I want my house painted next year…"
            className={`${writing} pt-4 pb-2`}
            autoFocus
          />
        ) : (
          <input
            id={`${uid}-text`}
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="Task title, such as Internet is down"
            className={`${writing} pt-4 pb-3 font-medium`}
            autoFocus
          />
        )}
        <p className="px-4 pb-4 text-[13px] text-ink-3">
          {kinds.find((k) => k.kind === kind)?.hint}
        </p>

        <div className="px-4 pt-1 pb-4">
          <label
            htmlFor={`${uid}-due`}
            className="mb-1.5 block text-[13px] font-medium text-ink-2"
          >
            Due <span className="font-normal text-ink-3">(optional)</span>
          </label>
          <DueInput id={`${uid}-due`} value={due} onChange={setDue} />
          <div className="mt-4 flex items-center justify-end gap-3">
            {boards.length === 0 && me.data && (
              <p className="mr-auto text-sm text-ink-3">
                You are on no board yet. Ask an admin to add you to one.
              </p>
            )}
            <span className="hidden text-xs text-ink-3 sm:inline">
              {kind === 'sentence' && '⌘ Enter'}
            </span>
            <Button
              type="submit"
              tone="primary"
              disabled={!text.trim() || !chosen || create.isPending}
            >
              {create.isPending ? 'Creating…' : 'Create task'}
            </Button>
          </div>
          <ErrorLine error={create.error} />
        </div>
      </form>
    </Page>
  );
}
