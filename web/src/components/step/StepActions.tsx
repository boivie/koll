import { useState, type ReactNode } from 'react';
import {
  IconArrowBackUp,
  IconArrowFork,
  IconCheck,
  IconClockPause,
  IconCornerUpLeft,
  IconEye,
  IconHandStop,
  IconPlayerPlay,
  IconPlayerTrackNext,
  IconPlus,
  IconRowInsertTop,
  IconTrash,
  IconX,
} from '@tabler/icons-react';
import { $api, errCode, splitPath, type ApiError } from '../../api/client';
import { useAfterWrite, useTask, type Step, type Task } from '../../api/task';
import {
  actions,
  finished,
  heldByTimers,
  holders,
  ownerText,
  type Action,
} from '../../task/logic';
import { Button, ErrorLine, inputCls } from '../../ui';
import { useHandle, useTimeZone } from '../../api/me';
import { moment } from '../../time';
import { useNow } from '../../now';
import { durationWords, waitOverdue } from '../../task/waits';
import { OwnerSelect } from '../plan/inputs';
import type { Drafts } from './Fields';

type Form =
  | 'wait'
  | 'notyet'
  | 'pushback'
  | 'front'
  | 'instead'
  | 'drop'
  | 'reopen'
  | undefined;

// What a person can do to a step: finish it (sending the fields they
// filled in), take it or let it go, put a wait in front of it, resume it,
// drop it, or reopen it. A wait step is finished with "It happened" and
// put off with "Not yet"; a timer can be ended early. Whatever its turn,
// it can end in no instead: Push back. A step that is not ready says what
// holds it, and one that only timers hold can be started now, ending them.
// A held gate says whose turn it is, and offers the two ways on: work in
// front of it, or another way.
export function StepActions({
  step,
  drafts,
  onCompleted,
  onMissing,
}: {
  step: Step;
  drafts: Drafts;
  onCompleted: () => void;
  onMissing: (keys: string[]) => void;
}) {
  const { board, task, step: slug } = splitPath(step.path);
  const path = { board, task, step: slug! };
  const afterWrite = useAfterWrite(board, task);
  const [form, setForm] = useState<Form>();
  const [error, setError] = useState<unknown>();
  const opts = {
    onSuccess: () => {
      setError(undefined);
      setForm(undefined);
      void afterWrite();
    },
    onError: (err: ApiError) => {
      setError(err);
      void afterWrite();
    },
  };

  const complete = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/complete',
    opts
  );
  const claim = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/claim',
    opts
  );
  const release = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/release',
    opts
  );
  const resume = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/resume',
    opts
  );
  const startNow = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/start-now',
    opts
  );
  const busy =
    complete.isPending ||
    claim.isPending ||
    startNow.isPending ||
    release.isPending ||
    resume.isPending;

  const can = actions(step);
  const has = (a: Action) => can.includes(a);
  // A gate that came back no is not dropped as if it were not needed: its
  // drop asks what the steps after it go on by instead.
  const dropForm: Form = step.pushbacks?.length ? 'instead' : 'drop';
  const toggle = (f: Form) => setForm(form === f ? undefined : f);

  const markDone = () => {
    // Only fields that are still empty are sent: a filled one keeps its
    // value, and is changed on its own.
    const fields: Record<string, string> = {};
    for (const f of step.fields) {
      const v = drafts[f.key]?.trim();
      if (f.value === undefined && v) fields[f.key] = v;
    }
    complete.mutate(
      { params: { path }, body: { fields } },
      {
        onSuccess: onCompleted,
        onError: (err) => {
          if (errCode(err) === 'missing_fields') {
            onMissing(err.details?.missing_fields ?? []);
          }
        },
      }
    );
  };

  const missingErr = errCode(error) === 'missing_fields';
  // With the answer box above it, finishing an asked step is not the main
  // thing to do, nor on a held gate, where saying what follows is; everywhere
  // else it is.
  const doneIsPrimary = has('complete') && !has('answer') && !step.held;
  const doneLabel =
    step.kind === 'wait'
      ? 'It happened'
      : step.kind === 'timer'
        ? 'End it now'
        : 'Mark done';

  return (
    <div>
      {step.held ? (
        <HeldGate step={step} />
      ) : (
        step.state === 'open' &&
        !step.ready &&
        step.kind === 'work' && <Held step={step} />
      )}
      <div className="flex flex-wrap items-center gap-2">
        {has('startnow') && (
          <Button
            tone="primary"
            big
            className="w-full sm:h-9 sm:w-auto sm:px-5 sm:text-sm"
            disabled={busy}
            onClick={() => startNow.mutate({ params: { path } })}
          >
            <IconPlayerTrackNext size={18} aria-hidden />
            {startNow.isPending ? 'Starting…' : 'Do it now'}
          </Button>
        )}
        {doneIsPrimary && (
          <Button
            tone="primary"
            big
            className="w-full sm:h-9 sm:w-auto sm:px-5 sm:text-sm"
            disabled={busy}
            onClick={markDone}
          >
            <IconCheck size={18} aria-hidden />
            {complete.isPending ? 'Saving…' : doneLabel}
          </Button>
        )}

        <div className="contents">
          {has('complete') && !doneIsPrimary && (
            <Button disabled={busy} onClick={markDone}>
              <IconCheck size={16} aria-hidden /> {doneLabel}
            </Button>
          )}
          {has('claim') && (
            <Button
              disabled={busy}
              onClick={() => claim.mutate({ params: { path } })}
            >
              <IconPlayerPlay size={16} aria-hidden /> Start
            </Button>
          )}
          {has('release') && (
            <Button
              disabled={busy}
              onClick={() => release.mutate({ params: { path } })}
            >
              <IconHandStop size={16} aria-hidden /> Release
            </Button>
          )}
          {has('resume') && (
            <Button
              disabled={busy}
              onClick={() => resume.mutate({ params: { path } })}
            >
              {step.wait?.flavor === 'wait' ? (
                <>
                  <IconEye size={16} aria-hidden /> Look now
                </>
              ) : (
                <>
                  <IconPlayerPlay size={16} aria-hidden /> Resume
                </>
              )}
            </Button>
          )}
          {has('notyet') && (
            <Toggle
              open={form === 'notyet'}
              onClick={() => setForm(form === 'notyet' ? undefined : 'notyet')}
            >
              <IconClockPause size={16} aria-hidden /> Not yet
            </Toggle>
          )}
          {has('pushback') && (
            <Toggle
              open={form === 'pushback'}
              onClick={() => toggle('pushback')}
            >
              <IconCornerUpLeft size={16} aria-hidden /> Push back
            </Toggle>
          )}
          {has('front') && (
            <Toggle open={form === 'front'} onClick={() => toggle('front')}>
              <IconRowInsertTop size={16} aria-hidden /> Add a step in front
            </Toggle>
          )}
          {has('instead') && (
            <Toggle open={form === 'instead'} onClick={() => toggle('instead')}>
              <IconArrowFork size={16} aria-hidden /> Go another way
            </Toggle>
          )}
          {has('wait') && (
            <Toggle
              open={form === 'wait'}
              onClick={() => setForm(form === 'wait' ? undefined : 'wait')}
            >
              <IconClockPause size={16} aria-hidden /> Wait on something
            </Toggle>
          )}
          {has('reopen') && (
            <Toggle
              open={form === 'reopen'}
              onClick={() => setForm(form === 'reopen' ? undefined : 'reopen')}
            >
              <IconArrowBackUp size={16} aria-hidden /> Reopen
            </Toggle>
          )}
          {has('drop') && (
            <Toggle open={form === dropForm} onClick={() => toggle(dropForm)}>
              <IconTrash size={16} aria-hidden /> Drop
            </Toggle>
          )}
        </div>
      </div>

      {missingErr ? (
        <p role="alert" className="mt-2 text-sm text-err">
          Fill in the fields marked above first.
        </p>
      ) : errCode(error) === 'conflict' &&
        step.fields.some((f) => drafts[f.key]) ? (
        <p role="alert" className="mt-2 text-sm text-err">
          Someone filled a field meanwhile; see above.
        </p>
      ) : (
        <ErrorLine error={error} />
      )}

      {form === 'wait' && <WaitForm path={path} onDone={opts.onSuccess} />}
      {form === 'notyet' && (
        <NotYetForm step={step} path={path} onDone={opts.onSuccess} />
      )}
      {form === 'pushback' && (
        <PushbackForm step={step} onDone={opts.onSuccess} />
      )}
      {form === 'front' && <FrontForm step={step} onDone={opts.onSuccess} />}
      {form === 'instead' && (
        <InsteadForm step={step} onDone={opts.onSuccess} />
      )}
      {form === 'drop' && <DropForm path={path} onDone={opts.onSuccess} />}
      {form === 'reopen' && <ReopenForm path={path} onDone={opts.onSuccess} />}
    </div>
  );
}

