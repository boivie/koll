import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useId, useState } from 'react';
import { IconPencil, IconSparkles } from '@tabler/icons-react';
import { $api } from '../api/client';
import { useMe } from '../api/me';
import { DueInput, FormRow } from '../components/plan/inputs';
import { Button, Card, ErrorLine, inputCls, Page } from '../ui';

type Search = { board?: string };

export const Route = createFileRoute('/new')({
  component: NewTask,
  validateSearch: (s: Record<string, unknown>): Search => ({
    board: typeof s.board === 'string' && s.board ? s.board : undefined,
  }),
});

type Kind = 'sentence' | 'blank';

// Creating a task: one sentence, which an agent scopes into a plan (the
// starter template), or a blank task with a title, whose steps the person
// adds themselves.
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

  const choice = (k: Kind) =>
    `flex flex-1 items-start gap-2.5 rounded-xl p-3 text-left ring-1 transition-colors ${kind === k ? 'bg-primary-soft ring-primary/40' : 'bg-surface ring-hairline hover:bg-sunken/60'}`;

  return (
    <Page
      title="New task"
      sub={boards.length === 1 ? `On ${boards[0].name}` : undefined}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <Card className="space-y-4 p-4">
          {boards.length > 1 && (
            <FormRow label="Board" htmlFor={`${uid}-board`}>
              <select
                id={`${uid}-board`}
                value={chosen}
                onChange={(e) => setBoard(e.target.value)}
                className={inputCls}
              >
                {boards.map((b) => (
                  <option key={b.slug} value={b.slug}>
                    {b.name}
                  </option>
                ))}
              </select>
            </FormRow>
          )}

          <fieldset>
            <legend className="mb-1.5 text-sm font-medium text-ink-2">
              Start from
            </legend>
            <div className="flex flex-col gap-2 sm:flex-row">
              <button
                type="button"
                aria-pressed={kind === 'sentence'}
                className={choice('sentence')}
                onClick={() => setKind('sentence')}
              >
                <IconSparkles
                  size={20}
                  className="mt-0.5 shrink-0 text-primary"
                  aria-hidden
                />
                <span>
                  <span className="block font-medium">One sentence</span>
                  <span className="block text-sm text-ink-3">
                    An agent scopes it and proposes a plan.
                  </span>
                </span>
              </button>
              <button
                type="button"
                aria-pressed={kind === 'blank'}
                className={choice('blank')}
                onClick={() => setKind('blank')}
              >
                <IconPencil
                  size={20}
                  className="mt-0.5 shrink-0 text-ink-2"
                  aria-hidden
                />
                <span>
                  <span className="block font-medium">Blank</span>
                  <span className="block text-sm text-ink-3">
                    A title; you add the steps yourself.
                  </span>
                </span>
              </button>
            </div>
          </fieldset>

          {kind === 'sentence' ? (
            <FormRow label="What do you want done?" htmlFor={`${uid}-text`}>
              <textarea
                id={`${uid}-text`}
                rows={3}
                value={text}
                onChange={(e) => setText(e.target.value)}
                placeholder="I want my house painted next year"
                className={`${inputCls} resize-y`}
                autoFocus
              />
            </FormRow>
          ) : (
            <FormRow label="Title" htmlFor={`${uid}-text`}>
              <input
                id={`${uid}-text`}
                value={text}
                onChange={(e) => setText(e.target.value)}
                placeholder="Internet is down"
                className={inputCls}
                autoFocus
              />
            </FormRow>
          )}

          <FormRow label="Due (optional)" htmlFor={`${uid}-due`}>
            <DueInput id={`${uid}-due`} value={due} onChange={setDue} />
          </FormRow>

          <div>
            <Button
              type="submit"
              tone="primary"
              big
              className="w-full"
              disabled={!text.trim() || !chosen || create.isPending}
            >
              {create.isPending ? 'Creating…' : 'Create the task'}
            </Button>
            <ErrorLine error={create.error} />
            {boards.length === 0 && me.data && (
              <p className="mt-2 text-sm text-ink-3">
                You are on no board yet. Ask an admin to add you to one.
              </p>
            )}
          </div>
        </Card>
      </form>
    </Page>
  );
}
