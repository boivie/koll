import { Link } from '@tanstack/react-router';
import { useState, type ReactNode } from 'react';
import {
  IconAlertTriangle,
  IconArrowLeft,
  IconBell,
  IconChevronDown,
  IconCircleCheck,
  IconDots,
  IconPencil,
  IconPlus,
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import { useAfterWrite, type Task } from '../../api/task';
import { useNow } from '../../now';
import { ago, readableTimes } from '../../time';
import {
  Button,
  Card,
  Due,
  ErrorLine,
  inputCls,
  Pill,
  type Tone,
} from '../../ui';
import { isLinkKey } from '../../links';
import { LinkedText } from '../LinkedText';
import { Markdown } from '../Markdown';

type State = Task['state'];

const stateLabel: Record<State, string> = {
  active: 'Active',
  on_hold: 'On hold',
  done: 'Done',
  abandoned: 'Abandoned',
};

const stateTone: Record<State, Tone> = {
  active: 'primary',
  on_hold: 'warn',
  done: 'ok',
  abandoned: 'neutral',
};

// The top of a task: where it lives, its title, state, driver and due,
// and the menu that changes its state.
export function TaskHeader({ task }: { task: Task }) {
  const me = useHandle();
  const now = useNow();
  const [menu, setMenu] = useState(false);
  const overdue =
    !!task.due && task.state === 'active' && new Date(task.due) < now;
  return (
    <header className="mb-4">
      <Link
        to="/$board"
        params={{ board: task.board }}
        className="mb-2 inline-flex items-center gap-1 text-sm font-medium text-ink-3 hover:text-ink"
      >
        <IconArrowLeft size={16} aria-hidden /> {task.board}
      </Link>
      <div className="flex items-start gap-2">
        <h1 className="min-w-0 flex-1 text-2xl leading-tight font-semibold tracking-tight">
          {task.title}
        </h1>
        <button
          type="button"
          aria-label="Change the task's state"
          aria-expanded={menu}
          onClick={() => setMenu(!menu)}
          className="-mr-2 flex size-10 shrink-0 items-center justify-center rounded-xl text-ink-3 hover:bg-sunken"
        >
          <IconDots size={20} />
        </button>
      </div>
      <div className="mt-2 flex flex-wrap items-center gap-1.5">
        <Pill tone={stateTone[task.state]}>{stateLabel[task.state]}</Pill>
        <Due due={task.due} overdue={overdue} />
        <span className="text-xs text-ink-3">
          driven by {task.driver === me ? 'you' : task.driver}
        </span>
      </div>
      {task.state_reason && task.state !== 'active' && (
        <p className="mt-1.5 text-sm text-ink-2">{task.state_reason}</p>
      )}
      {menu && <StateForm task={task} onDone={() => setMenu(false)} />}
    </header>
  );
}

const stateHelp: Record<State, string> = {
  active: 'Live work: its steps show up in Needs me and agents’ queues.',
  on_hold: 'Paused: its steps are hidden from queues, keeping their state.',
  done: 'Finished.',
  abandoned: 'Given up before it was finished.',
};

function StateForm({
  task,
  onDone,
  preset,
}: {
  task: Task;
  onDone: () => void;
  preset?: State;
}) {
  const afterWrite = useAfterWrite(task.board, task.slug);
  const [state, setState] = useState<State | undefined>(preset);
  const [reason, setReason] = useState('');
  const set = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/state',
    {
      onSuccess: () => {
        onDone();
        void afterWrite();
      },
    }
  );
  const choices = (Object.keys(stateLabel) as State[]).filter(
    (s) => s !== task.state
  );
  return (
    <form
      className="mt-3 rounded-2xl bg-surface p-3 shadow-card"
      onSubmit={(e) => {
        e.preventDefault();
        if (!state) return;
        set.mutate({
          params: { path: { board: task.board, task: task.slug } },
          body: { state, reason: reason.trim() || undefined },
        });
      }}
    >
      <fieldset>
        <legend className="mb-2 text-sm font-medium text-ink-2">
          Change the task to
        </legend>
        <div className="space-y-1">
          {choices.map((s) => (
            <label
              key={s}
              className={`flex cursor-pointer items-start gap-2.5 rounded-xl p-2.5 ${state === s ? 'bg-primary-soft' : 'hover:bg-sunken'}`}
            >
              <input
                type="radio"
                name="state"
                value={s}
                checked={state === s}
                onChange={() => setState(s)}
                className="mt-1 accent-primary"
              />
              <span>
                <span className="block font-medium">{stateLabel[s]}</span>
                <span className="block text-sm text-ink-3">{stateHelp[s]}</span>
              </span>
            </label>
          ))}
        </div>
      </fieldset>
      <input
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        placeholder="Why (optional)"
        className={`${inputCls} mt-2`}
      />
      <div className="mt-2.5 flex gap-2">
        <Button type="submit" tone="primary" disabled={!state || set.isPending}>
          Save
        </Button>
        <Button tone="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
      <ErrorLine error={set.error} />
    </form>
  );
}