// Held says why an open step is not ready: its task is not active, or
// the steps it comes after that are not done. Timers, the one holder a
// person may simply end, say until when and what Do it now does.
function Held({ step }: { step: Step }) {
  const now = useNow();
  const tz = useTimeZone();
  if (step.task_state !== 'active') {
    return (
      <p className="mb-2 text-sm text-ink-2">
        Not ready: the task is{' '}
        {step.task_state === 'on_hold' ? 'on hold' : step.task_state}.
      </p>
    );
  }
  const hs = holders(step);
  if (hs.length === 0) return null;
  if (heldByTimers(step)) {
    return (
      <p className="mb-2.5 text-sm text-ink-2">
        {hs.map((h, i) => (
          <span key={h.path}>
            {i === 0 ? 'Waits for ' : ' and '}
            <span className="font-medium text-ink">{h.title}</span>
            {h.due && `, until ${moment(new Date(h.due), now, tz)}`}
          </span>
        ))}
        . Do it now ends {hs.length > 1 ? 'them' : 'it'} early and starts this
        step.
      </p>
    );
  }
  return (
    <p className="mb-2 text-sm text-ink-2">
      Not ready: it comes after{' '}
      {hs.map((h, i) => (
        <span key={h.path}>
          {i > 0 && (i === hs.length - 1 ? ' and ' : ', ')}
          <span className="font-medium text-ink">{h.title}</span>
        </span>
      ))}
      .
    </p>
  );
}

