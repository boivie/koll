import { Link } from '@tanstack/react-router';
import { useState, type CSSProperties, type ReactNode } from 'react';
import {
  IconAlertTriangle,
  IconBell,
  IconCalendarDue,
  IconChevronDown,
  IconCircleCheck,
  IconPencil,
  IconPlus,
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode } from '../../api/client';
import { useHandle, useMe, useTimeZone } from '../../api/me';
import { useAfterWrite, useMember, type Task } from '../../api/task';
import { useNow } from '../../now';
import { ago, inputTime, moment, readableTimes, shortDate } from '../../time';
import { ownerText, progress, whoseTurn } from '../../task/logic';
import { InRail } from '../../rail';
import {
  Button,
  ErrorLine,
  inputCls,
  Part,
  PartAction,
  partActionCls,
} from '../../ui';
import { isLinkKey } from '../../links';
import { LinkedText } from '../LinkedText';
import { Avatar } from '../Avatar';
import { People } from './People';
import { boardHue } from '../../boards';
import { BoardMark, BoardWash } from '../BoardMark';
import { Fold } from '../Fold';
import { Markdown } from '../Markdown';
import { TaskMark } from '../step/StepState';

type State = Task['state'];

const stateLabel: Record<State, string> = {
  active: 'Active',
  on_hold: 'On hold',
  done: 'Done',
  abandoned: 'Abandoned',
};

// The top of a task: the board it is on, its title, the summary under it,
// and, where there is no column beside the page for them, its properties
// on one quiet line. Its state is changed from there, or from the column.
export function TaskHeader({
  task,
  properties,
}: {
  task: Task;
  properties: boolean; // show the properties line: there is no column
}) {
  const [changing, setChanging] = useState(false);
  const hue = boardHue(task.board);
  return (
    <header>
      <BoardWash hue={hue} />
      <BoardLink board={task.board} />
      <h1 className="mt-3 text-[28px] leading-[1.15] font-semibold tracking-[-0.025em] text-balance text-ink sm:text-[32px]">
        {task.title}
      </h1>
      {task.state_reason && task.state !== 'active' && (
        <p className="mt-2 text-[15px] text-ink-2">{task.state_reason}</p>
      )}
      <Summary task={task} hue={hue} />
      {properties && (
        <>
          <PropertyLine
            task={task}
            changing={changing}
            onChange={() => setChanging(!changing)}
          />
          {changing && (
            <StateForm task={task} onDone={() => setChanging(false)} />
          )}
        </>
      )}
    </header>
  );
}

// The board a task is on, by its mark and name: the way back to it.
function BoardLink({ board }: { board: string }) {
  const name = useMe().data?.boards?.find((b) => b.slug === board)?.name;
  return (
    <Link
      to="/$board"
      params={{ board }}
      className="-ml-1.5 inline-flex h-8 items-center gap-2 rounded-full pr-3 pl-1.5 text-[13px] font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink"
    >
      <BoardMark slug={board} name={name} size={20} />
      {name ?? board}
    </Link>
  );
}

// The face of a task's state: its mark (how far the plan has come, or
// paused, done, dropped) and its word. It opens the form that changes it.
function StateButton({
  task,
  changing,
  onChange,
  className = '',
}: {
  task: Task;
  changing: boolean;
  onChange: () => void;
  className?: string;
}) {
  const p = progress(task.sections.flatMap((s) => s.steps));
  return (
    <button
      type="button"
      aria-label={`State: ${stateLabel[task.state]}. Change the task's state`}
      aria-expanded={changing}
      onClick={onChange}
      className={`inline-flex h-8 items-center gap-2 rounded-full px-2.5 font-medium text-ink transition-colors hover:bg-sunken aria-expanded:bg-sunken ${className}`}
    >
      <TaskMark state={task.state} done={p.done} total={p.total} size={16} />
      {stateLabel[task.state]}
      <IconChevronDown size={14} className="text-ink-3" aria-hidden />
    </button>
  );
}

// The properties on a phone: state (a button), whose turn it is when it
// is the member's, the due date and the driver, on one line that wraps.
function PropertyLine({
  task,
  changing,
  onChange,
}: {
  task: Task;
  changing: boolean;
  onChange: () => void;
}) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(task.board);
  const mine = whoseTurn(
    task.sections.flatMap((s) => s.steps),
    me
  ).find((t) => t.who === me);
  const overdue =
    !!task.due && task.state === 'active' && new Date(task.due) < now;
  return (
    <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-ink-2">
      <StateButton
        task={task}
        changing={changing}
        onChange={onChange}
        className="-ml-2.5"
      />
      {mine && (
        <span className="font-medium text-primary">
          Your turn{mine.steps > 1 ? ` · ${mine.steps} steps` : ''}
        </span>
      )}
      {task.due && (
        <span
          className={`inline-flex items-center gap-1.5 ${overdue ? 'font-medium text-err' : ''}`}
        >
          <IconCalendarDue size={15} className="opacity-70" aria-hidden />
          {overdue ? 'Overdue, ' : 'Due '}
          {shortDate(new Date(task.due), now, tz)}
        </span>
      )}
      <span className="inline-flex items-center gap-1.5">
        <Avatar who={task.driver} member={member(task.driver)} size={18} />
        Driven by {ownerText(task.driver, me)}
      </span>
    </div>
  );
}

