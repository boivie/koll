import { useState, type ReactNode } from 'react';
import {
  IconArrowBackUp,
  IconCheck,
  IconClockPause,
  IconEye,
  IconHandStop,
  IconPlayerPlay,
  IconPlayerTrackNext,
  IconTrash,
} from '@tabler/icons-react';
import { $api, errCode, splitPath, type ApiError } from '../../api/client';
import { useAfterWrite, type Step } from '../../api/task';
import { actions, heldByTimers, holders, type Action } from '../../task/logic';
import { Button, ErrorLine, inputCls } from '../../ui';
import { useHandle, useTimeZone } from '../../api/me';
import { moment } from '../../time';
import { useNow } from '../../now';
import { durationWords, waitOverdue } from '../../task/waits';
import { OwnerSelect } from '../plan/inputs';
import type { Drafts } from './Fields';

type Form = 'wait' | 'notyet' | 'drop' | 'reopen' | undefined;

// What a person can do to a step: finish it (sending the fields they
// filled in), take it or let it go, put a wait in front of it, resume it,
// drop it, or reopen it. A wait step is finished with "It happened" and
// put off with "Not yet"; a timer can be ended early. A step that is not
// ready says what holds it, and one that only timers hold can be started
// now, ending them.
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
  // thing to do; everywhere else it is.
  const doneIsPrimary = has('complete') && !has('answer');
  const doneLabel =
    step.kind === 'wait'
      ? 'It happened'
      : step.kind === 'timer'
        ? 'End it now'
        : 'Mark done';

  return (
    <div>
      {step.state === 'open' && !step.ready && step.kind === 'work' && (
        <Held step={step} />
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
            <Toggle
              open={form === 'drop'}
              onClick={() => setForm(form === 'drop' ? undefined : 'drop')}
            >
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