function Toggle({
  open,
  onClick,
  children,
}: {
  open: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Button
      aria-expanded={open}
      onClick={onClick}
      className={open ? 'ring-2 ring-primary/30' : ''}
    >
      {children}
    </Button>
  );
}

type StepPath = { board: string; task: string; step: string };

function Panel({ children }: { children: ReactNode }) {
  return (
    <div className="mt-3 rounded-[20px] bg-sunken/70 p-3 [&_:is(input,textarea,select)]:bg-surface">
      {children}
    </div>
  );
}

// Times the server reads in the member's own zone; the common ones are a
// tap away.
const lookChips = ['+1h', 'tomorrow 09:00', 'mon 09:00', '+1w'];

function Chips({
  chips,
  value,
  onChange,
}: {
  chips: string[];
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div className="mt-1.5 flex flex-wrap gap-1.5">
      {chips.map((c) => (
        <button
          key={c}
          type="button"
          onClick={() => onChange(c)}
          className={`rounded-full px-3 py-1 text-xs font-medium transition-colors ${value === c ? 'bg-ink text-surface' : 'bg-surface text-ink-2 hover:text-ink'}`}
        >
          {c}
        </button>
      ))}
    </div>
  );
}

function TextRow({
  label,
  value,
  onChange,
  placeholder,
  hint,
  chips,
  autoFocus,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  hint?: string;
  chips?: string[];
  autoFocus?: boolean;
}) {
  return (
    <div>
      <label className="block">
        <span className="text-sm font-medium text-ink-2">{label}</span>
        <input
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className={`${inputCls} mt-1`}
          autoFocus={autoFocus}
        />
      </label>
      {chips && <Chips chips={chips} value={value} onChange={onChange} />}
      {hint && <p className="mt-1 text-xs text-ink-3">{hint}</p>}
    </div>
  );
}

