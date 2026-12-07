import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useLocation, useNavigate } from '@tanstack/react-router';
import {
  IconArrowDown,
  IconArrowUp,
  IconChevronDown,
  IconChevronRight,
  IconLink,
  IconPencil,
  IconPlus,
  IconTrash,
} from '@tabler/icons-react';
import { $api, splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useAfterWrite,
  useStep,
  type Section,
  type StepSummary,
  type Task,
} from '../../api/task';
import { useNow } from '../../now';
import {
  finished,
  progress,
  showSectionHeaders,
  startsCollapsed,
  status,
} from '../../task/logic';
import { copyText } from '../../clipboard';
import { dueText } from '../../time';
import {
  Button,
  Card,
  ErrorLine,
  ErrorNote,
  Heading,
  inputCls,
  Pill,
} from '../../ui';
import { AddStep } from '../plan/AddStep';
import { StepEditor } from '../plan/StepEditor';
import { OpenStepLink, StepBody } from '../step/StepBody';
import { StateIcon } from '../step/StepState';

// The plan: steps grouped under their sections. A task with only its
// default section is a plain list. A section whose steps are all finished
// starts folded, and so do the finished steps of a plain list: what is left
// to do comes first.
//
// A step's permalink is the task page with #step-<slug>: the step is
// unfolded (its section and the finished list too), scrolled to, focused
// and outlined.
//
// Steps are added at the foot of each list. "Edit plan" turns the rows
// into controls for reshaping it: moving steps and sections, renaming,
// adding and deleting sections, and editing a step in place.
export function Plan({ task }: { task: Task }) {
  const [editing, setEditing] = useState(false);
  const sections = task.sections;
  const empty = sections.every((s) => s.steps.length === 0);

  let body: ReactNode;
  if (editing) {
    body = <EditPlan task={task} />;
  } else if (!showSectionHeaders(sections)) {
    const steps = sections[0]?.steps ?? [];
    const live = steps.filter((s) => !finished(s.state));
    const done = steps.filter((s) => finished(s.state));
    body = (
      <Card>
        {empty && (
          <p className="px-4 pt-4 text-sm text-ink-3">
            No steps yet. Add the first one:
          </p>
        )}
        <StepList steps={live} sections={sections} />
        <div className={live.length > 0 ? 'border-t border-hairline' : ''}>
          <AddStep
            board={task.board}
            task={task.slug}
            section={sections[0]?.slug ?? ''}
            startOpen={empty}
          />
        </div>
        {done.length > 0 && <FinishedSteps steps={done} sections={sections} />}
      </Card>
    );
  } else {
    body = (
      <div className="space-y-3">
        {sections.map((s) => (
          <SectionCard key={s.slug} task={task} section={s} />
        ))}
      </div>
    );
  }

  return (
    <section>
      <Heading
        right={
          <button
            type="button"
            aria-pressed={editing}
            onClick={() => setEditing(!editing)}
            className={`-my-1 rounded-lg px-2 py-1 text-sm font-medium ${editing ? 'bg-primary text-white' : 'text-primary hover:bg-primary-soft'}`}
          >
            {editing ? 'Done editing' : 'Edit plan'}
          </button>
        }
      >
        Plan
      </Heading>
      {body}
    </section>
  );
}

// The slug of the step the URL's hash points at, if it does.
function useTargetStep(): string | undefined {
  const hash = useLocation({ select: (l) => l.hash });
  return hash.startsWith('step-') ? hash.slice('step-'.length) : undefined;
}

// useOpenFor is an open/closed state that opens whenever `target` becomes
// true, so following a permalink unfolds what holds the step while the
// person can still fold it again.
function useOpenFor(target: boolean, initial: boolean) {
  const [open, setOpen] = useState(initial || target);
  const [wasTarget, setWasTarget] = useState(target);
  if (target !== wasTarget) {
    setWasTarget(target);
    if (target) setOpen(true);
  }
  return [open, setOpen] as const;
}