// The column beside a task on a wide screen, as an issue tracker keeps
// one: the task's properties, then its Decisions, then whatever else the
// page hands it (the case file, sessions). Labels on the left, values on
// the right, no card around them.
export function TaskRail({
  task,
  children,
}: {
  task: Task;
  children?: ReactNode;
}) {
  return (
    <aside
      aria-label="About the task"
      className="sticky top-14 -mx-3 max-h-[calc(100dvh-3.5rem)] space-y-8 self-start overflow-y-auto overscroll-contain px-3 pt-1 pb-10 [scrollbar-width:thin]"
    >
      <InRail.Provider value={true}>
        <Properties task={task} />
        <People board={task.board} task={task.slug} />
        <AskedToLook task={task} />
        <Decisions task={task} stacked />
        {children}
      </InRail.Provider>
    </aside>
  );
}

function Properties({ task }: { task: Task }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(task.board);
  const [changing, setChanging] = useState(false);
  const steps = task.sections.flatMap((s) => s.steps);
  const p = progress(steps);
  const turn = task.state === 'active' ? whoseTurn(steps, me) : [];
  const overdue =
    !!task.due && task.state === 'active' && new Date(task.due) < now;
  return (
    <div>
      <dl className="text-sm">
        <Property label="State">
          <StateButton
            task={task}
            changing={changing}
            onChange={() => setChanging(!changing)}
            className="-ml-2.5"
          />
        </Property>
        {turn.length > 0 && (
          <Property label="Turn">
            <span className="flex flex-col gap-1.5 py-1.5">
              {turn.map((t) => (
                <span key={t.who} className="flex items-center gap-2">
                  {t.who ? (
                    <Avatar who={t.who} member={member(t.who)} size={20} />
                  ) : (
                    <span className="size-5 rounded-full border border-dashed border-ink-3/60" />
                  )}
                  <span
                    className={
                      t.who === me ? 'font-medium text-primary' : 'text-ink'
                    }
                  >
                    {t.who === me ? 'You' : ownerText(t.who, me)}
                  </span>
                  <span className="text-ink-3 tabular-nums">
                    {t.steps} {t.steps === 1 ? 'step' : 'steps'}
                  </span>
                </span>
              ))}
            </span>
          </Property>
        )}
        <Property label="Driver">
          <Avatar who={task.driver} member={member(task.driver)} size={20} />
          <span>{task.driver === me ? 'You' : task.driver}</span>
        </Property>
        {task.due && (
          <Property label="Due">
            <span className={overdue ? 'font-medium text-err' : ''}>
              {shortDate(new Date(task.due), now, tz)}
              {overdue && ', overdue'}
            </span>
          </Property>
        )}
        {p.total > 0 && (
          <Property label="Progress">
            <span
              className="h-1.5 w-16 overflow-hidden rounded-full bg-sunken-2"
              aria-hidden
            >
              <span
                className="block h-full rounded-full bg-ok"
                style={{ width: `${(p.done / p.total) * 100}%` }}
              />
            </span>
            <span className="text-ink-2 tabular-nums">
              {p.done} of {p.total}
            </span>
          </Property>
        )}
      </dl>
      {changing && <StateForm task={task} onDone={() => setChanging(false)} />}
    </div>
  );
}