// A work step turned out to need something to happen first: a wait step
// for it goes just before this one, which is let go and is ready again
// once the wait is done. Its owner (the member by default) looks at the
// time given; its due is that time unless another is given.
function WaitForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const me = useHandle();
  const afterWrite = useAfterWrite(path.board, path.task);
  const [on, setOn] = useState('');
  const [until, setUntil] = useState('');
  const [due, setDue] = useState('');
  const [owner, setOwner] = useState<string>();
  const [note, setNote] = useState('');
  const wait = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/wait',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        className="space-y-2.5"
        onSubmit={(e) => {
          e.preventDefault();
          wait.mutate({
            params: { path },
            body: {
              waiting_on: on.trim(),
              until: until.trim(),
              due: due.trim(),
              owner: owner ?? me ?? '',
              note: note.trim(),
            },
          });
        }}
      >
        <p className="text-sm text-ink-2">
          Adds a wait step in front of this one. This step is ready again once
          the wait is done.
        </p>
        <TextRow
          label="What has to happen"
          value={on}
          onChange={setOn}
          placeholder="CI on #212 green"
          autoFocus
        />
        <TextRow
          label="Look again"
          value={until}
          onChange={setUntil}
          placeholder="fri 09:00, +3d or 2027-03-01"
          chips={lookChips}
        />
        <TextRow
          label="Due"
          value={due}
          onChange={setDue}
          placeholder="When it should have happened"
          hint="Left empty, it is due when you look again."
        />
        <label className="block">
          <span className="text-sm font-medium text-ink-2">Who looks</span>
          <OwnerSelect
            board={path.board}
            value={owner ?? me ?? ''}
            onChange={setOwner}
            className="mt-1"
          />
        </label>
        <TextRow
          label="Note"
          value={note}
          onChange={setNote}
          placeholder="Optional"
        />
        <Button
          type="submit"
          tone="primary"
          disabled={!until.trim() || wait.isPending}
        >
          <IconClockPause size={16} aria-hidden /> Add the wait
        </Button>
        <ErrorLine error={wait.error} />
      </form>
    </Panel>
  );
}

// "Not yet" on a wait step: it waits again until the next look given, or
// else its next every or its due. What was seen goes in the note. Past its
// due it needs a new one: a wait never goes on past its due unless someone
// moves it.
function NotYetForm({
  step,
  path,
  onDone,
}: {
  step: Step;
  path: StepPath;
  onDone: () => void;
}) {
  const now = useNow();
  const afterWrite = useAfterWrite(path.board, path.task);
  const late = waitOverdue(step, now);
  const [until, setUntil] = useState('');
  const [due, setDue] = useState('');
  const [note, setNote] = useState('');
  const wait = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/wait',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        className="space-y-2.5"
        onSubmit={(e) => {
          e.preventDefault();
          wait.mutate({
            params: { path },
            body: { until: until.trim(), due: due.trim(), note: note.trim() },
          });
        }}
      >
        <TextRow
          label="What did you see?"
          value={note}
          onChange={setNote}
          placeholder="2 of 3 quotes in"
          autoFocus
        />
        <TextRow
          label="Look again"
          value={until}
          onChange={setUntil}
          placeholder="fri 09:00, +3d or 2027-03-01"
          chips={lookChips}
          hint={
            step.every
              ? `Left empty, in ${durationWords(step.every)} or at its due.`
              : 'Left empty, at its due.'
          }
        />
        <TextRow
          label={late ? 'New due' : 'Move the due'}
          value={due}
          onChange={setDue}
          placeholder={late ? 'Required: it is past its due' : 'Optional'}
          chips={['+1d', '+3d', '+1w']}
        />
        <Button
          type="submit"
          tone="primary"
          disabled={(late && !due.trim()) || wait.isPending}
        >
          <IconClockPause size={16} aria-hidden /> Not yet
        </Button>
        <ErrorLine error={wait.error} />
      </form>
    </Panel>
  );
}

function DropForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const afterWrite = useAfterWrite(path.board, path.task);
  const [reason, setReason] = useState('');
  const drop = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/drop',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          drop.mutate({ params: { path }, body: { reason: reason.trim() } });
        }}
      >
        <label className="block">
          <span className="text-sm font-medium text-ink-2">
            Why is it no longer needed?
          </span>
          <input
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            className={`${inputCls} mt-1`}
            autoFocus
          />
        </label>
        <Button
          type="submit"
          tone="danger"
          className="mt-2.5"
          disabled={!reason.trim() || drop.isPending}
        >
          <IconTrash size={16} aria-hidden /> Drop the step
        </Button>
        <ErrorLine error={drop.error} />
      </form>
    </Panel>
  );
}

