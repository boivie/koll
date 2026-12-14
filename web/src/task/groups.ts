// Groups of steps in the plan: where a group stands, in the words koll show
// uses, and a section's steps cut into the runs a group heads. Kept apart
// from React so it can be tested under node.

import { finished, type StepState } from './logic.ts';

export type GroupState = 'not_reached' | 'under_way' | 'done' | 'dropped';

type GroupLike = {
  slug: string;
  state: GroupState;
  progress: { done: number; total: number };
  rounds?: number;
};

type StepLike = {
  group?: string;
  state: StepState;
  round?: { over?: boolean } | null;
};

const STATE_WORDS: Record<GroupState, string> = {
  not_reached: 'Not reached',
  under_way: 'Under way',
  done: 'Done',
  dropped: 'Dropped',
};

// groupWords say where a group stands, as koll show does: "Under way, 2 of
// 3 · round 2" while it is worked on, then "Done · 3 steps · 2 rounds" or
// "Not reached · 3 steps". The count leaves out the rework of rounds that
// are over, which fold away.
export function groupWords(g: GroupLike, steps: StepLike[]): string {
  if (g.state === 'under_way') {
    const out = `Under way, ${g.progress.done} of ${g.progress.total}`;
    return g.rounds ? `${out} · round ${g.rounds}` : out;
  }
  const n = steps.filter((s) => s.group === g.slug && !s.round?.over).length;
  const out = `${STATE_WORDS[g.state]} · ${n} step${n === 1 ? '' : 's'}`;
  return g.rounds ? `${out} · ${g.rounds} rounds` : out;
}

// A run of a section's steps: those of one group, which stand together, or
// steps in none between them.
export type Run<S> = { group?: string; steps: S[] };

// runs cuts a section's steps, in plan order, into runs: a group's steps
// are one run, and each step in no group is a run of its own.
export function runs<S extends { group?: string }>(steps: S[]): Run<S>[] {
  const out: Run<S>[] = [];
  for (const s of steps) {
    const last = out[out.length - 1];
    if (s.group && last?.group === s.group) last.steps.push(s);
    else out.push({ group: s.group || undefined, steps: [s] });
  }
  return out;
}

// splitFinished is a plain list's steps cut into what is left and what is
// finished, as the list shows them. A group goes whole to one side, so its
// heading stands once over all its steps: finished when every step is.
export function splitFinished<S extends StepLike>(
  steps: S[]
): { live: S[]; done: S[] } {
  const live: S[] = [];
  const done: S[] = [];
  for (const r of runs(steps)) {
    const over = r.steps.every((s) => finished(s.state));
    (over ? done : live).push(...r.steps);
  }
  return { live, done };
}