// The Task Brief: where things stand (summary), what is settled
// (Decisions), and the description, folded when it is long. The summary
// and the Decisions are edited in place.
export function Brief({ task }: { task: Task }) {
  const [adding, setAdding] = useState(false);
  const [editingSummary, setEditingSummary] = useState(false);
  const hasDecisions = task.decisions.length > 0;
  return (
    <Card className="divide-y divide-hairline">
      {editingSummary ? (
        <SummaryEditor task={task} onClose={() => setEditingSummary(false)} />
      ) : (
        task.summary && (
          <button
            type="button"
            onClick={() => setEditingSummary(true)}
            className="group flex w-full items-start gap-2 px-4 py-3.5 text-left"
            aria-label="Edit the summary"
          >
            <span className="min-w-0 flex-1 text-[15px] leading-relaxed text-ink">
              {task.summary}
            </span>
            <IconPencil
              size={16}
              className="mt-1 shrink-0 text-ink-3 opacity-60 group-hover:opacity-100"
              aria-hidden
            />
          </button>
        )
      )}
      {hasDecisions && (
        <ul className="py-1.5">
          {task.decisions.map((d) => (
            <DecisionRow key={d.key} task={task} d={d} />
          ))}
        </ul>
      )}
      {adding && <DecisionForm task={task} onClose={() => setAdding(false)} />}
      {task.description && <Description text={task.description} />}
      {(!adding || (!task.summary && !editingSummary)) && (
        <div className="flex flex-wrap gap-1 px-2 py-1.5">
          {!task.summary && !editingSummary && (
            <AddButton onClick={() => setEditingSummary(true)}>
              Add a summary
            </AddButton>
          )}
          {!adding && (
            <AddButton onClick={() => setAdding(true)}>
              Add a decision
            </AddButton>
          )}
        </div>
      )}
    </Card>
  );
}

function AddButton({
  onClick,
  children,
}: {
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="inline-flex items-center gap-1 rounded-lg px-2 py-1.5 text-sm font-medium text-primary hover:bg-primary-soft"
    >
      <IconPlus size={15} aria-hidden /> {children}
    </button>
  );
}

// Edits the summary against the task's version when editing began. If the
// task changed meanwhile, the newer summary is shown beside what the
// person wrote, and they choose.
function SummaryEditor({ task, onClose }: { task: Task; onClose: () => void }) {
  const afterWrite = useAfterWrite(task.board, task.slug);
  const [base, setBase] = useState(task.version);
  const [text, setText] = useState(task.summary);
  const set = $api.useMutation(
    'put',
    '/api/v1/boards/{board}/tasks/{task}/summary',
    { onSuccess: onClose, onSettled: () => afterWrite() }
  );
  const conflict = errCode(set.error) === 'conflict';
  const send = (version: number) =>
    set.mutate({
      params: { path: { board: task.board, task: task.slug } },
      body: { version, summary: text.trim() },
    });
  return (
    <form
      className="px-4 py-3"
      onSubmit={(e) => {
        e.preventDefault();
        send(base);
      }}
    >
      <label className="block">
        <span className="text-sm font-medium text-ink-2">Summary</span>
        <textarea
          rows={3}
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="Where things stand, in a sentence or three"
          className={`${inputCls} mt-1 resize-y`}
          autoFocus
        />
      </label>
      {conflict ? (
        <div className="mt-2 rounded-xl bg-warn-soft p-3 text-sm text-on-warn-soft">
          <p className="flex items-center gap-1.5 font-medium">
            <IconAlertTriangle size={16} aria-hidden />
            The task changed while you were writing
          </p>
          <p className="mt-1">Yours was not saved. The summary now reads:</p>
          <p className="mt-1 rounded-lg bg-surface/70 px-2 py-1 text-ink">
            {task.summary || <em className="text-ink-3">(empty)</em>}
          </p>
          <div className="mt-2 flex gap-2">
            <Button
              tone="primary"
              disabled={set.isPending}
              onClick={() => {
                setBase(task.version);
                send(task.version);
              }}
            >
              Use mine
            </Button>
            <Button tone="ghost" onClick={onClose}>
              Keep the newer one
            </Button>
          </div>
        </div>
      ) : (
        <>
          <div className="mt-2 flex gap-2">
            <Button type="submit" tone="primary" disabled={set.isPending}>
              Save
            </Button>
            <Button tone="ghost" onClick={onClose}>
              Cancel
            </Button>
          </div>
          <ErrorLine error={set.error} />
        </>
      )}
    </form>
  );
}

