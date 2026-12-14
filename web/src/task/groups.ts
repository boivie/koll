// Groups of steps in the plan: where a group stands, in the words koll show
// uses, how far its ring has come, which groups start unfolded, and a
// section's steps cut into the runs a group heads. Kept apart from React so
// it can be tested under node.

import {
  doer,
  finished,
  openSections,
  ownerText,
  yourTurn,
  type StepState,
} from './logic.ts';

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

// ringArc is how much of a group's ring is drawn while it is under way, out
// of 100: its share of steps done, never less than a tenth, so a group
// that has started never reads as one not reached.
export function ringArc(p: { done: number; total: number }): number {
  if (p.total === 0) return 10;
  return Math.min(100, Math.max(10, Math.round((100 * p.done) / p.total)));
}

// openGroups names the groups among a list's steps that start unfolded, by
// the rule sections follow (see openSections): those under way and the
// first with anything left to do. A group that holds the member's turn
// opens too, wherever it stands.
export function openGroups<S extends { group?: string; state: StepState }>(
  steps: S[],
  mine: (s: S) => boolean
): Set<string> {
  const groups = runs(steps)
    .filter((r) => r.group)
    .map((r) => ({ slug: r.group!, title: '', steps: r.steps }));
  const open = openSections(groups);
  for (const g of groups) if (g.steps.some(mine)) open.add(g.slug);
  return open;
}

type CurrentLike = {
  title: string;
  state: StepState;
  ready: boolean;
  held?: boolean;
  owner?: string;
  claimed_by?: string;
  finished_by?: string;
  wait?: { flavor: string; to?: string[] | null };
};

// turnWord is a current step's state in one word, for a group's row.
export function turnWord(s: CurrentLike, me: string | undefined): string {
  if (s.held) return 'came back no';
  if (yourTurn(s, me)) return 'your turn';
  switch (s.state) {
    case 'running':
      return 'running';
    case 'waiting':
      return s.wait?.flavor === 'ask' ? 'asked' : 'waiting';
    default:
      return s.ready ? 'ready' : 'not ready';
  }
}

// groupMeta is what a group's row says on its right. Under way, its current
// step: what it is, where it stands and whose it is, with the count ("PR
// merged: waiting · github · 2 of 3"); else how many steps it holds, as
// its ring already says whether it is done or not reached.
export function groupMeta(
  g: GroupLike & { current?: string[] | null },
  steps: (StepLike & CurrentLike & { path: string })[],
  me: string | undefined
): string {
  if (g.state !== 'under_way') {
    const n = steps.filter((s) => s.group === g.slug && !s.round?.over).length;
    const out = `${g.state === 'dropped' ? 'Dropped · ' : ''}${n} step${n === 1 ? '' : 's'}`;
    return g.rounds ? `${out} · ${g.rounds} rounds` : out;
  }
  const parts: string[] = [];
  const c = steps.find((s) => s.path === g.current?.[0]);
  if (c) {
    const word = turnWord(c, me);
    parts.push(`${c.title}: ${word}`);
    const who = c.held ? '' : doer(c);
    if (word !== 'your turn' && who) parts.push(ownerText(who, me));
  }
  parts.push(`${g.progress.done} of ${g.progress.total}`);
  if (g.rounds) parts.push(`round ${g.rounds}`);
  return parts.join(' · ');
}

// moveSpots are where the plan editor's up and down buttons put a section's
// step i, as the 1-based positions a move takes, or undefined where it
// cannot go. A group's steps sit together, so a step in one moves only
// within its run, and a step in none steps over a whole group's run at once
// (one place at a time would put it inside the group, which is refused).
export function moveSpots(
  steps: { group?: string }[],
  i: number
): { up?: number; down?: number } {
  const g = steps[i].group || undefined;
  const at = (j: number) => steps[j].group || undefined;
  if (g) {
    return {
      up: i > 0 && at(i - 1) === g ? i : undefined,
      down: i < steps.length - 1 && at(i + 1) === g ? i + 2 : undefined,
    };
  }
  const span = (from: number, dir: 1 | -1) => {
    const h = at(from);
    if (!h) return 1;
    let n = 0;
    for (let j = from; j >= 0 && j < steps.length && at(j) === h; j += dir) n++;
    return n;
  };
  return {
    up: i > 0 ? i + 1 - span(i - 1, -1) : undefined,
    down: i < steps.length - 1 ? i + 1 + span(i + 1, 1) : undefined,
  };
}
