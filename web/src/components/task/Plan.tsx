import {
  createContext,
  Fragment,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { Link, useLocation, useNavigate } from '@tanstack/react-router';
import {
  IconArrowDown,
  IconArrowUp,
  IconArrowUpRight,
  IconCheck,
  IconChevronRight,
  IconLink,
  IconPencil,
  IconPlus,
  IconRotate,
  IconTrash,
} from '@tabler/icons-react';
import { $api, splitPath } from '../../api/client';
import { useHandle, useTimeZone } from '../../api/me';
import {
  useAfterWrite,
  useMember,
  useStep,
  useTaskTime,
  type Section,
  type StepSummary,
  type Task,
} from '../../api/task';
import { useNow } from '../../now';
import {
  doer,
  finished,
  folds,
  kindOf,
  ownerText,
  progress,
  openSections,
  roundFolds,
  roundOf,
  showSectionHeaders,
  status,
  yourTurn,
  type RoundFold,
} from '../../task/logic';
import {
  askOverdue,
  dayOf,
  durationWords,
  lastLook,
  lateWords,
  lookedWords,
  spanWords,
  tookWords,
  untilWords,
  waitPhase,
  watches,
} from '../../task/waits';
import { readyWords } from '../../task/strip';
import {
  groupMeta,
  groupWords,
  moveSpots,
  openGroups,
  ringArc,
  runs,
  splitFinished,
} from '../../task/groups';
import { copyText } from '../../clipboard';
import { ago, dueText, moment, shortDate } from '../../time';
import {
  Button,
  Card,
  ErrorLine,
  ErrorNote,
  inputCls,
  Part,
  PartAction,
} from '../../ui';
import { Avatar, Who } from '../Avatar';
import { AddStep } from '../plan/AddStep';
import { StepEditor } from '../plan/StepEditor';
import { StepBody } from '../step/StepBody';
import {
  GroupRing,
  StateIcon,
  StepMark,
  type RingTone,
} from '../step/StepState';

// The plan: steps grouped under their sections, on the canvas with no card
// around them. A task with only its default section is a plain list. Only
// the sections being worked on start unfolded (see openSections), and the
// finished steps of a plain list start folded: what is left to do comes
// first.
//
// A step is one line: its mark (who does it, and where it stands; see
// StateIcon), its title, and one short word on the right about what it
// waits on. Finished steps are history and take less room and less ink;
// when and by whom is in the tooltip. Lines are not ruled: spacing and the
// hover say where one ends. An open step is lifted off the canvas onto a
// surface of its own, and a thread from its mark runs down beside what it
// holds (see openCls).
//
// A group of steps (one thing that lands as one, such as a commit, and
// passes between members on the way) is a row over its steps inside their
// section that folds as a section does (see GroupRun). In a plain list a
// group stays whole: with what is left while any of its steps is, else
// with the finished ones.
//
// A gate's turns that ended in no are lines of their own where they
// happened, before the work each no led to (see TurnRow), so the plan reads
// in order: sent for review, changes requested, addressed, approved.
//
// Rounds that are over fold, with the turns that ended them, into one line
// where they stood (see FoldRow): what three rounds of review took stays in
// the plan without pushing what is left to do down the page. The current
// round always shows.
//
// A step's permalink is the task page with #step-<slug>: the step is
// unfolded (its section, the finished list and its round too), scrolled
// to, focused and outlined.
//
// Reading the plan shows no controls for changing it. "Edit" turns the
// rows into them: adding steps at the foot of each section, moving steps
// and sections, renaming, adding and deleting sections, and editing a step
// in place.
export function Plan({ task }: { task: Task }) {
  const [editing, setEditing] = useState(false);
  const sections = task.sections;
  const empty = sections.every((s) => s.steps.length === 0);

  let body: ReactNode;
  if (editing) {
    body = <EditPlan task={task} />;
  } else if (!showSectionHeaders(sections)) {
    const { live, done } = splitFinished(sections[0]?.steps ?? []);
    body = empty ? (
      <div className="flex flex-col items-center rounded-[24px] bg-sunken/70 px-6 py-8 text-center">
        <p className="text-sm text-ink-3">No steps yet.</p>
        <Button className="mt-3 bg-surface" onClick={() => setEditing(true)}>
          <IconPlus size={16} aria-hidden /> Add steps
        </Button>
      </div>
    ) : (
      <div className="-mx-2.5">
        <StepList steps={live} task={task} />
        {done.length > 0 && <FinishedSteps steps={done} task={task} />}
      </div>
    );
  } else {
    const current = openSections(sections);
    body = (
      <div className="-mx-2.5 space-y-2">
        {sections.map((s) => (
          <SectionGroup
            key={s.slug}
            task={task}
            section={s}
            current={current.has(s.slug)}
          />
        ))}
      </div>
    );
  }
  const p = progress(sections.flatMap((s) => s.steps));

  return (
    <RoundFolds task={task}>
      <Part
        title="Plan"
        count={p.total > 0 ? `${p.done} of ${p.total} done` : undefined}
        action={
          editing ? (
            <PartAction pressed onClick={() => setEditing(false)}>
              <IconCheck size={15} aria-hidden /> Done
            </PartAction>
          ) : (
            <PartAction onClick={() => setEditing(true)}>
              <IconPencil size={15} aria-hidden /> Edit
            </PartAction>
          )
        }
      >
        {body}
      </Part>
    </RoundFolds>
  );
}

type Folds = {
  of: Map<string, RoundFold>;
  open: Set<string>; // gates whose folded rounds are shown
  toggle: (gate: string) => void;
};

const FoldsContext = createContext<Folds>({
  of: new Map(),
  open: new Set(),
  toggle: () => {},
});

// RoundFolds holds which gates' rounds are folded for the whole plan, so
// a round's parts fold and unfold together across sections and the
// finished list. A permalink to a step in a folded round unfolds it.
function RoundFolds({ task, children }: { task: Task; children: ReactNode }) {
  const steps = task.sections.flatMap((s) => s.steps);
  const of = roundFolds(steps, task.turns);
  const target = useTargetStep();
  const round = steps.find((s) => s.slug === target)?.round;
  const targetGate =
    round && folds(of, round.gate, round.number) ? round.gate : undefined;
  const [open, setOpen] = useState(
    () => new Set(targetGate ? [targetGate] : [])
  );
  const [wasTarget, setWasTarget] = useState(targetGate);
  if (targetGate !== wasTarget) {
    setWasTarget(targetGate);
    if (targetGate && !open.has(targetGate)) {
      setOpen(new Set(open).add(targetGate));
    }
  }
  const toggle = (gate: string) => {
    const next = new Set(open);
    if (!next.delete(gate)) next.add(gate);
    setOpen(next);
  };
  return (
    <FoldsContext.Provider value={{ of, open, toggle }}>
      {children}
    </FoldsContext.Provider>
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

// useFold is the open/closed state of what folds in the plan, a section or
// a group: open when it is current or holds the step a permalink names. It
// unfolds when it becomes current, as when the last step of the one before
// it is done while the page is open, but never folds by itself: that would
// pull it out from under the reader.
function useFold(target: boolean, current: boolean) {
  const [open, setOpen] = useOpenFor(target, current);
  const [wasCurrent, setWasCurrent] = useState(current);
  if (current !== wasCurrent) {
    setWasCurrent(current);
    if (current) setOpen(true);
  }
  return [open, setOpen] as const;
}

function FinishedSteps({ steps, task }: { steps: StepSummary[]; task: Task }) {
  const target = useTargetStep();
  const [open, setOpen] = useOpenFor(
    steps.some((s) => s.slug === target),
    false
  );
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={`${lineCls} h-8 text-[13px] text-ink-3`}
      >
        <Fold open={open} />
        {steps.length} finished
      </button>
      {open && <StepList steps={steps} task={task} />}
    </div>
  );
}

// The look every line of the plan shares: a row with rounded ends that
// takes a tone under the pointer.
const lineCls =
  'flex w-full items-center gap-2.5 rounded-xl px-2.5 text-left transition-colors hover:bg-sunken';

// The rows of a folded round, shown: a sunken tone, so they read as the
// part that folds.
const foldedCls = 'bg-sunken/60';

// An open step, lifted off the canvas onto a white surface of its own with
// some room around it: what is being worked on is the one thing raised.
// Its row stops lighting up there, as the whole surface is the step.
const openCls =
  'my-2 rounded-[20px] bg-surface shadow-lift [&>button]:hover:bg-transparent';

// What an open step holds, under its title. From a phone's width up, a
// thread runs down from the step's mark beside it: what it holds belongs
// to that step.
const threadCls =
  'relative px-2.5 pt-1 pb-2.5 sm:pl-[38px] sm:before:absolute sm:before:top-0 sm:before:bottom-3 sm:before:left-[18.5px] sm:before:w-px sm:before:bg-hairline';

// The small chevron of something that folds, in the mark's column.
function Fold({ open }: { open: boolean }) {
  return (
    <span className="flex w-[18px] shrink-0 justify-center text-ink-3">
      <IconChevronRight
        size={14}
        stroke={2.25}
        className={`transition-transform ${open ? 'rotate-90' : ''}`}
        aria-hidden
      />
    </span>
  );
}

// A section folds as useFold says.
function SectionGroup({
  task,
  section,
  current,
}: {
  task: Task;
  section: Section;
  current: boolean;
}) {
  const target = useTargetStep();
  const [open, setOpen] = useFold(
    section.steps.some((s) => s.slug === target),
    current
  );
  const p = progress(section.steps);
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={`${lineCls} h-9`}
      >
        <Fold open={open} />
        <span className="min-w-0 flex-1 truncate text-sm font-semibold text-ink">
          {section.title}
        </span>
        <Progress done={p.done} total={p.total} />
      </button>
      {open &&
        (section.steps.length > 0 ? (
          <StepList steps={section.steps} task={task} />
        ) : (
          <p className="py-1.5 pr-2.5 pl-[38px] text-sm text-ink-3">
            No steps yet.
          </p>
        ))}
    </div>
  );
}

// How far a section has come: a short bar, deliberately unlike a step's
// mark, and the count.
function Progress({ done, total }: { done: number; total: number }) {
  const pct = total === 0 ? 0 : Math.round((done / total) * 100);
  return (
    <span className="flex shrink-0 items-center gap-2 text-xs text-ink-3 tabular-nums">
      <span
        className="h-1 w-10 overflow-hidden rounded-full bg-sunken-2"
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

// A turn line stands before the step it names, unless that is the gate
// itself: then nothing stands between the no and the gate, and the gate's
// row carries it. A gate's folded rounds are one line in the list, where
// the first of their steps stands; a turn line that folds with them is
// hidden wherever it stands, as it is never the first of a round's parts
// in plan order.
function StepList({ steps, task }: { steps: StepSummary[]; task: Task }) {
  const f = useContext(FoldsContext);
  const me = useHandle();
  const current = openGroups(steps, (s) => yourTurn(s, me));
  const gates = new Map(
    task.sections.flatMap((s) => s.steps).map((s) => [s.path, s])
  );
  const placed = new Set<string>();
  // The turn lines standing before a step: those that do not fold come
  // first, so the no that began the first folded round stands before its
  // fold line.
  const turnsBefore = (path: string) =>
    task.turns
      .filter((t) => t.before === path && t.before !== t.gate)
      .map((t) => ({ turn: t, folded: folds(f.of, t.gate, t.number) }));
  const turnRow = ({ turn, folded }: { turn: Turn; folded: boolean }) => (
    <TurnRow
      key={`${turn.gate}#${turn.number}`}
      turn={turn}
      gate={gates.get(turn.gate)}
      folded={folded}
    />
  );
  const groups = new Map(
    task.sections.flatMap((s) => s.groups).map((g) => [g.slug, g])
  );
  const item = (s: StepSummary) => {
    const r = s.round;
    const folded = !!r && folds(f.of, r.gate, r.number);
    const fold = folded && !placed.has(r.gate) ? f.of.get(r.gate) : null;
    if (fold) placed.add(fold.gate);
    return (
      <Fragment key={s.slug}>
        {turnsBefore(s.path)
          .filter((t) => !t.folded)
          .map(turnRow)}
        {fold && (
          <FoldRow
            fold={fold}
            gate={gates.get(fold.gate)}
            open={f.open.has(fold.gate)}
            onToggle={() => f.toggle(fold.gate)}
          />
        )}
        {turnsBefore(s.path)
          .filter((t) => t.folded && f.open.has(t.turn.gate))
          .map(turnRow)}
        {(!folded || f.open.has(r.gate)) && (
          <StepRow
            step={s}
            task={task}
            folded={folded}
            no={task.turns.findLast(
              (t) => t.gate === s.path && t.before === s.path
            )}
          />
        )}
      </Fragment>
    );
  };
  return (
    <ul>
      {runs(steps).map((run) => {
        const g = run.group ? groups.get(run.group) : undefined;
        if (!g) return run.steps.map(item);
        return (
          <GroupRun
            key={`group-${g.slug}`}
            group={g}
            task={task}
            current={current.has(g.slug)}
          >
            {run.steps.map(item)}
          </GroupRun>
        );
      })}
    </ul>
  );
}

type Group = Section['groups'][number];

// GroupRun is a group of steps: a row over them, inside their section,
// that folds as a section does (see useFold and openGroups). It is not a
// step, so it has no turn and no actions of its own: its mark is a ring of
// how far it has come, in the colour of whose turn it is (see GroupRing),
// and its line says where it stands. Its steps sit indented under it, their
// marks under its ring, so where the group ends is plain.
function GroupRun({
  group,
  task,
  current,
  children,
}: {
  group: Group;
  task: Task;
  current: boolean;
  children: ReactNode;
}) {
  const me = useHandle();
  const member = useMember(task.board);
  const target = useTargetStep();
  const steps = task.sections.flatMap((s) => s.steps);
  const [open, setOpen] = useFold(
    steps.some((s) => s.group === group.slug && s.slug === target),
    current
  );
  const meta = groupMeta(group, steps, me);
  const cur = steps.find((s) => s.path === group.current?.[0]);
  let tone: RingTone = 'waiting';
  if (cur?.held) tone = task.driver === me ? 'mine' : 'waiting';
  else if (cur && yourTurn(cur, me)) tone = 'mine';
  else if (cur && cur.state !== 'waiting' && !watches(cur)) {
    const who = doer(cur);
    tone = kindOf(who, member(who));
  }
  return (
    <li id={`group-${group.slug}`}>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        title={group.description || undefined}
        className={`${lineCls} min-h-10 py-2`}
      >
        <Fold open={open} />
        <GroupRing
          state={group.state}
          arc={ringArc(group.progress)}
          tone={tone}
          label={groupWords(group, steps)}
        />
        <span className="min-w-0 flex-1">
          <span className="line-clamp-2 text-[15px] leading-snug font-medium text-ink">
            {group.title}
          </span>
          <span
            className={`mt-0.5 block truncate text-[13px] sm:hidden ${tone === 'mine' && group.state === 'under_way' ? 'text-primary' : 'text-ink-3'}`}
          >
            {meta}
          </span>
        </span>
        <span
          className={`hidden max-w-[45%] shrink-0 truncate text-[13px] tabular-nums sm:block ${tone === 'mine' && group.state === 'under_way' ? 'text-primary' : 'text-ink-3'}`}
        >
          {meta}
        </span>
      </button>
      {open && (
        <ul aria-label={group.title} className="pl-7">
          {children}
        </ul>
      )}
    </li>
  );
}

// FoldRow is a gate's rounds that are over, folded: how many and how long
// they took, from the no that began the first to the end of the last.
// Unfolded, their rows sit on a sunken tone under it, so what folds again
// is plain.
function FoldRow({
  fold,
  gate,
  open,
  onToggle,
}: {
  fold: RoundFold;
  gate?: StepSummary;
  open: boolean;
  onToggle: () => void;
}) {
  const n = fold.rounds.length;
  const span =
    fold.from && fold.to
      ? spanWords(
          Math.max(
            0,
            new Date(fold.to).getTime() - new Date(fold.from).getTime()
          )
        )
      : undefined;
  const which =
    n === 1
      ? `Round ${fold.rounds[0]}`
      : `Rounds ${fold.rounds.slice(0, -1).join(', ')} and ${fold.rounds[n - 1]}`;
  const parts = [
    `${fold.steps} step${fold.steps === 1 ? '' : 's'}`,
    ...(fold.turns > 0
      ? [`${fold.turns} no${fold.turns === 1 ? '' : 's'}`]
      : []),
  ];
  return (
    <li>
      <button
        type="button"
        aria-expanded={open}
        onClick={onToggle}
        title={`${which} of ${gate?.title ?? splitPath(fold.gate).step}: ${parts.join(' and ')}`}
        className={`${lineCls} min-h-8 py-1 text-[13px] text-ink-3`}
      >
        <Fold open={open} />
        <span className="min-w-0 flex-1 truncate">
          <IconRotate
            size={14}
            stroke={2}
            className="mr-1 inline align-[-2px]"
            aria-hidden
          />
          {n} round{n === 1 ? '' : 's'}
          {span && ` · ${span}`}
        </span>
      </button>
    </li>
  );
}

type Turn = Task['turns'][number];

// A gate's turn that ended in no: not a step, so it has no state or
// actions of its own, and takes the quiet look of a finished step. It
// draws the gate's mark with a dash, names the turn, who said no and what
// they said, and leads to the gate's page at the comment the note is kept
// as.
function TurnRow({
  turn,
  gate,
  folded,
}: {
  turn: Turn;
  gate?: StepSummary;
  folded?: boolean;
}) {
  const tz = useTimeZone();
  const now = useNow();
  const { board, task, step } = splitPath(turn.gate);
  const member = useMember(board);
  const shape =
    !gate || gate.kind !== 'work'
      ? 'wait'
      : kindOf(gate.owner ?? '', member(gate.owner ?? ''));
  // How long the turn lasted before the no: a wait step waited that long
  // for what came back, and a work step's turn took it.
  const began = gate?.pushbacks?.find(
    (p) => p.number === turn.number
  )?.turn_started_at;
  const span =
    began &&
    spanWords(
      Math.max(0, new Date(turn.at).getTime() - new Date(began).getTime())
    );
  return (
    <li className={`rounded-xl ${folded ? foldedCls : ''}`}>
      <Link
        to="/$board/$task/$step"
        params={{ board, task, step: step! }}
        hash={`comment-${turn.comment_id}`}
        title={`Turn ${turn.number} of ${turn.gate_title} ended in no · ${moment(new Date(turn.at), now, tz)}`}
        className={`${lineCls} min-h-8 items-start py-1.5`}
      >
        <span className="mt-0.5 flex">
          <StepMark state="no" kind={shape} size={16} />
        </span>
        <span className="min-w-0 flex-1 text-sm text-ink-3">
          <span className="block truncate">
            <span className="text-ink-2">{turn.gate_title}</span> · turn{' '}
            {turn.number}: no
            {span && ` · ${gate?.kind === 'work' ? 'took' : 'waited'} ${span}`}
          </span>
          <span className="line-clamp-2 text-[13px] leading-snug">
            <Who who={turn.by} board={board} />: {turn.note}
          </span>
        </span>
        <span className="shrink-0 text-[13px] text-ink-3 tabular-nums">
          {ago(new Date(turn.at), now, tz)}
        </span>
      </Link>
    </li>
  );
}

// A step in the list. Its description and actions stay folded until it is
// opened, so a long plan stays scannable. A line under the title says what
// the step's rounds make of it (see RowNote), and its round stands beside
// its meta.
function StepRow({
  step,
  task,
  no,
  folded,
}: {
  step: StepSummary;
  task: Task;
  no?: Turn; // the gate's last no, when nothing stands between them
  folded?: boolean; // in a round that folds, shown unfolded
}) {
  const sections = task.sections;
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const targeted = useTargetStep() === step.slug;
  const [open, setOpen] = useOpenFor(targeted, false);
  const done = finished(step.state);
  const overdue = !!step.due && !done && new Date(step.due) < now;
  const round = roundOf(step);
  // What the line leaves out, for the pointer: the full status, and when
  // and by whom a finished step was finished.
  const hint = step.held
    ? 'Came back no · waiting for a plan'
    : step.finished_by
      ? `${step.state === 'dropped' ? 'Dropped' : 'Done'} by ${ownerText(step.finished_by, me)}${step.finished_at ? ` · ${moment(new Date(step.finished_at), now, tz)}` : ''}`
      : status(step, me, now, tz).text +
        (step.due ? ` · ${dueText(new Date(step.due), overdue, now, tz)}` : '');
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
      data-open={open || undefined}
      className={`scroll-mt-20 ${open ? openCls : `rounded-xl ${folded ? foldedCls : ''}`} ${targeted ? 'ring-2 ring-primary/40' : ''}`}
    >
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        title={hint}
        className={`${lineCls} outline-none focus-visible:ring-2 focus-visible:ring-primary/40 ${done ? 'min-h-8 py-1' : 'min-h-10 py-2'} ${open ? 'min-h-12 py-3' : ''}`}
      >
        <StateIcon step={step} size={done ? 16 : 18} driver={task.driver} />
        <span className="min-w-0 flex-1">
          <span
            className={`block ${
              done
                ? `text-sm ${open ? 'text-ink-2' : 'truncate text-ink-3'} ${step.state === 'dropped' ? 'line-through decoration-ink-3/50' : ''}`
                : 'line-clamp-2 text-[15px] leading-snug font-[450] text-ink'
            }`}
          >
            {step.title}
          </span>
          <RowNote step={step} task={task} no={no} />
        </span>
        {round && (
          <span className="shrink-0 text-[13px] text-ink-3">round {round}</span>
        )}
        {step.held ? (
          <MetaBox>
            <span
              className={`min-w-0 truncate ${task.driver === me ? 'font-medium text-primary' : ''}`}
            >
              {task.driver === me ? (
                'Your turn'
              ) : (
                <Who who={task.driver} board={task.board} />
              )}
            </span>
          </MetaBox>
        ) : (
          <StepMeta step={step} />
        )}
      </button>
      {open && <OpenStep path={step.path} sections={sections} />}
    </li>
  );
}

// RowNote is the line under a step's title about its rounds: a gate's no
// when nothing stands between them (on a held gate, that it waits for a
// plan), what replaced a step dropped for another way, or else the work a
// gate's no would put in front of it, so the plan shows the loop before
// anything has come back.
function RowNote({
  step,
  task,
  no,
}: {
  step: StepSummary;
  task: Task;
  no?: Turn;
}) {
  const steps = task.sections.flatMap((s) => s.steps);
  const titleOf = (path: string) =>
    steps.find((s) => s.path === path)?.title ?? splitPath(path).step;
  const parts: ReactNode[] = [];
  if (no) parts.push(`No: ${no.note}`);
  if (step.held) parts.push('waiting for a plan');
  if (step.state === 'dropped' && step.instead?.length) {
    parts.push(
      `${no ? 'replaced' : 'Replaced'} by ${step.instead.map(titleOf).join(', ')}`
    );
  }
  if (parts.length === 0 && !finished(step.state) && step.rework?.length) {
    parts.push(
      `On no: ${step.rework.map((r) => (r.owner ? `${r.title} · ${r.owner}` : r.title)).join(' → ')}`
    );
  }
  if (parts.length === 0) return null;
  return (
    <span
      className={`mt-0.5 line-clamp-2 text-[13px] leading-snug ${step.held ? 'text-ink-2' : 'text-ink-3'}`}
    >
      {parts.join(' · ')}
    </span>
  );
}

// StepMeta is the little the line says on its right: the step's due date
// while it is due, then who it is with or what it waits on. Only the
// member's own turn is in colour, and an overdue date. A wait step or a
// timer says how its wait goes instead (see WatchMeta). A ready step says
// how long it has waited for someone once that is an hour: the waiting
// worth fixing.
function StepMeta({ step }: { step: StepSummary }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const { board, task } = splitPath(step.path);
  const queued = useTaskTime(board, task).data?.queued;
  if (watches(step)) return <WatchMeta step={step} />;
  const done = finished(step.state);
  const overdue = !!step.due && !done && new Date(step.due) < now;
  const mine = yourTurn(step, me);
  const age =
    step.state === 'open' && step.ready
      ? readyWords(queued?.find((x) => x.path === step.path)?.since, now)
      : undefined;
  let what: ReactNode;
  switch (step.state) {
    case 'waiting':
      what =
        step.wait?.flavor === 'ask' ? (
          <AskMeta step={step} />
        ) : step.wait?.until ? (
          `Until ${shortDate(new Date(step.wait.until), now, tz)}`
        ) : step.wait?.waiting_on ? (
          `On ${step.wait.waiting_on}`
        ) : (
          'Waiting'
        );
      break;
    case 'running':
      what = mine ? 'You’re on it' : <Who who={doer(step)} board={board} />;
      break;
    case 'open':
      what = mine ? 'Your turn' : <Who who={doer(step)} board={board} />;
      break;
    default:
      what = step.finished_by ? (
        <Who who={step.finished_by} board={board} />
      ) : null;
  }
  return (
    <MetaBox>
      {step.due && !done && (
        <span className={overdue ? 'font-medium text-err' : ''}>
          {overdue
            ? 'Overdue'
            : dueText(new Date(step.due), false, now, tz).replace(/^due /, '')}
        </span>
      )}
      {age && <span className="shrink-0">{age}</span>}
      {what && (
        <span
          className={`min-w-0 truncate ${mine ? 'font-medium text-primary' : ''}`}
        >
          {what}
        </span>
      )}
    </MetaBox>
  );
}

function MetaBox({ children }: { children: ReactNode }) {
  return (
    <span className="flex max-w-[50%] shrink-0 items-center gap-2 text-[13px] text-ink-3">
      {children}
    </span>
  );
}

// AskMeta: whom a step is asked of, and by when; red once that has passed.
function AskMeta({ step }: { step: StepSummary }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const to = (step.wait?.to ?? []).map((t) => ownerText(t, me)).join(', ');
  const due = step.wait?.due;
  return (
    <span className={askOverdue(step, now) ? 'font-medium text-err' : ''}>
      Asked {to}
      {due && ` · due ${shortDate(new Date(due), now, tz)}`}
    </span>
  );
}

// WatchMeta is a wait step's or a timer's meta: who will say it happened
// (the owner's avatar) and how its wait goes. Before its turn, how long it
// should take; while it waits, which day of how many and when its owner
// last looked; at a look, the owner, or "Did it happen?" in iris when that
// is the member; once late, how late, in red; once done, how long it took.
// A timer says when it ends.
function WatchMeta({ step }: { step: StepSummary }) {
  const me = useHandle();
  const tz = useTimeZone();
  const now = useNow();
  const board = splitPath(step.path).board;
  const member = useMember(board);
  const timer = step.kind === 'timer';
  const owner =
    !timer && step.owner ? (
      <Avatar who={step.owner} member={member(step.owner)} size={18} />
    ) : null;
  const text = (t: ReactNode, cls = '') => (
    <span className={`min-w-0 truncate ${cls}`}>{t}</span>
  );
  const phase = waitPhase(step, now);
  switch (phase) {
    case 'before':
      return (
        <MetaBox>
          {owner}
          {timer
            ? text(
                step.for
                  ? durationWords(step.for)
                  : step.due && untilWords(step.due, now, tz)
              )
            : text(
                step.within
                  ? `~${durationWords(step.within)}`
                  : step.due && `Due ${shortDate(new Date(step.due), now, tz)}`
              )}
        </MetaBox>
      );
    case 'waiting': {
      if (timer) {
        const until = step.wait?.until ?? step.due;
        return <MetaBox>{until && text(untilWords(until, now, tz))}</MetaBox>;
      }
      const looked = lastLook(step);
      const days =
        (step.started_at &&
          step.due &&
          dayOf(step.started_at, step.due, now, tz)) ||
        (step.due && `Due ${moment(new Date(step.due), now, tz)}`);
      // On a phone the row has room for the days alone.
      return (
        <MetaBox>
          {owner}
          {text(
            <>
              {days}
              {looked && (
                <span className="max-sm:hidden">
                  {days && ' · '}
                  {lookedWords(looked, now, tz)}
                </span>
              )}
            </>
          )}
        </MetaBox>
      );
    }
    case 'look':
      return yourTurn(step, me) ? (
        <MetaBox>{text('Did it happen?', 'font-medium text-primary')}</MetaBox>
      ) : (
        <MetaBox>
          {step.owner ? text(<Who who={step.owner} board={board} />) : null}
        </MetaBox>
      );
    case 'overdue':
      return (
        <MetaBox>
          {owner}
          {text(lateWords(step.due!, now), 'font-medium text-err')}
        </MetaBox>
      );
    case 'asked':
      return <MetaBox>{text(<AskMeta step={step} />)}</MetaBox>;
    case 'done':
      return (
        <MetaBox>
          {text(
            tookWords(step.started_at, step.finished_at) ??
              (step.finished_by && <Who who={step.finished_by} board={board} />)
          )}
        </MetaBox>
      );
    default:
      return (
        <MetaBox>
          {step.finished_by &&
            text(<Who who={step.finished_by} board={board} />)}
        </MetaBox>
      );
  }
}

function OpenStep({ path, sections }: { path: string; sections: Section[] }) {
  const { board, task, step } = splitPath(path);
  const q = useStep(board, task, step!);
  const navigate = useNavigate();
  const [editing, setEditing] = useState(false);
  const [copied, copyLink] = useCopyStepLink(path);
  return (
    <div className={threadCls}>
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
        <StepBody
          step={q.data}
          note={copied ? 'Link copied' : undefined}
          more={[
            {
              label: 'Edit the step',
              icon: <IconPencil size={18} />,
              onSelect: () => setEditing(true),
            },
            {
              label: 'Copy a link to it',
              icon: <IconLink size={18} />,
              onSelect: copyLink,
            },
            {
              label: 'Open on its own page',
              icon: <IconArrowUpRight size={18} />,
              onSelect: () =>
                void navigate({
                  to: '/$board/$task/$step',
                  params: { board, task, step: step! },
                }),
            },
          ]}
        />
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

// useCopyStepLink copies the step's permalink and points the address bar
// at it too; `copied` stays true for a moment after.
function useCopyStepLink(path: string) {
  const { board, task, step } = splitPath(path);
  const navigate = useNavigate();
  const [copied, setCopied] = useState(false);
  const hash = `step-${step!}`;
  const copy = () => {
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
  };
  return [copied, copy] as const;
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
    <Card className="p-1.5">
      {!headerless && (
        <div className="flex items-center gap-0.5 pl-2.5">
          <span className="min-w-0 flex-1 truncate text-[13px] font-semibold tracking-[0.01em] text-ink-2">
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
          className="flex gap-2 px-2.5 pb-2"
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
        <div className="mx-1 mb-2 rounded-xl bg-err-soft p-3 text-sm text-on-err-soft">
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
      {section.steps.length > 0 && (
        <ul>
          {runs(section.steps).map((run) => {
            const rows = run.steps.map((s) => (
              <EditStepRow
                key={s.slug}
                task={task}
                step={s}
                spots={moveSpots(section.steps, section.steps.indexOf(s))}
              />
            ));
            const g = run.group
              ? section.groups.find((g) => g.slug === run.group)
              : undefined;
            if (!g) return rows;
            return (
              <EditGroupRun key={`group-${g.slug}`} task={task} group={g}>
                {rows}
              </EditGroupRun>
            );
          })}
        </ul>
      )}
      <AddStep
        board={board}
        task={slug}
        section={section.slug}
        startOpen={headerless && section.steps.length === 0}
      />
    </Card>
  );
}

// EditGroupRun is a group in the plan editor: its title over its steps,
// with a button to change the title and the spec. Its steps move within it
// (see moveSpots); a group is made, and steps join one, from the CLI.
function EditGroupRun({
  task,
  group,
  children,
}: {
  task: Task;
  group: Group;
  children: ReactNode;
}) {
  const [editing, setEditing] = useState(false);
  const [title, setTitle] = useState(group.title);
  const [description, setDescription] = useState(group.description);
  const afterWrite = useAfterWrite(task.board, task.slug);
  const steps = task.sections.flatMap((s) => s.steps);
  const save = $api.useMutation(
    'patch',
    '/api/v1/boards/{board}/tasks/{task}/groups/{group}',
    { onSuccess: () => setEditing(false), onSettled: () => afterWrite() }
  );
  const open = () => {
    setTitle(group.title);
    setDescription(group.description);
    setEditing(!editing);
  };
  return (
    <li
      data-open={editing || undefined}
      className={editing ? openCls : 'rounded-xl'}
    >
      <div className="flex items-center gap-0.5 rounded-xl pl-2.5 hover:bg-sunken">
        <GroupRing
          state={group.state}
          arc={ringArc(group.progress)}
          tone="waiting"
          label={groupWords(group, steps)}
        />
        <span className="ml-2 min-w-0 flex-1 truncate text-[15px] font-medium">
          {group.title}
        </span>
        <IconButton
          label={`Edit ${group.title}`}
          pressed={editing}
          onClick={open}
        >
          <IconPencil size={17} />
        </IconButton>
      </div>
      {editing && (
        <form
          className={`${threadCls} space-y-2`}
          onSubmit={(e) => {
            e.preventDefault();
            const t = title.trim();
            if (!t) return;
            const body: {
              version: number;
              title?: string;
              description?: string;
            } = { version: group.version };
            if (t !== group.title) body.title = t;
            if (description !== group.description)
              body.description = description;
            if (!body.title && body.description === undefined) {
              setEditing(false);
              return;
            }
            save.mutate({
              params: {
                path: { board: task.board, task: task.slug, group: group.slug },
              },
              body,
            });
          }}
        >
          <label className="block">
            <span className="text-sm font-medium text-ink-2">Title</span>
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className={`${inputCls} mt-1`}
              autoFocus
            />
          </label>
          <label className="block">
            <span className="text-sm font-medium text-ink-2">Spec</span>
            <span className="block text-[13px] text-ink-3">
              Markdown. What the whole thing is; its steps say only their part.
            </span>
            <textarea
              rows={6}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className={`${inputCls} mt-1 resize-y`}
            />
          </label>
          <div className="flex gap-2">
            <Button
              type="submit"
              tone="primary"
              disabled={!title.trim() || save.isPending}
            >
              Save
            </Button>
            <Button tone="ghost" onClick={() => setEditing(false)}>
              Cancel
            </Button>
          </div>
          <ErrorLine error={save.error} />
        </form>
      )}
      <ul aria-label={group.title} className="pl-7">
        {children}
      </ul>
    </li>
  );
}

function EditStepRow({
  task,
  step,
  spots,
}: {
  task: Task;
  step: StepSummary;
  spots: { up?: number; down?: number };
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
    <li
      data-open={editing || undefined}
      className={editing ? openCls : 'rounded-xl'}
    >
      <div className="flex items-center gap-0.5 rounded-xl pl-2.5 hover:bg-sunken">
        <StateIcon step={step} />
        <span
          className={`ml-2 min-w-0 flex-1 truncate text-[15px] font-[450] ${finished(step.state) ? 'text-ink-3' : ''} ${step.state === 'dropped' ? 'line-through' : ''}`}
        >
          {step.title}
        </span>
        <IconButton
          label={`Move ${step.title} up`}
          disabled={spots.up === undefined || move.isPending}
          onClick={() =>
            move.mutate({ params: { path }, body: { position: spots.up! } })
          }
        >
          <IconArrowUp size={17} />
        </IconButton>
        <IconButton
          label={`Move ${step.title} down`}
          disabled={spots.down === undefined || move.isPending}
          onClick={() =>
            move.mutate({ params: { path }, body: { position: spots.down! } })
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
        <div className={threadCls}>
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
      className={`flex size-9 shrink-0 items-center justify-center rounded-full text-ink-3 transition-colors hover:bg-sunken-2 hover:text-ink disabled:opacity-30 disabled:hover:bg-transparent ${pressed ? 'bg-primary-soft text-on-primary-soft' : ''}`}
    >
      {children}
    </button>
  );
}
