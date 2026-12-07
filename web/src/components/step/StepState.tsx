import { splitPath } from '../../api/client';
import { useHandle } from '../../api/me';
import { useMember, type StepSummary } from '../../api/task';
import { doer, kindOf, yourTurn, type Kind } from '../../task/logic';

type StepLike = Pick<
  StepSummary,
  | 'path'
  | 'state'
  | 'ready'
  | 'owner'
  | 'claimed_by'
  | 'claimed_at'
  | 'finished_by'
  | 'wait'
>;

// The mark at the start of a step. Its shape says who does the work: a
// circle for a person, a rounded square for an agent. What is drawn in it
// says where the step stands: an outline is ready, a dashed one not yet, a
// dot is under way, bars are paused, dots wait on an answer, a check is
// done, a cross dropped. A new state is a new thing drawn in the shape.
//
// Colour is spent on what matters now: iris when it is the member's turn,
// the doer's own colour (clay for people, teal for agents) while the work
// is theirs, a soft green once it is done. The rest stays ink.
export function StateIcon({
  step,
  size = 18,
}: {
  step: StepLike;
  size?: number;
}) {
  const me = useHandle();
  const member = useMember(splitPath(step.path).board);
  const who = doer(step);
  const kind = kindOf(who, member(who));
  return (
    <StepMark
      state={markState(step)}
      kind={kind}
      tone={tone(step, kind, me)}
      size={size}
    />
  );
}

export type MarkState =
  | 'blocked'
  | 'ready'
  | 'running'
  | 'paused'
  | 'asked'
  | 'done'
  | 'dropped';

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

export type MarkTone = 'mine' | 'human' | 'agent' | 'quiet' | 'done';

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
  done: 'text-ok',
};

const label: Record<MarkState, string> = {
  blocked: 'Not ready',
  ready: 'Ready',
  running: 'Running',
  paused: 'Waiting',
  asked: 'Asked',
  done: 'Done',
  dropped: 'Dropped',
};

// StepMark draws the mark on a 16-unit grid. pathLength makes the dashes of
// a step that is not ready fall the same on a circle and a square.
export function StepMark({
  state,
  kind,
  tone = 'quiet',
  size = 18,
}: {
  state: MarkState;
  kind: Kind;
  tone?: MarkTone;
  size?: number;
}) {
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
    ) : (
      <circle cx={8} cy={8} r={6.25} pathLength={24} />
    );
  const fill =
    kind === 'agent' ? (
      <rect x={1} y={1} width={14} height={14} rx={3.4} />
    ) : (
      <circle cx={8} cy={8} r={7} />
    );
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      role="img"
      aria-label={`${label[state]}${kind === 'agent' ? ', an agent’s step' : ''}`}
      className={`shrink-0 ${toneCls[tone]}`}
      fill="none"
      stroke="currentColor"
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {filled ? (
        <g
          stroke="none"
          fill="currentColor"
          opacity={state === 'done' ? 0.2 : 0.12}
        >
          {fill}
        </g>
      ) : (
        <g strokeDasharray={state === 'blocked' ? '1.55 1.45' : undefined}>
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
      {state === 'done' && (
        <path d="M5 8.3 7.1 10.4 11.1 6" strokeWidth={1.8} />
      )}
      {state === 'dropped' && <path d="M5.9 5.9l4.2 4.2M10.1 5.9l-4.2 4.2" />}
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