type Decision = Task['decisions'][number];

function DecisionRow({ task, d }: { task: Task; d: Decision }) {
  const [editing, setEditing] = useState(false);
  if (editing) {
    return (
      <li>
        <DecisionForm task={task} d={d} onClose={() => setEditing(false)} />
      </li>
    );
  }
  // The whole row opens the editor to a tap; the pencil is the same for the
  // keyboard. The row is no button itself, as a link in the value cannot
  // sit inside one.
  return (
    <li
      onClick={() => setEditing(true)}
      className="group grid cursor-pointer grid-cols-[minmax(0,auto)_1fr_auto] items-baseline gap-x-4 px-4 py-1.5 text-sm hover:bg-sunken/60"
    >
      <span className="truncate font-mono text-[13px] text-ink-3" title={d.key}>
        {d.key}
      </span>
      <span className="min-w-0 font-medium break-words whitespace-pre-wrap text-ink">
        <LinkedText text={d.value} />
      </span>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setEditing(true);
        }}
        aria-label={`Edit the decision ${d.key}`}
        className="self-center text-ink-3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
      >
        <IconPencil size={14} aria-hidden />
      </button>
    </li>
  );
}

// Sets one Decision: a new one (key and value) or the value of one that
// exists, which can also be removed. Decisions are last-write-wins: they
// carry no version.
function DecisionForm({
  task,
  d,
  onClose,
}: {
  task: Task;
  d?: Decision;
  onClose: () => void;
}) {
  const afterWrite = useAfterWrite(task.board, task.slug);
  const [key, setKey] = useState(d?.key ?? '');
  const [value, setValue] = useState(d?.value ?? '');
  const opts = { onSuccess: onClose, onSettled: () => afterWrite() };
  const set = $api.useMutation(
    'put',
    '/api/v1/boards/{board}/tasks/{task}/decisions/{key}',
    opts
  );
  const unset = $api.useMutation(
    'delete',
    '/api/v1/boards/{board}/tasks/{task}/decisions/{key}',
    opts
  );
  const path = { board: task.board, task: task.slug, key: key.trim() };
  const taken = !d && task.decisions.some((x) => x.key === key.trim());
  return (
    <form
      className="space-y-2 bg-canvas/60 px-4 py-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (!key.trim() || !value.trim()) return;
        set.mutate({ params: { path }, body: { value: value.trim() } });
      }}
    >
      {d ? (
        <p className="font-mono text-[13px] text-ink-3">{d.key}</p>
      ) : (
        <label className="block">
          <span className="text-sm font-medium text-ink-2">Key</span>
          <input
            value={key}
            onChange={(e) =>
              setKey(e.target.value.toLowerCase().replace(/[\s-]+/g, '_'))
            }
            placeholder="budget_sek"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            className={`${inputCls} mt-1 font-mono`}
            autoFocus
          />
          {taken && (
            <span className="mt-1 block text-xs text-ink-3">
              Exists already: saving replaces its value.
            </span>
          )}
        </label>
      )}
      <label className="block">
        {!d && <span className="text-sm font-medium text-ink-2">Value</span>}
        {isLinkKey(key) ? (
          <input
            type="url"
            inputMode="url"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            aria-label={d ? `Value of ${d.key}` : undefined}
            placeholder="https://…"
            className={`${inputCls} ${d ? '' : 'mt-1'}`}
            autoFocus={!!d}
          />
        ) : (
          <textarea
            rows={2}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            aria-label={d ? `Value of ${d.key}` : undefined}
            placeholder="45000"
            className={`${inputCls} resize-y ${d ? '' : 'mt-1'}`}
            autoFocus={!!d}
          />
        )}
      </label>
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          tone="primary"
          disabled={!key.trim() || !value.trim() || set.isPending}
        >
          Save
        </Button>
        <Button tone="ghost" onClick={onClose}>
          Cancel
        </Button>
        {d && (
          <Button
            tone="danger"
            className="ml-auto"
            disabled={unset.isPending}
            onClick={() => unset.mutate({ params: { path } })}
          >
            <IconTrash size={16} aria-hidden /> Remove
          </Button>
        )}
      </div>
      <ErrorLine error={set.error ?? unset.error} />
    </form>
  );
}

