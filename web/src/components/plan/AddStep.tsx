import { useId, useRef, useState, type ReactNode } from 'react';
import { IconPlus } from '@tabler/icons-react';
import { $api } from '../../api/client';
import { useHandle } from '../../api/me';
import { useAfterWrite } from '../../api/task';
import { Button, ErrorLine, inputCls } from '../../ui';
import type { StepKind } from '../../task/waits';
import { OwnerSelect } from './inputs';

const kinds: { kind: StepKind; label: string }[] = [
  { kind: 'work', label: 'Step' },
  { kind: 'wait', label: 'Wait' },
  { kind: 'timer', label: 'Timer' },
];

// A wait's due counted from its turn: in a week until the person says
// otherwise.
const dueChips = [
  ['in 3 days', '3d'],
  ['in a week', '1w'],
  ['in 2 weeks', '2w'],
] as const;

const placeholder: Record<StepKind, string> = {
  work: 'What needs doing?',
  wait: 'What has to happen? (PR merged)',
  timer: 'What time passes? (Paint dries)',
};

const hint: Record<StepKind, string> = {
  work: '',
  wait: 'It starts waiting when the steps before it are finished; a due like 5d counts from then. Whoever looks says when it happened.',
  timer:
    'It starts when the steps before it are finished, and the clock completes it.',
};

// isDuration: a length of time as Koll reads one (30m, 2h, 5d, 1w), rather
// than a time.
function isDuration(s: string): boolean {
  return /^\s*\d+[mhdw]\s*$/i.test(s);
}

function Labelled({
  label,
  id,
  children,
}: {
  label: string;
  id: string;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0">
      <label htmlFor={id} className="mb-1 block text-sm text-ink-3">
        {label}
      </label>
      {children}
    </div>
  );
}

// Adds steps one after another: type a title, press Enter, type the next.
// A step is work, a wait or a timer, with the times each needs: a wait has
// a due (in a week, until the person says otherwise) and may be looked at
// more often; a timer lasts a while or runs until a time. A step or a wait
// a person adds here is for them unless they choose someone else; the rest
// (description, after) is set by editing it.
export function AddStep({
  board,
  task,
  section,
  startOpen,
}: {
  board: string;
  task: string;
  section: string;
  startOpen?: boolean;
}) {
  const me = useHandle();
  const uid = useId();
  const afterWrite = useAfterWrite(board, task);
  const [open, setOpen] = useState(!!startOpen);
  const [title, setTitle] = useState('');
  const [owner, setOwner] = useState<string>();
  const [kind, setKind] = useState<StepKind>('work');
  const [due, setDue] = useState('1w');
  const [every, setEvery] = useState('');
  const [time, setTime] = useState('');
  const input = useRef<HTMLInputElement>(null);
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps',
    {
      onSuccess: () => {
        setTitle('');
        input.current?.focus();
      },
      onSettled: () => afterWrite(),
    }
  );

  const ready =
    kind === 'wait' ? !!due.trim() : kind === 'timer' ? !!time.trim() : true;

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-10 w-full items-center gap-2.5 rounded-lg px-2.5 text-left text-sm font-medium text-primary hover:bg-primary-soft/60"
      >
        <span className="flex w-[18px] justify-center">
          <IconPlus size={16} stroke={2.25} aria-hidden />
        </span>
        Add a step
      </button>
    );
  }
  return (
    <form
      className="px-2.5 py-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (!title.trim() || add.isPending) return;
        add.mutate({
          params: { path: { board, task } },
          body: {
            title: title.trim(),
            section,
            kind,
            ...(kind !== 'timer' && { owner: owner ?? me ?? '' }),
            ...(kind === 'wait' && {
              ...(isDuration(due)
                ? { within: due.trim() }
                : { due: due.trim() }),
              every: every.trim(),
            }),
            ...(kind === 'timer' &&
              (isDuration(time)
                ? { for: time.trim() }
                : { until: time.trim() })),
          },
        });
      }}
    >
      <label htmlFor={`${uid}-title`} className="sr-only">
        New step
      </label>
      <div className="flex gap-2">
        <input
          id={`${uid}-title`}
          ref={input}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') setOpen(false);
          }}
          placeholder={placeholder[kind]}
          autoFocus={!startOpen}
          enterKeyHint="done"
          className={`${inputCls} min-w-0 flex-1`}
        />
        <Button
          type="submit"
          tone="primary"
          className="h-auto"
          disabled={!title.trim() || add.isPending || !ready}
        >
          Add
        </Button>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-2">
        <div
          role="radiogroup"
          aria-label="Kind of step"
          className="flex rounded-lg bg-sunken p-0.5"
        >
          {kinds.map((k) => (
            <button
              key={k.kind}
              type="button"
              role="radio"
              aria-checked={kind === k.kind}
              onClick={() => setKind(k.kind)}
              className={`rounded-md px-2.5 py-1 text-sm font-medium ${kind === k.kind ? 'bg-surface text-ink shadow-card' : 'text-ink-3 hover:text-ink'}`}
            >
              {k.label}
            </button>
          ))}
        </div>
        {!startOpen && (
          <Button
            tone="ghost"
            className="ml-auto"
            onClick={() => setOpen(false)}
          >
            Close
          </Button>
        )}
      </div>
      <div className="mt-2 grid gap-2 sm:grid-cols-2">
        {kind !== 'timer' && (
          <Labelled
            label={kind === 'wait' ? 'Who looks' : 'For'}
            id={`${uid}-owner`}
          >
            <OwnerSelect
              id={`${uid}-owner`}
              board={board}
              value={owner ?? me ?? ''}
              onChange={setOwner}
            />
          </Labelled>
        )}
        {kind === 'wait' && (
          <>
            <Labelled label="Due" id={`${uid}-due`}>
              <input
                id={`${uid}-due`}
                value={due}
                onChange={(e) => setDue(e.target.value)}
                placeholder="5d, or fri 09:00"
                className={inputCls}
              />
              <div className="mt-1.5 flex flex-wrap gap-1.5">
                {dueChips.map(([label, v]) => (
                  <button
                    key={v}
                    type="button"
                    onClick={() => setDue(v)}
                    className={`rounded-full px-2.5 py-1 text-xs font-medium ${due === v ? 'bg-ink text-surface' : 'bg-surface text-ink-2 shadow-card hover:text-ink'}`}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </Labelled>
            <Labelled label="Look every" id={`${uid}-every`}>
              <input
                id={`${uid}-every`}
                value={every}
                onChange={(e) => setEvery(e.target.value)}
                placeholder="Optional, such as 2d"
                className={inputCls}
              />
            </Labelled>
          </>
        )}
        {kind === 'timer' && (
          <Labelled label="Lasts, or until" id={`${uid}-time`}>
            <input
              id={`${uid}-time`}
              value={time}
              onChange={(e) => setTime(e.target.value)}
              placeholder="2d, or 2027-05-01"
              className={inputCls}
            />
          </Labelled>
        )}
      </div>
      {kind !== 'work' && (
        <p className="mt-1.5 text-xs text-ink-3">{hint[kind]}</p>
      )}
      <ErrorLine error={add.error} />
    </form>
  );
}