function FinishedSteps({
  steps,
  sections,
}: {
  steps: StepSummary[];
  sections: Section[];
}) {
  const target = useTargetStep();
  const [open, setOpen] = useOpenFor(
    steps.some((s) => s.slug === target),
    false
  );
  return (
    <div className="border-t border-hairline">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-full items-center gap-1.5 px-4 py-2.5 text-sm font-medium text-ink-3 hover:bg-sunken/60"
      >
        {open ? <IconChevronDown size={16} /> : <IconChevronRight size={16} />}
        {open ? 'Hide' : 'Show'} {steps.length} finished
      </button>
      {open && (
        <div className="border-t border-hairline">
          <StepList steps={steps} sections={sections} />
        </div>
      )}
    </div>
  );
}

function SectionCard({ task, section }: { task: Task; section: Section }) {
  const target = useTargetStep();
  const [open, setOpen] = useOpenFor(
    section.steps.some((s) => s.slug === target),
    !startsCollapsed(section)
  );
  const p = progress(section.steps);
  return (
    <Card className="overflow-hidden">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-full items-center gap-2 px-4 py-3 text-left hover:bg-sunken/60"
      >
        {open ? (
          <IconChevronDown
            size={18}
            className="shrink-0 text-ink-3"
            aria-hidden
          />
        ) : (
          <IconChevronRight
            size={18}
            className="shrink-0 text-ink-3"
            aria-hidden
          />
        )}
        <span className="min-w-0 flex-1 truncate font-semibold">
          {section.title}
        </span>
        <ProgressMeter done={p.done} total={p.total} />
      </button>
      {open && (
        <div className="divide-y divide-hairline border-t border-hairline">
          {section.steps.length > 0 && (
            <StepList steps={section.steps} sections={task.sections} />
          )}
          <AddStep board={task.board} task={task.slug} section={section.slug} />
        </div>
      )}
    </Card>
  );
}

function ProgressMeter({ done, total }: { done: number; total: number }) {
  const pct = total === 0 ? 0 : Math.round((done / total) * 100);
  return (
    <span className="flex shrink-0 items-center gap-2 text-xs text-ink-3 tabular-nums">
      <span
        className="hidden h-1.5 w-12 overflow-hidden rounded-full bg-sunken sm:block"
        aria-hidden
      >
        <span
          className="block h-full rounded-full bg-ok"
          style={{ width: `${pct}%` }}
        />
      </span>
      {done}/{total}
    </span>
  );
}

function StepList({
  steps,
  sections,
}: {
  steps: StepSummary[];
  sections: Section[];
}) {
  return (
    <ul className="divide-y divide-hairline">
      {steps.map((s) => (
        <StepRow key={s.slug} step={s} sections={sections} />
      ))}
    </ul>
  );
}

// A step in the list. Its description and actions stay folded until it is
// opened, so a long plan stays scannable.
function StepRow({
  step,
  sections,
}: {
  step: StepSummary;
  sections: Section[];
}) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const targeted = useTargetStep() === step.slug;
  const [open, setOpen] = useOpenFor(targeted, false);
  const st = status(step, me, now, tz);
  const done = finished(step.state);
  const overdue = !!step.due && !done && new Date(step.due) < now;
  const row = useRef<HTMLLIElement>(null);
  const wasOpen = useRef(false);

  // A step the link opens is brought to the top. One already open (its
  // link was just copied) moves only if it is out of sight.
  useEffect(() => {
    const el = row.current;
    if (!targeted || !el) return;
    el.querySelector('button')?.focus({ preventScroll: true });
    const top = el.getBoundingClientRect().top;
    if (wasOpen.current && top >= 56 && top <= window.innerHeight - 56) return;
    return pinToTop(el);
  }, [targeted]);
  useEffect(() => {
    wasOpen.current = open;
  });

  return (
    <li
      ref={row}
      id={`step-${step.slug}`}
      className={`scroll-mt-20 ${targeted ? 'relative z-[1] outline-2 -outline-offset-2 outline-primary' : ''}`}
    >
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={`relative flex w-full items-start gap-3 px-4 py-3 text-left hover:bg-sunken/60 ${targeted ? 'outline-none' : ''} ${overdue ? 'before:absolute before:inset-y-0 before:left-0 before:w-1 before:bg-err' : ''}`}
      >
        <span className="mt-0.5 shrink-0">
          <StateIcon step={step} />
        </span>
        <span className="min-w-0 flex-1">
          <span
            className={`block leading-snug font-medium ${done ? 'text-ink-3' : ''} ${step.state === 'dropped' ? 'line-through' : ''}`}
          >
            {step.title}
          </span>
          {!done && (
            <span className="mt-1.5 flex flex-wrap gap-1.5">
              <Pill tone={st.tone}>{st.text}</Pill>
              {step.due && (
                <Pill tone={overdue ? 'err' : 'neutral'}>
                  {dueText(new Date(step.due), overdue, now, tz)}
                </Pill>
              )}
            </span>
          )}
        </span>
        <IconChevronDown
          size={18}
          className={`mt-0.5 shrink-0 text-ink-3 transition-transform ${open ? 'rotate-180' : ''}`}
          aria-hidden
        />
      </button>
      {open && <OpenStep path={step.path} sections={sections} />}
    </li>
  );
}

