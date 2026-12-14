import { useId } from 'react';
import { splitPath } from '../../api/client';
import { useHandle } from '../../api/me';
import { useMember, type StepSummary } from '../../api/task';
import { useNow } from '../../now';
import { doer, kindOf, yourTurn, type Kind } from '../../task/logic';
import { dueFraction, waitPhase, watches } from '../../task/waits';

type StepLike = Pick<
  StepSummary,
  | 'path'
  | 'kind'
  | 'state'
  | 'ready'
  | 'owner'
  | 'claimed_by'
  | 'claimed_at'
  | 'finished_by'
  | 'started_at'
  | 'due'
  | 'wait'
  | 'held'
>;

// The mark at the start of a step. Its shape says what the step needs: a
// circle is a person's work, a rounded square an agent's, and a diamond a
// wait step or a timer, whoever watches it, so watching never reads as
// work. What is drawn in the shape says where the step stands: an outline
// is ready, a dashed one not yet, a dot is under way, dots wait on an
// answer, a check is done, a cross dropped, and a dash is a turn that
// ended in no. A diamond fills from the bottom as its due draws near and
// is full once it is late; a timer's has clock hands. A new state is a new thing drawn in the shape.
//
// Colour is spent on what matters now: iris when it is the member's turn
// (their own look at a wait too), the doer's own colour (clay for people,
// teal for agents) while the work is theirs or it is their look, red once
// a wait is past its due, a soft green once it is done. The rest, waiting
// included, stays ink.
//
// A held gate (it came back no, and nobody has said what follows) is drawn
// as a step not yet ready with the dash of its no, in iris for the task's
// driver, whose turn it is: pass `driver` where it is known.
export function StateIcon({
  step,
  size = 18,
  driver,
}: {
  step: StepLike;
  size?: number;
  driver?: string;
}) {
  const me = useHandle();
  const now = useNow();
  const member = useMember(splitPath(step.path).board);
  const who = doer(step);
  const kind = kindOf(who, member(who));
  if (step.held && step.state === 'open') {
    return (
      <StepMark
        state="held"
        kind={watches(step) ? 'wait' : kind}
        tone={driver && driver === me ? 'mine' : 'quiet'}
        size={size}
      />
    );
  }
  if (watches(step)) {
    const owner = kindOf(step.owner ?? '', member(step.owner));
    const timer = step.kind === 'timer';
    const fill = timer ? 0 : dueFraction(step, now);
    const mine = yourTurn(step, me);
    let state: MarkState;
    let tone: MarkTone = 'quiet';
    switch (waitPhase(step, now)) {
      case 'before':
        state = 'blocked';
        break;
      case 'waiting':
        state = 'waiting';
        break;
      case 'look':
        state = 'ready';
        tone = mine ? 'mine' : owner;
        break;
      case 'overdue':
        state = 'late';
        tone = 'late';
        break;
      case 'asked':
        state = 'asked';
        tone = mine ? 'mine' : 'quiet';
        break;
      case 'done':
        state = 'done';
        tone = 'done';
        break;
      case 'dropped':
        state = 'dropped';
    }
    return (
      <StepMark
        state={state}
        kind="wait"
        tone={tone}
        fill={fill}
        clock={timer}
        size={size}
      />
    );
  }
  return (
    <StepMark
      state={markState(step)}
      kind={kind}
      tone={tone(step, kind, me)}
      size={size}
    />
  );
}

// A mark's shape: whose work it is, or a wait.
export type Shape = Kind | 'wait';

export type MarkState =
  | 'blocked'
  | 'ready'
  | 'running'
  | 'paused'
  | 'asked'
  | 'waiting' // a wait filling towards its due
  | 'late' // a wait past its due: full
  | 'done'
  | 'dropped'
  | 'no' // a gate's turn that ended in no: a line in the plan, not a step
  | 'held'; // a gate that came back no, waiting for a plan

function markState(step: StepLike): MarkState {
  switch (step.state) {
    case 'open':
      return step.ready ? 'ready' : 'blocked';
    case 'waiting':
      return step.wait?.flavor === 'ask' ? 'asked' : 'paused';
    default:
      return step.state;
  }
}

export type MarkTone = 'mine' | 'human' | 'agent' | 'quiet' | 'late' | 'done';

function tone(step: StepLike, kind: Kind, me: string | undefined): MarkTone {
  if (yourTurn(step, me)) return 'mine';
  if (step.state === 'done') return 'done';
  if (step.state === 'running' || (step.state === 'open' && step.ready)) {
    return kind;
  }
  return 'quiet';
}