function ReopenForm({ path, onDone }: { path: StepPath; onDone: () => void }) {
  const afterWrite = useAfterWrite(path.board, path.task);
  const [reason, setReason] = useState('');
  const reopen = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/reopen',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          reopen.mutate({ params: { path }, body: { reason: reason.trim() } });
        }}
      >
        <p className="text-sm text-ink-2">
          The step goes back to open, keeping its field values.
        </p>
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder="Why (optional)"
          className={`${inputCls} mt-2`}
        />
        <Button
          type="submit"
          tone="primary"
          className="mt-2.5"
          disabled={reopen.isPending}
        >
          <IconArrowBackUp size={16} aria-hidden /> Reopen
        </Button>
        <ErrorLine error={reopen.error} />
      </form>
    </Panel>
  );
}

// HeldGate says why a gate that came back no goes no further: nothing is
// in front of it, and it is its driver's turn to say what follows.
function HeldGate({ step }: { step: Step }) {
  const me = useHandle();
  const { board, task } = splitPath(step.path);
  const driver = useTask(board, task).data?.driver;
  return (
    <p className="mb-2.5 text-sm text-ink-2">
      It came back no, and nothing is in front of it
      {driver && (
        <>
          :{' '}
          {driver === me
            ? 'you drive the task, so you say'
            : `${driver} drives the task and says`}{' '}
          what follows
        </>
      )}
      . Add a step in front for its turn to come again once that is done, or go
      another way.
    </p>
  );
}

type ReworkStep = NonNullable<Step['rework']>[number];

// A step to put in front of the gate, as the form holds it: what the
// person typed, and the prepared entry it began as, whose description,
// kind and fields go with it while its title is left as it was.
type Draft = { title: string; owner: string; from?: ReworkStep };

// reworkOf is what a push back sends as its steps: nothing when the
// prepared rework is left as it was (the server adds that itself), else
// each step, a prepared one whole while its title stands.
function reworkOf(
  drafts: Draft[],
  prepared: ReworkStep[]
): ReworkStep[] | undefined {
  const kept = drafts.filter((d) => d.title.trim());
  const same =
    kept.length === prepared.length &&
    kept.every(
      (d, i) =>
        d.from === prepared[i] &&
        d.title.trim() === d.from.title &&
        d.owner === (d.from.owner ?? '')
    );
  if (same && prepared.length > 0) return undefined;
  return kept.map((d) => {
    const owner = d.owner || undefined;
    if (d.from && d.title.trim() === d.from.title) return { ...d.from, owner };
    return { title: d.title.trim(), owner };
  });
}