function OpenStep({ path, sections }: { path: string; sections: Section[] }) {
  const { board, task, step } = splitPath(path);
  const q = useStep(board, task, step!);
  const [editing, setEditing] = useState(false);
  return (
    <div className="bg-canvas/60 px-4 pt-1 pb-4">
      {q.isPending ? (
        <div className="space-y-2 py-2">
          <div className="h-3 w-2/3 animate-pulse rounded bg-sunken" />
          <div className="h-3 w-1/2 animate-pulse rounded bg-sunken" />
        </div>
      ) : q.error ? (
        <ErrorNote error={q.error} />
      ) : editing ? (
        <StepEditor
          step={q.data}
          sections={sections}
          onClose={() => setEditing(false)}
        />
      ) : (
        <>
          <StepBody step={q.data} />
          <div className="mt-3 flex items-center gap-4">
            <OpenStepLink path={path} />
            <CopyStepLink path={path} />
            <button
              type="button"
              onClick={() => setEditing(true)}
              className="inline-flex items-center gap-1 text-sm font-medium text-ink-3 hover:text-ink"
            >
              <IconPencil size={15} aria-hidden /> Edit
            </button>
          </div>
        </>
      )}
    </div>
  );
}

// pinToTop scrolls el to the top and keeps it there while the page is
// still loading around it: the step's details and what is below it arrive
// after it, and until they do the page may be too short to scroll that far.
// It lets go after two seconds, or as soon as the person scrolls.
function pinToTop(el: HTMLElement) {
  const scroll = () => el.scrollIntoView({ block: 'start' });
  scroll();
  const resized = new ResizeObserver(scroll);
  resized.observe(document.body);
  const stop = () => {
    resized.disconnect();
    clearTimeout(timer);
    for (const e of ['wheel', 'touchstart', 'keydown'] as const) {
      removeEventListener(e, stop);
    }
  };
  const timer = setTimeout(stop, 2000);
  for (const e of ['wheel', 'touchstart', 'keydown'] as const) {
    addEventListener(e, stop, { passive: true });
  }
  return stop;
}

// Copies the step's permalink and points the address bar at it too.
function CopyStepLink({ path }: { path: string }) {
  const { board, task, step } = splitPath(path);
  const navigate = useNavigate();
  const [copied, setCopied] = useState(false);
  const hash = `step-${step!}`;
  return (
    <button
      type="button"
      onClick={() => {
        const url = `${window.location.origin}/${board}/${task}#${hash}`;
        void copyText(url, null).then((ok) => {
          setCopied(ok);
          if (ok) setTimeout(() => setCopied(false), 2000);
        });
        void navigate({
          to: '/$board/$task',
          params: { board, task },
          hash,
          replace: true,
          resetScroll: false,
          hashScrollIntoView: false,
        });
      }}
      className="inline-flex items-center gap-1 text-sm font-medium text-ink-3 hover:text-ink"
    >
      <IconLink size={15} aria-hidden /> {copied ? 'Copied' : 'Copy link'}
    </button>
  );
}

