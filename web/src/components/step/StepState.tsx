import {
  IconCircle,
  IconCircleCheckFilled,
  IconCircleDashed,
  IconCircleX,
  IconClockPause,
  IconMessageQuestion,
  IconPlayerPlayFilled,
} from '@tabler/icons-react';
import type { StepSummary } from '../../api/task';

type StepLike = Pick<
  StepSummary,
  'state' | 'ready' | 'owner' | 'claimed_by' | 'claimed_at' | 'wait'
>;

// The mark at the start of a step's row: its state at a glance, in colour
// only where it is somebody's turn.
export function StateIcon({ step }: { step: StepLike }) {
  const size = 20;
  switch (step.state) {
    case 'done':
      return (
        <IconCircleCheckFilled
          size={size}
          className="text-ok"
          aria-label="Done"
        />
      );
    case 'dropped':
      return (
        <IconCircleX size={size} className="text-ink-3" aria-label="Dropped" />
      );
    case 'running':
      return (
        <span
          aria-label="Running"
          className="flex size-5 items-center justify-center rounded-full bg-ok-soft text-ok"
        >
          <IconPlayerPlayFilled size={11} />
        </span>
      );
    case 'waiting':
      return step.wait?.flavor === 'ask' ? (
        <IconMessageQuestion
          size={size}
          className="text-primary"
          aria-label="Asked"
        />
      ) : (
        <IconClockPause
          size={size}
          className="text-ink-2"
          aria-label="Waiting"
        />
      );
    default:
      return step.ready ? (
        <IconCircle
          size={size}
          stroke={2.25}
          className="text-primary"
          aria-label="Ready"
        />
      ) : (
        <IconCircleDashed
          size={size}
          className="text-ink-3"
          aria-label="Not ready"
        />
      );
  }
}