function Property({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[4.75rem_minmax(0,1fr)] items-start gap-x-3">
      <dt className="py-2 text-[13px] leading-4 text-ink-3">{label}</dt>
      <dd className="flex min-h-8 min-w-0 items-center gap-2">{children}</dd>
    </div>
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
  const now = useNow();
  const tz = useTimeZone();
  const [state, setState] = useState<State | undefined>(preset);
  const [reason, setReason] = useState('');
  const [at, setAt] = useState('');
  const ends = state === 'done' || state === 'abandoned';
  const last = lastFinished(task);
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
      className="mt-3 rounded-[22px] bg-surface p-3 shadow-lift"
      onSubmit={(e) => {
        e.preventDefault();
        if (!state) return;
        set.mutate({
          params: { path: { board: task.board, task: task.slug } },
          body: {
            state,
            reason: reason.trim() || undefined,
            at: (ends && at.trim()) || undefined,
          },
        });
      }}
    >
      <fieldset>
        <legend className="mb-2 px-1 text-sm font-medium text-ink-2">
          Change the task to
        </legend>
        <div className="space-y-1">
          {choices.map((s) => (
            <label
              key={s}
              className={`flex cursor-pointer items-start gap-2.5 rounded-2xl p-2.5 transition-colors ${state === s ? 'bg-primary-soft' : 'hover:bg-sunken'}`}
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
      {ends && (
        <div className="mt-2">
          <label className="block">
            <span className="px-1 text-sm font-medium text-ink-2">
              Finished
            </span>
            <input
              value={at}
              onChange={(e) => setAt(e.target.value)}
              placeholder="Now, or earlier: 2027-03-01 17:00"
              className={`${inputCls} mt-1`}
            />
          </label>
          {last && (
            <button
              type="button"
              onClick={() => setAt(inputTime(last, tz))}
              className="mt-1.5 rounded-full bg-sunken px-3 py-1 text-xs font-medium text-ink-2 transition-colors hover:text-ink"
            >
              When the last step finished, {moment(last, now, tz)}
            </button>
          )}
          <p className="mt-1 px-1 text-xs text-ink-3">
            Marking it late? Where the time went ends when it really finished.
          </p>
        </div>
      )}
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

// lastFinished is when the task's last step was done or dropped, if any
// was: usually when the work really finished, for a task marked done late.
function lastFinished(task: Task): Date | undefined {
  let last: Date | undefined;
  for (const sec of task.sections) {
    for (const st of sec.steps) {
      if (!st.finished_at) continue;
      const t = new Date(st.finished_at);
      if (!last || t > last) last = t;
    }
  }
  return last;
}

// Where the task stands: the summary, right under the title, on a card of
// the board's own colour: bright and muted, a container of the wash behind
// it, so the one paragraph every visit reads is found before anything
// else, and the ink on it keeps its full contrast. A tap edits it; with
// none yet, a way to add one.
function Summary({ task, hue }: { task: Task; hue: number }) {
  const [editing, setEditing] = useState(false);
  if (editing) {
    return (
      <div className="mt-4">
        <SummaryEditor task={task} onClose={() => setEditing(false)} />
      </div>
    );
  }
  if (!task.summary) {
    return (
      <div className="mt-3">
        <AddButton onClick={() => setEditing(true)}>Add a summary</AddButton>
      </div>
    );
  }
  return (
    <button
      type="button"
      onClick={() => setEditing(true)}
      title="Edit the summary"
      style={{ '--hue': hue } as CSSProperties}
      className="group relative mt-4 block w-full rounded-[22px] bg-[oklch(0.95_0.04_var(--hue))] px-4 pt-3 pb-3.5 text-left transition-colors hover:bg-[oklch(0.935_0.05_var(--hue))] sm:px-5"
    >
      <span className="mb-1 flex items-center justify-between text-[12.5px] font-semibold text-[oklch(0.44_0.1_var(--hue))]">
        Summary
        <IconPencil
          size={15}
          className="opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
          aria-hidden
        />
      </span>
      <span className="block text-base leading-[1.55] text-pretty text-ink sm:text-[17px]">
        {task.summary}
      </span>
    </button>
  );
}

// The Decisions: lasting facts, key and value, and a way to add one. In
// the column beside the page (stacked) the value goes under its key, as
// the column is narrow; in the page the two share a line.
export function Decisions({
  task,
  stacked,
}: {
  task: Task;
  stacked?: boolean;
}) {
  const [adding, setAdding] = useState(false);
  const has = task.decisions.length > 0;
  return (
    <Part
      title="Decisions"
      action={
        !adding && (
          <PartAction
            onClick={() => setAdding(true)}
            aria-label="Add a decision"
          >
            <IconPlus size={15} aria-hidden /> Add
          </PartAction>
        )
      }
    >
      {has && (
        <ul className="-mx-3">
          {task.decisions.map((d) => (
            <DecisionRow key={d.key} task={task} d={d} stacked={stacked} />
          ))}
        </ul>
      )}
      {adding && <DecisionForm task={task} onClose={() => setAdding(false)} />}
    </Part>
  );
}

// A quiet way to add what a part does not have yet: ink, not the accent,
// which is kept for what is the member's turn.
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
      className={`${partActionCls} -ml-3`}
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
      className="-mx-3 rounded-[22px] bg-surface p-3 shadow-lift"
      onSubmit={(e) => {
        e.preventDefault();
        send(base);
      }}
    >
      <label className="block">
        <span className="px-1 text-sm font-medium text-ink-2">Summary</span>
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
        <div className="mt-2 rounded-2xl bg-warn-soft p-3 text-sm text-on-warn-soft">
          <p className="flex items-center gap-1.5 font-medium">
            <IconAlertTriangle size={16} aria-hidden />
            The task changed while you were writing
          </p>
          <p className="mt-1">Yours was not saved. The summary now reads:</p>
          <p className="mt-1 rounded-xl bg-surface/70 px-2.5 py-1.5 text-ink">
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

function DecisionRow({
  task,
  d,
  stacked,
}: {
  task: Task;
  d: Decision;
  stacked?: boolean;
}) {
  const [editing, setEditing] = useState(false);
  if (editing) {
    return (
      <li className="px-3">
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
      className={`group grid cursor-pointer items-baseline gap-x-4 rounded-xl px-3 text-sm transition-colors hover:bg-sunken ${stacked ? 'grid-cols-[1fr_auto] py-1.5' : 'grid-cols-[minmax(0,auto)_1fr_auto] py-1.5'}`}
    >
      <span
        className={`truncate font-mono text-[12.5px] text-ink-3 ${stacked ? 'col-start-1 row-start-1' : ''}`}
        title={d.key}
      >
        {d.key}
      </span>
      <span
        className={`min-w-0 font-medium break-words whitespace-pre-wrap text-ink ${stacked ? 'col-start-1 row-start-2' : ''}`}
      >
        <LinkedText text={d.value} />
      </span>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setEditing(true);
        }}
        aria-label={`Edit the decision ${d.key}`}
        className={`self-center text-ink-3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 ${stacked ? 'col-start-2 row-span-2 row-start-1' : ''}`}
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
      className="my-2 space-y-2 rounded-[22px] bg-surface p-3 shadow-lift"
      onSubmit={(e) => {
        e.preventDefault();
        if (!key.trim() || !value.trim()) return;
        set.mutate({ params: { path }, body: { value: value.trim() } });
      }}
    >
      {d ? (
        <p className="px-1 font-mono text-[13px] text-ink-3">{d.key}</p>
      ) : (
        <label className="block">
          <span className="px-1 text-sm font-medium text-ink-2">Key</span>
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
        {!d && (
          <span className="px-1 text-sm font-medium text-ink-2">Value</span>
        )}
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

// The description: the goal and the task's working rules. It is read when
// the task is set up and seldom while its plan runs, so it comes below the
// plan and starts folded to its first lines.
export function Description({ text }: { text: string }) {
  return (
    <Part title="Description">
      <Fold height={52} more="Show the full description" fade="from-canvas">
        <Markdown className="text-[15px] leading-relaxed text-ink-2">
          {text}
        </Markdown>
      </Fold>
    </Part>
  );
}

// Why the member is asked to look at the task: their own Attention items,
// cleared here once seen (any write on the task clears them too). Who
// else is asked is not said here, on the part of the page the member acts
// on, but beside it (see AskedToLook).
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
  const [finish, setFinish] = useState(false);
  if (mine.length === 0) return null;

  // Every step finished and the task waiting on its driver: the next move
  // is usually to call it done, so that is one tap away.
  const allDone =
    task.state === 'active' &&
    task.sections.some((s) => s.steps.length > 0) &&
    task.sections.every((s) =>
      s.steps.every((st) => st.state === 'done' || st.state === 'dropped')
    );

  return (
    <div className="rounded-[24px] bg-warn-soft px-5 py-4 text-on-warn-soft">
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
          className="bg-surface/80 hover:bg-surface"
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
        <StateForm task={task} preset="done" onDone={() => setFinish(false)} />
      )}
    </div>
  );
}

// Who else is asked to look at the task, and why: a quiet part of the
// column beside the page, or of the page below the plan on a phone. Who
// it is and the reason are for the curious, not something to act on.
export function AskedToLook({ task }: { task: Task }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const member = useMember(task.board);
  const others = task.attention.filter((a) => a.member !== me);
  if (others.length === 0) return null;
  return (
    <Part title="Asked to look" count={others.length}>
      <ul className="space-y-2.5">
        {others.map((a) => (
          <li key={a.id} className="flex items-start gap-2.5">
            <Avatar
              who={a.member}
              member={member(a.member)}
              size={20}
              className="mt-px"
            />
            <div className="min-w-0 flex-1">
              <p className="text-sm leading-5 text-ink">
                <span className="font-medium">{a.member}</span>
                <span className="text-ink-3">
                  {' '}
                  · {ago(new Date(a.created_at), now, tz)}
                </span>
              </p>
              <p className="text-[13px] leading-5 break-words text-ink-3">
                {attentionText(a, task, now, tz)}
              </p>
            </div>
          </li>
        ))}
      </ul>
    </Part>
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