// The plan as something to reshape: every section shown with its controls
// (a lone default section too, so a first section can be added), every
// step with buttons to move it and to edit it.
function EditPlan({ task }: { task: Task }) {
  const afterWrite = useAfterWrite(task.board, task.slug);
  const [adding, setAdding] = useState(false);
  const [title, setTitle] = useState('');
  const add = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/sections',
    {
      onSuccess: () => {
        setTitle('');
        setAdding(false);
      },
      onSettled: () => afterWrite(),
    }
  );
  const sections = task.sections;
  return (
    <div className="space-y-3">
      {sections.map((s, i) => (
        <EditSection
          key={s.slug}
          task={task}
          section={s}
          index={i}
          headerless={!showSectionHeaders(sections)}
        />
      ))}
      {adding ? (
        <Card className="p-3">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!title.trim()) return;
              add.mutate({
                params: { path: { board: task.board, task: task.slug } },
                body: { title: title.trim() },
              });
            }}
          >
            <label className="block">
              <span className="text-sm font-medium text-ink-2">
                New section
              </span>
              <input
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="Prep work"
                className={`${inputCls} mt-1`}
                autoFocus
              />
            </label>
            <div className="mt-2 flex gap-2">
              <Button
                type="submit"
                tone="primary"
                disabled={!title.trim() || add.isPending}
              >
                Add the section
              </Button>
              <Button tone="ghost" onClick={() => setAdding(false)}>
                Cancel
              </Button>
            </div>
            <ErrorLine error={add.error} />
          </form>
        </Card>
      ) : (
        <Button className="w-full" onClick={() => setAdding(true)}>
          <IconPlus size={16} aria-hidden /> Add a section
        </Button>
      )}
    </div>
  );
}

type SectionForm = 'rename' | 'delete' | undefined;

function EditSection({
  task,
  section,
  index,
  headerless,
}: {
  task: Task;
  section: Section;
  index: number;
  headerless: boolean;
}) {
  const board = task.board;
  const slug = task.slug;
  const path = { board, task: slug, section: section.slug };
  const afterWrite = useAfterWrite(board, slug);
  const [form, setForm] = useState<SectionForm>();
  const [title, setTitle] = useState(section.title);
  const others = task.sections.filter((s) => s.slug !== section.slug);
  const [target, setTarget] = useState(others[0]?.slug ?? '');
  const done = { onSettled: () => afterWrite() };
  const rename = $api.useMutation(
    'patch',
    '/api/v1/boards/{board}/tasks/{task}/sections/{section}',
    { ...done, onSuccess: () => setForm(undefined) }
  );
  const move = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/sections/{section}/move',
    done
  );
  const del = $api.useMutation(
    'delete',
    '/api/v1/boards/{board}/tasks/{task}/sections/{section}',
    done
  );
  const last = index === task.sections.length - 1;

  return (
    <Card className="overflow-hidden">
      {!headerless && (
        <div className="flex items-center gap-1 py-1.5 pr-2 pl-4">
          <span className="min-w-0 flex-1 truncate font-semibold">
            {section.title}
          </span>
          <IconButton
            label={`Rename ${section.title}`}
            onClick={() => {
              setTitle(section.title);
              setForm(form === 'rename' ? undefined : 'rename');
            }}
          >
            <IconPencil size={17} />
          </IconButton>
          <IconButton
            label={`Move ${section.title} up`}
            disabled={index === 0 || move.isPending}
            onClick={() =>
              move.mutate({ params: { path }, body: { position: index } })
            }
          >
            <IconArrowUp size={17} />
          </IconButton>
          <IconButton
            label={`Move ${section.title} down`}
            disabled={last || move.isPending}
            onClick={() =>
              move.mutate({ params: { path }, body: { position: index + 2 } })
            }
          >
            <IconArrowDown size={17} />
          </IconButton>
          {others.length > 0 && (
            <IconButton
              label={`Delete ${section.title}`}
              onClick={() => setForm(form === 'delete' ? undefined : 'delete')}
            >
              <IconTrash size={17} />
            </IconButton>
          )}
        </div>
      )}
      {form === 'rename' && (
        <form
          className="flex gap-2 px-4 pb-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (title.trim() && title.trim() !== section.title) {
              rename.mutate({
                params: { path },
                body: { title: title.trim() },
              });
            } else setForm(undefined);
          }}
        >
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            aria-label="Section title"
            className={`${inputCls} min-w-0 flex-1`}
            autoFocus
          />
          <Button type="submit" tone="primary" className="h-auto">
            Save
          </Button>
        </form>
      )}
      {form === 'delete' && (
        <div className="mx-4 mb-3 rounded-xl bg-err-soft p-3 text-sm text-on-err-soft">
          {section.steps.length === 0 ? (
            <p>Delete the empty section “{section.title}”?</p>
          ) : (
            <label className="block">
              Its {section.steps.length}{' '}
              {section.steps.length === 1 ? 'step moves' : 'steps move'} to
              <select
                value={target}
                onChange={(e) => setTarget(e.target.value)}
                className={`${inputCls} mt-1 text-ink`}
              >
                {others.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.title}
                  </option>
                ))}
              </select>
            </label>
          )}
          <div className="mt-2 flex gap-2">
            <Button
              tone="danger"
              className="bg-surface"
              disabled={del.isPending}
              onClick={() =>
                del.mutate({
                  params: {
                    path,
                    query:
                      section.steps.length > 0 ? { move_steps_to: target } : {},
                  },
                })
              }
            >
              <IconTrash size={16} aria-hidden /> Delete the section
            </Button>
            <Button tone="ghost" onClick={() => setForm(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      <ErrorLine error={rename.error ?? move.error ?? del.error} />
      {section.steps.length === 0 ? (
        <p className="border-t border-hairline px-4 py-3 text-sm text-ink-3">
          No steps in this section.
        </p>
      ) : (
        <ul
          className={`divide-y divide-hairline ${headerless ? '' : 'border-t border-hairline'}`}
        >
          {section.steps.map((s, i) => (
            <EditStepRow
              key={s.slug}
              task={task}
              step={s}
              index={i}
              count={section.steps.length}
            />
          ))}
        </ul>
      )}
    </Card>
  );
}