// Long descriptions fold: a returning reader wants the summary, not the
// full brief every time.
function isLong(text: string): boolean {
  return text.length > 280 || text.split('\n').length > 6;
}

function Description({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  const long = isLong(text);
  return (
    <div className="px-4 py-3.5">
      <div className={long && !open ? 'relative max-h-24 overflow-hidden' : ''}>
        <Markdown className="text-sm text-ink-2">{text}</Markdown>
        {long && !open && (
          <div className="absolute inset-x-0 bottom-0 h-10 bg-gradient-to-t from-surface" />
        )}
      </div>
      {long && (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="mt-1.5 inline-flex items-center gap-1 text-sm font-medium text-primary"
        >
          {open ? 'Show less' : 'Show the full description'}
          <IconChevronDown
            size={15}
            className={open ? 'rotate-180' : ''}
            aria-hidden
          />
        </button>
      )}
    </div>
  );
}

// Who is asked to look at the task, and why. The member's own items can be
// cleared here once seen; any write on the task clears them too.
export function AttentionCard({ task }: { task: Task }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const afterWrite = useAfterWrite(task.board, task.slug);
  const ack = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/ack',
    {
      onSuccess: () => afterWrite(),
    }
  );
  const mine = task.attention.filter((a) => a.member === me);
  const others = task.attention.filter((a) => a.member !== me);
  const [finish, setFinish] = useState(false);
  if (task.attention.length === 0) return null;

  // Every step finished and the task waiting on its driver: the next move
  // is usually to call it done, so that is one tap away.
  const allDone =
    task.state === 'active' &&
    task.sections.some((s) => s.steps.length > 0) &&
    task.sections.every((s) =>
      s.steps.every((st) => st.state === 'done' || st.state === 'dropped')
    );

  return (
    <div className="space-y-2">
      {mine.length > 0 && (
        <div className="rounded-2xl bg-warn-soft p-4 text-on-warn-soft">
          <p className="flex items-center gap-1.5 text-[13px] font-semibold">
            <IconBell size={16} aria-hidden /> For you
          </p>
          <ul className="mt-1.5 space-y-1 text-[15px] text-ink">
            {mine.map((a) => (
              <li key={a.id}>
                {attentionText(a, task, now, tz)}
                <span className="ml-1.5 text-xs text-ink-3">
                  {ago(new Date(a.created_at), now, tz)}
                </span>
              </li>
            ))}
          </ul>
          <div className="mt-3 flex flex-wrap gap-2">
            {allDone && task.driver === me && (
              <Button tone="primary" onClick={() => setFinish(true)}>
                <IconCircleCheck size={16} aria-hidden /> Mark the task done
              </Button>
            )}
            <Button
              tone={allDone && task.driver === me ? 'ghost' : 'neutral'}
              className="bg-surface/70"
              disabled={ack.isPending}
              onClick={() =>
                ack.mutate({
                  params: { path: { board: task.board, task: task.slug } },
                })
              }
            >
              Got it
            </Button>
          </div>
          <ErrorLine error={ack.error} />
          {finish && (
            <StateForm
              task={task}
              preset="done"
              onDone={() => setFinish(false)}
            />
          )}
        </div>
      )}
      {others.length > 0 && (
        <p className="px-1 text-sm text-ink-3">
          Also asked to look:{' '}
          {others.map((a, i) => (
            <span key={a.id}>
              {i > 0 && ', '}
              <span className="font-medium text-ink-2">{a.member}</span>
              {a.reason_text ? ` (${attentionText(a, task, now, tz)})` : ''}
            </span>
          ))}
        </p>
      )}
    </div>
  );
}

// attentionText is an Attention item's reason as the member reads it: its
// times in their zone, and an overdue item names the step it is about.
function attentionText(
  a: Task['attention'][number],
  task: Task,
  now: Date,
  tz: string
): string {
  const text = readableTimes(a.reason_text || a.reason, now, tz);
  if (a.reason !== 'overdue' || !a.step) return text;
  const step = task.sections
    .flatMap((s) => s.steps)
    .find((s) => s.path === a.step);
  return step ? `${step.title}: ${text}` : text;
}