// Push back: the gate's turn ends in no. The note says what came back and
// is kept as a comment on the gate. The steps put in front of it start as
// its prepared rework, and can be changed, removed or added to; with none
// it is held, and its driver says what follows. One request does it all.
function PushbackForm({ step, onDone }: { step: Step; onDone: () => void }) {
  const me = useHandle();
  const { board, task, step: slug } = splitPath(step.path);
  const afterWrite = useAfterWrite(board, task);
  const driver = useTask(board, task).data?.driver;
  const prepared = step.rework ?? [];
  const [note, setNote] = useState('');
  const [drafts, setDrafts] = useState<Draft[]>(() =>
    prepared.map((r) => ({ title: r.title, owner: r.owner ?? '', from: r }))
  );
  const push = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/pushback',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  const set = (i: number, d: Partial<Draft>) =>
    setDrafts(drafts.map((x, j) => (j === i ? { ...x, ...d } : x)));
  const steps = drafts.filter((d) => d.title.trim()).length;
  return (
    <Panel>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          push.mutate({
            params: { path: { board, task, step: slug! } },
            body: { note: note.trim(), rework: reworkOf(drafts, prepared) },
          });
        }}
      >
        <label className="block">
          <span className="text-sm font-medium text-ink-2">
            What came back?
          </span>
          <textarea
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Changes requested by anna: a link to the review"
            rows={3}
            className={`${inputCls} mt-1 resize-y`}
            autoFocus
          />
          <span className="mt-1 block text-xs text-ink-3">
            Kept as a comment on this step, and shown with the work it leads to.
            @mentions work.
          </span>
        </label>
        <fieldset>
          <legend className="text-sm font-medium text-ink-2">
            In front of it
          </legend>
          <ul className="mt-1 space-y-2">
            {drafts.map((d, i) => (
              <li
                key={i}
                className="grid grid-cols-[minmax(0,1fr)_auto] gap-1.5 sm:grid-cols-[minmax(0,1fr)_11rem_auto]"
              >
                <input
                  value={d.title}
                  onChange={(e) => set(i, { title: e.target.value })}
                  aria-label={`Step ${i + 1}`}
                  placeholder="What needs doing?"
                  className={`${inputCls} max-sm:col-span-2`}
                />
                <OwnerSelect
                  board={board}
                  value={d.owner}
                  onChange={(owner) => set(i, { owner })}
                />
                <button
                  type="button"
                  aria-label={`Remove step ${i + 1}`}
                  title="Remove"
                  onClick={() => setDrafts(drafts.filter((_, j) => j !== i))}
                  className="flex size-10 items-center justify-center rounded-full text-ink-3 transition-colors hover:bg-surface hover:text-ink"
                >
                  <IconX size={17} aria-hidden />
                </button>
              </li>
            ))}
          </ul>
          <Button
            tone="ghost"
            className="mt-1.5 -ml-2"
            onClick={() =>
              setDrafts([...drafts, { title: '', owner: me ?? '' }])
            }
          >
            <IconPlus size={16} aria-hidden /> Add a step
          </Button>
          <p className="mt-1 text-xs text-ink-3">
            {steps > 0
              ? steps === 1
                ? 'It goes in front of this step, whose turn comes again when it is done.'
                : 'They go in front of this step, one after another, and its turn comes again when they are done.'
              : `With none, it is held${driver ? ` and ${driver === me ? 'you, as its driver,' : `${driver}, its driver,`} say${driver === me ? '' : 's'} what follows` : ''}.`}
          </p>
        </fieldset>
        <Button
          type="submit"
          tone="primary"
          disabled={!note.trim() || push.isPending}
        >
          <IconCornerUpLeft size={16} aria-hidden /> Push back
        </Button>
        <ErrorLine error={push.error} />
      </form>
    </Panel>
  );
}

// Add a step in front of a held gate: work that has to be done for its
// turn to come again. It joins the round the no opened.
function FrontForm({ step, onDone }: { step: Step; onDone: () => void }) {
  const me = useHandle();
  const { board, task, step: slug } = splitPath(step.path);
  const afterWrite = useAfterWrite(board, task);
  const [title, setTitle] = useState('');
  const [owner, setOwner] = useState(me ?? '');
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps',
    { onSuccess: onDone, onSettled: () => afterWrite() }
  );
  return (
    <Panel>
      <form
        className="space-y-2.5"
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate({
            params: { path: { board, task } },
            body: {
              title: title.trim(),
              owner: owner || undefined,
              before: slug,
            },
          });
        }}
      >
        <TextRow
          label="What has to be done first?"
          value={title}
          onChange={setTitle}
          placeholder="Find a store that has it"
          autoFocus
        />
        <label className="block">
          <span className="text-sm font-medium text-ink-2">Whose step</span>
          <OwnerSelect
            board={board}
            value={owner}
            onChange={setOwner}
            className="mt-1"
          />
        </label>
        <p className="text-xs text-ink-3">
          This step comes round again once it is done. More steps can go in
          front of it from the plan.
        </p>
        <Button
          type="submit"
          tone="primary"
          disabled={!title.trim() || add.isPending}
        >
          <IconRowInsertTop size={16} aria-hidden /> Add it in front
        </Button>
        <ErrorLine error={add.error} />
      </form>
    </Panel>
  );
}