const toneCls: Record<MarkTone, string> = {
  mine: 'text-primary',
  human: 'text-human',
  agent: 'text-agent',
  quiet: 'text-ink-3',
  late: 'text-err',
  done: 'text-ok',
};

const label: Record<MarkState, string> = {
  blocked: 'Not ready',
  ready: 'Ready',
  running: 'Running',
  paused: 'Waiting',
  asked: 'Asked',
  waiting: 'Waiting',
  late: 'Late',
  done: 'Done',
  dropped: 'Dropped',
  no: 'Came back no',
  held: 'Came back no, waiting for a plan',
};

const waitLabel: Partial<Record<MarkState, string>> = {
  blocked: 'Not started',
  ready: 'Did it happen?',
};

// The diamond, drawn and filled.
const DIAMOND = 'M8 1.5 14.5 8 8 14.5 1.5 8Z';
const DIAMOND_FILL = 'M8 .6 15.4 8 8 15.4 .6 8Z';

// StepMark draws the mark on a 16-unit grid. pathLength makes the dashes of
// a step that is not ready fall the same on a circle, a square and a
// diamond. `fill` (0 to 1) is how far a wait has got towards its due, drawn
// from the bottom up; `clock` puts a timer's hands in it.
export function StepMark({
  state,
  kind,
  tone = 'quiet',
  size = 18,
  fill = 0,
  clock,
}: {
  state: MarkState;
  kind: Shape;
  tone?: MarkTone;
  size?: number;
  fill?: number;
  clock?: boolean;
}) {
  // An id fit for url(#…): useId's has characters that are not.
  const clip = `mk${useId().replace(/[^\w-]/g, '')}`;
  const filled = state === 'done' || state === 'dropped';
  const outline =
    kind === 'agent' ? (
      <rect
        x={1.75}
        y={1.75}
        width={12.5}
        height={12.5}
        rx={3}
        pathLength={24}
      />
    ) : kind === 'wait' ? (
      <path d={DIAMOND} pathLength={24} />
    ) : (
      <circle cx={8} cy={8} r={6.25} pathLength={24} />
    );
  const solid =
    kind === 'agent' ? (
      <rect x={1} y={1} width={14} height={14} rx={3.4} />
    ) : kind === 'wait' ? (
      <path d={DIAMOND_FILL} />
    ) : (
      <circle cx={8} cy={8} r={7} />
    );
  const level =
    state === 'late' ? 1 : state === 'waiting' || state === 'ready' ? fill : 0;
  const name =
    kind === 'wait'
      ? `${(clock && state !== 'done' && state !== 'dropped' ? 'Timer, ' : '') + (waitLabel[state] ?? label[state])}`
      : `${label[state]}${kind === 'agent' ? ', an agent’s step' : ''}`;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      role="img"
      aria-label={name}
      className={`shrink-0 ${toneCls[tone]}`}
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {level > 0 && (
        <>
          <defs>
            <clipPath id={clip}>
              <path d={DIAMOND} />
            </clipPath>
          </defs>
          <rect
            x={0}
            y={(14.5 - level * 13).toFixed(2)}
            width={16}
            height={16}
            clipPath={`url(#${clip})`}
            fill="currentColor"
            stroke="none"
            opacity={state === 'late' ? 0.3 : 0.26}
          />
        </>
      )}
      {filled ? (
        <g
          stroke="none"
          fill="currentColor"
          opacity={state === 'done' ? 0.2 : 0.12}
        >
          {solid}
        </g>
      ) : (
        <g
          strokeDasharray={
            state === 'blocked' || state === 'held' ? '1.55 1.45' : undefined
          }
        >
          {outline}
        </g>
      )}
      {state === 'running' &&
        (kind === 'agent' ? (
          <rect
            x={5.25}
            y={5.25}
            width={5.5}
            height={5.5}
            rx={1.6}
            fill="currentColor"
            stroke="none"
          />
        ) : (
          <circle cx={8} cy={8} r={2.9} fill="currentColor" stroke="none" />
        ))}
      {state === 'paused' && <path d="M6.4 5.9v4.2M9.6 5.9v4.2" />}
      {state === 'asked' && (
        <g fill="currentColor" stroke="none">
          <circle cx={5.3} cy={8} r={0.95} />
          <circle cx={8} cy={8} r={0.95} />
          <circle cx={10.7} cy={8} r={0.95} />
        </g>
      )}
      {clock && !filled && <path d="M8 5.3V8l1.9 1.3" strokeWidth={1.4} />}
      {state === 'done' && (
        <path d="M5 8.3 7.1 10.4 11.1 6" strokeWidth={1.8} />
      )}
      {state === 'dropped' && <path d="M5.9 5.9l4.2 4.2M10.1 5.9l-4.2 4.2" />}
      {(state === 'no' || state === 'held') && (
        <path d="M5.4 8h5.2" strokeWidth={1.8} />
      )}
    </svg>
  );
}