function EditStepRow({
  task,
  step,
  index,
  count,
}: {
  task: Task;
  step: StepSummary;
  index: number;
  count: number;
}) {
  const [editing, setEditing] = useState(false);
  const afterWrite = useAfterWrite(task.board, task.slug);
  const path = { board: task.board, task: task.slug, step: step.slug };
  const move = $api.useMutation(
    'post',
    '/api/v1/boards/{board}/tasks/{task}/steps/{step}/move',
    { onSettled: () => afterWrite() }
  );
  return (
    <li>
      <div className="flex items-center gap-1 py-1.5 pr-2 pl-4">
        <span className="shrink-0">
          <StateIcon step={step} />
        </span>
        <span
          className={`ml-2 min-w-0 flex-1 truncate ${finished(step.state) ? 'text-ink-3' : ''} ${step.state === 'dropped' ? 'line-through' : ''}`}
        >
          {step.title}
        </span>
        <IconButton
          label={`Move ${step.title} up`}
          disabled={index === 0 || move.isPending}
          onClick={() =>
            move.mutate({ params: { path }, body: { position: index } })
          }
        >
          <IconArrowUp size={17} />
        </IconButton>
        <IconButton
          label={`Move ${step.title} down`}
          disabled={index === count - 1 || move.isPending}
          onClick={() =>
            move.mutate({ params: { path }, body: { position: index + 2 } })
          }
        >
          <IconArrowDown size={17} />
        </IconButton>
        <IconButton
          label={`Edit ${step.title}`}
          pressed={editing}
          onClick={() => setEditing(!editing)}
        >
          <IconPencil size={17} />
        </IconButton>
      </div>
      <ErrorLine error={move.error} />
      {editing && (
        <div className="bg-canvas/60 px-3 pb-3">
          <EditStepLoader
            path={step.path}
            sections={task.sections}
            onClose={() => setEditing(false)}
          />
        </div>
      )}
    </li>
  );
}

function EditStepLoader({
  path,
  sections,
  onClose,
}: {
  path: string;
  sections: Section[];
  onClose: () => void;
}) {
  const { board, task, step } = splitPath(path);
  const q = useStep(board, task, step!);
  if (q.isPending) {
    return <div className="h-24 animate-pulse rounded-xl bg-sunken" />;
  }
  if (q.error) return <ErrorNote error={q.error} />;
  return <StepEditor step={q.data} sections={sections} onClose={onClose} />;
}

// A square, thumb-sized button holding only an icon.
function IconButton({
  label,
  onClick,
  disabled,
  pressed,
  children,
}: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  pressed?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      disabled={disabled}
      onClick={onClick}
      className={`flex size-10 shrink-0 items-center justify-center rounded-lg text-ink-3 hover:bg-sunken hover:text-ink disabled:opacity-30 disabled:hover:bg-transparent ${pressed ? 'bg-primary-soft text-on-primary-soft' : ''}`}
    >
      {children}
    </button>
  );
}