// Go another way: drop the gate, and the unfinished steps that came after
// it come after the steps chosen instead: steps already in the plan, or a
// new one, added after the gate where it stood. The steps after it are
// named, since they are what has to go on. With nothing chosen it is a
// plain drop, which the server refuses while those steps wait for a yes.
function InsteadForm({ step, onDone }: { step: Step; onDone: () => void }) {
  const me = useHandle();
  const { board, task, step: slug } = splitPath(step.path);
  const afterWrite = useAfterWrite(board, task);
  const t = useTask(board, task).data;
  const [reason, setReason] = useState('');
  const [chosen, setChosen] = useState<string[]>([]);
  const [title, setTitle] = useState('');
  const [owner, setOwner] = useState(me ?? '');
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps'
  );
  const drop = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/drop'
  );
  const { later, others, position } = insteadChoices(t, step);

  const submit = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const instead = [...chosen];
      if (title.trim()) {
        const added = await add.mutateAsync({
          params: { path: { board, task } },
          body: {
            title: title.trim(),
            owner: owner || undefined,
            section: step.section,
            position,
            after: [slug!],
          },
        });
        instead.push(added.slug);
      }
      await drop.mutateAsync({
        params: { path: { board, task, step: slug! } },
        body: {
          reason: reason.trim(),
          instead: instead.length ? instead : undefined,
        },
      });
      onDone();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
      void afterWrite();
    }
  };

  return (
    <Panel>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <TextRow
          label="Why not this way?"
          value={reason}
          onChange={setReason}
          placeholder="The hardware store has it on the shelf"
          autoFocus
        />
        <fieldset>
          <legend className="text-sm font-medium text-ink-2">
            The plan goes on by
          </legend>
          {later.length > 0 && (
            <p className="text-xs text-ink-3">
              {later.map((s) => s.title).join(', ')}{' '}
              {later.length === 1 ? 'comes' : 'come'} after what you choose
              here.
            </p>
          )}
          <div className="mt-1.5 grid grid-cols-[minmax(0,1fr)_auto] gap-1.5 sm:grid-cols-[minmax(0,1fr)_11rem]">
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              aria-label="A new step"
              placeholder="A new step: fetch it at the hardware store"
              className={`${inputCls} max-sm:col-span-2`}
            />
            <OwnerSelect board={board} value={owner} onChange={setOwner} />
          </div>
          {others.length > 0 && (
            <ul className="mt-2 max-h-48 space-y-0.5 overflow-y-auto">
              {others.map((s) => (
                <li key={s.slug}>
                  <label className="flex min-h-9 items-center gap-2.5 rounded-lg px-1 text-sm text-ink">
                    <input
                      type="checkbox"
                      checked={chosen.includes(s.slug)}
                      onChange={(e) =>
                        setChosen(
                          e.target.checked
                            ? [...chosen, s.slug]
                            : chosen.filter((c) => c !== s.slug)
                        )
                      }
                      className="size-4 accent-primary"
                    />
                    <span className="min-w-0 flex-1 truncate">{s.title}</span>
                    <span className="shrink-0 text-xs text-ink-3">
                      {ownerText(s.owner, me)}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </fieldset>
        <Button type="submit" tone="danger" disabled={!reason.trim() || busy}>
          <IconArrowFork size={16} aria-hidden />{' '}
          {title.trim() || chosen.length
            ? 'Drop it and go this way'
            : 'Drop it'}
        </Button>
        <ErrorLine error={error} />
      </form>
    </Panel>
  );
}

// insteadChoices are, for dropping a step another way: the unfinished
// steps that come after it (what has to go on), the unfinished steps the
// plan could go on by instead, and the position just after it in its
// section, where a new step for the other way goes.
function insteadChoices(task: Task | undefined, step: Step) {
  const all = task?.sections.flatMap((s) => s.steps) ?? [];
  const later = all.filter(
    (s) => !finished(s.state) && s.after.includes(step.path)
  );
  const others = all.filter((s) => s.path !== step.path && !finished(s.state));
  const section = task?.sections.find((s) => s.slug === step.section);
  const at = section?.steps.findIndex((s) => s.path === step.path) ?? -1;
  return { later, others, position: at >= 0 ? at + 2 : undefined };
}