export type TaskState = 'active' | 'on_hold' | 'done' | 'abandoned';

// TaskMark is a task's mark in a list: the step mark one level up, on the
// same grid. A live task is a ring with a wedge inside that grows as its
// plan gets done, in the green of done steps; a task with no plan yet is a
// dashed ring. On hold is the paused bars; done and abandoned are drawn as
// a done and a dropped step are.
export function TaskMark({
  state,
  done,
  total,
  size = 18,
}: {
  state: TaskState;
  done: number;
  total: number;
  size?: number;
}) {
  if (state === 'done' || state === 'abandoned') {
    return (
      <StepMark
        state={state === 'done' ? 'done' : 'dropped'}
        kind="human"
        tone={state === 'done' ? 'done' : 'quiet'}
        size={size}
      />
    );
  }
  if (state === 'on_hold') {
    return <StepMark state="paused" kind="human" size={size} />;
  }
  const pct = total === 0 ? 0 : Math.round((done / total) * 100);
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      role="img"
      aria-label={
        total === 0 ? 'No plan yet' : `${done} of ${total} steps done`
      }
      className="shrink-0"
      fill="none"
    >
      <circle
        cx={8}
        cy={8}
        r={6.25}
        stroke="currentColor"
        strokeWidth={1.6}
        pathLength={24}
        strokeDasharray={total === 0 ? '1.55 1.45' : undefined}
        className="text-ink-3/55"
      />
      {pct === 100 ? (
        <circle cx={8} cy={8} r={4} fill="currentColor" className="text-ok" />
      ) : (
        pct > 0 && (
          <circle
            cx={8}
            cy={8}
            r={2}
            stroke="currentColor"
            strokeWidth={4}
            pathLength={100}
            strokeDasharray={`${pct} 100`}
            transform="rotate(-90 8 8)"
            className="text-ok"
          />
        )
      )}
    </svg>
  );
}

// Whose turn a group's ring shows: the member's own, a person's, an
// agent's, or a wait (ink, as a waiting step's mark is).
export type RingTone = 'mine' | 'human' | 'agent' | 'waiting';

const ringToneCls: Record<RingTone, string> = {
  mine: 'text-primary',
  human: 'text-human',
  agent: 'text-agent',
  waiting: 'text-ink-2',
};

// GroupRing is a group's mark: an outline ring, as a group is not a step
// and has no shape of whose work it is. Done is a full green ring with a
// check, not reached a dashed ring, dropped a quiet ring with a cross, and
// under way a faint track with an arc for its share done (see ringArc), in
// the colour of whose turn it is.
export function GroupRing({
  state,
  arc,
  tone,
  label,
  size = 18,
}: {
  state: 'not_reached' | 'under_way' | 'done' | 'dropped';
  arc: number;
  tone: RingTone;
  label: string;
  size?: number;
}) {
  const ring = { cx: 8, cy: 8, r: 6.2, stroke: 'currentColor' } as const;
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      role="img"
      aria-label={label}
      className="shrink-0"
      fill="none"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {state === 'done' ? (
        <g className="text-ok">
          <circle {...ring} />
          <path
            d="M5.2 8.3 7.2 10.2 10.9 6.2"
            stroke="currentColor"
            strokeWidth={1.6}
          />
        </g>
      ) : state === 'not_reached' ? (
        // Eight dashes on the ring's length of 100, so they meet evenly.
        <circle
          {...ring}
          pathLength={100}
          strokeDasharray="7.5 5"
          strokeLinecap="butt"
          className="text-ink-3"
        />
      ) : state === 'dropped' ? (
        <g className="text-ink-3">
          <circle {...ring} opacity={0.45} />
          <path
            d="M6.1 6.1l3.8 3.8M9.9 6.1l-3.8 3.8"
            stroke="currentColor"
            strokeWidth={1.6}
          />
        </g>
      ) : (
        <>
          <circle {...ring} className="text-ink-3/25" />
          <circle
            {...ring}
            pathLength={100}
            strokeDasharray={`${arc} 100`}
            strokeLinecap="butt"
            transform="rotate(-90 8 8)"
            className={ringToneCls[tone]}
          />
        </>
      )}
    </svg>
  );
}
