// The task view's rules that need no React: how a plan folds, what a step
// shows and offers, and how @mentions are typed. Kept apart so they can be
// tested under node.

import { moment } from '../time.ts';
import type { StepKind } from './waits.ts';

export type StepState = 'open' | 'running' | 'waiting' | 'done' | 'dropped';

type SectionLike = {
  slug: string;
  title: string;
  steps: { state: StepState }[];
};

// The default section every task starts with; its header stays hidden
// while it is the task's only section and keeps its title.
export const DEFAULT_SECTION_TITLE = 'Steps';

export function finished(state: StepState): boolean {
  return state === 'done' || state === 'dropped';
}

// showSectionHeaders: a plan of one section under the default title reads
// as a plain list of steps, with no header to collapse.
export function showSectionHeaders(sections: SectionLike[]): boolean {
  return !(
    sections.length === 1 && sections[0].title === DEFAULT_SECTION_TITLE
  );
}

// progress counts a section's done steps against the steps that still
// count: dropped steps are neither done nor to do, and nor is the done
// rework of a round that is over, so three rounds of review do not read
// as progress. Rework still to do counts, wherever its round stands.
export function progress(
  steps: { state: StepState; round?: { over?: boolean } | null }[]
): {
  done: number;
  total: number;
} {
  const live = steps.filter(
    (s) => s.state !== 'dropped' && !(s.state === 'done' && s.round?.over)
  );
  return {
    done: live.filter((s) => s.state === 'done').length,
    total: live.length,
  };
}

// openSections names the sections that start unfolded: those under way
// (a step finished or started while others are left) and the first one
// with anything left to do, so the next section opens once the one before
// it is finished and a new task opens its first. Finished sections are
// history and ones not yet reached wait their turn; both start folded, as
// does an empty section.
export function openSections(sections: SectionLike[]): Set<string> {
  const open = new Set<string>();
  const next = sections.find((s) => s.steps.some((st) => !finished(st.state)));
  if (next) open.add(next.slug);
  for (const s of sections) {
    const left = s.steps.some((st) => !finished(st.state));
    const moved = s.steps.some((st) => st.state !== 'open');
    if (left && moved) open.add(s.slug);
  }
  return open;
}

// Mentions follow the server's rule: an @ at the start or after a character
// that cannot be in a word or an address, so victor@example.com mentions
// nobody; a handle is letters and digits in hyphen-joined runs.
const MENTION =
  /(?:^|[^\p{L}\p{N}_.@-])@([a-zA-Z][a-zA-Z0-9]*(?:-[a-zA-Z0-9]+)*)/gu;

// mentions lists the handles a text mentions, lowercased, each once.
export function mentions(text: string): string[] {
  const out: string[] = [];
  for (const m of text.matchAll(MENTION)) {
    const h = m[1].toLowerCase();
    if (!out.includes(h)) out.push(h);
  }
  return out;
}

// mentionQuery is the @mention being typed at the caret, if any: where its
// @ is and the handle typed so far (possibly empty).
export function mentionQuery(
  text: string,
  caret: number
): { start: number; query: string } | undefined {
  const before = text.slice(0, caret);
  const m = /(^|[^\p{L}\p{N}_.@-])@([a-zA-Z0-9-]*)$/u.exec(before);
  if (!m) return undefined;
  return { start: caret - m[2].length - 1, query: m[2] };
}

// completeMention puts the chosen handle in place of the @mention being
// typed, followed by a space, and says where the caret goes.
export function completeMention(
  text: string,
  start: number,
  caret: number,
  handle: string
): { text: string; caret: number } {
  const ins = `@${handle} `;
  const rest = text.slice(caret).replace(/^[a-zA-Z0-9-]*/, '');
  return {
    text: text.slice(0, start) + ins + rest.replace(/^ /, ''),
    caret: start + ins.length,
  };
}

type MemberLike = { handle: string; display_name: string };

// matchMembers is who a partly typed handle may mean: handles that start
// with it first, then names containing it.
export function matchMembers<M extends MemberLike>(
  members: M[],
  query: string,
  limit = 6
): M[] {
  const q = query.toLowerCase();
  const starts = members.filter((m) => m.handle.startsWith(q));
  const names = members.filter(
    (m) =>
      !starts.includes(m) &&
      (m.handle.includes(q) || m.display_name.toLowerCase().includes(q))
  );
  return [...starts, ...names].slice(0, limit);
}

type StepLike = {
  kind?: StepKind;
  state: StepState;
  ready?: boolean;
  task_state?: string;
  claimed_by?: string;
  started_at?: string;
  wait?: { flavor: 'ask' | 'wait' } | null;
  after?: { kind?: StepKind; state: StepState }[];
  held?: boolean;
  round?: { number: number } | null;
};

// holders are the steps a step comes after that are not done or dropped:
// what keeps an open step from being ready on an active task.
export function holders<A extends { state: StepState }>(step: {
  after?: A[];
}): A[] {
  return (step.after ?? []).filter((a) => !finished(a.state));
}

// heldByTimers says whether running timers are all that keep an open step
// from being ready: ending them now (Do it now) starts it earlier than the
// plan said, and is all it takes.
export function heldByTimers(step: StepLike): boolean {
  if (step.state !== 'open' || step.task_state !== 'active') return false;
  const hs = holders(step);
  return (
    hs.length > 0 &&
    hs.every((a) => a.kind === 'timer' && a.state === 'waiting')
  );
}

export type Action =
  | 'answer'
  | 'claim'
  | 'startnow' // end the timers holding it, and claim it
  | 'release'
  | 'complete'
  | 'wait' // work: add a wait step in front of it
  | 'notyet' // a wait step: it has not happened yet
  | 'resume'
  | 'pushback' // its turn ended in no
  | 'front' // a held gate: add a step in front of it
  | 'instead' // a held gate: drop it, the steps after it going on by others
  | 'drop'
  | 'reopen';

// canPushBack says whether a step's turn has come, so that it can end in
// no: a wait step whose look has come or that is waiting (not on an ask),
// or a work step that is ready or running. A timer never says no, and a
// step in a round cannot be pushed back itself: rounds do not nest.
export function canPushBack(step: StepLike): boolean {
  if (step.round || step.held || step.kind === 'timer') return false;
  if (step.kind === 'wait') {
    return (
      (step.state === 'open' && !!step.started_at) ||
      (step.state === 'waiting' && step.wait?.flavor !== 'ask')
    );
  }
  return (
    (step.state === 'open' && step.ready === true) || step.state === 'running'
  );
}

// actions are what a human can do to a step in its state. A human may
// answer any ask, release anyone's claim and complete or drop a step
// another member holds; the server has the last word either way. An open
// step is started or completed only once it is ready; one that only
// running timers hold can be started now, ending them. Waits and timers
// are never claimed: a wait step is completed when it happened, even before
// its turn, and told "not yet" once its turn has come, and a running timer can only be ended
// early (its due moves in the editor). Whatever can end a turn in yes can
// end it in no as well (see canPushBack).
export function actions(step: StepLike): Action[] {
  const can = baseActions(step);
  if (!canPushBack(step)) return can;
  // Push back stands beside what ends the turn in yes.
  const at = can.indexOf(can.includes('notyet') ? 'notyet' : 'complete');
  return [...can.slice(0, at + 1), 'pushback', ...can.slice(at + 1)];
}

function baseActions(step: StepLike): Action[] {
  // A held gate waits for someone to say what follows its no: new work in
  // front of it, or another way. A wait gate can still turn out to have
  // happened after all.
  if (step.held && step.state === 'open') {
    return step.kind === 'wait'
      ? ['complete', 'front', 'instead']
      : ['front', 'instead'];
  }
  if (step.kind === 'timer' && !finished(step.state)) {
    return step.state === 'waiting' ? ['complete', 'drop'] : ['drop'];
  }
  if (step.kind === 'wait') {
    if (step.state === 'open') {
      return step.started_at
        ? ['complete', 'notyet', 'drop']
        : ['complete', 'drop'];
    }
    if (step.state === 'waiting' && step.wait?.flavor !== 'ask') {
      return ['complete', 'notyet', 'resume', 'drop'];
    }
  }
  switch (step.state) {
    case 'open':
      if (step.ready === false) {
        return heldByTimers(step)
          ? ['startnow', 'wait', 'drop']
          : ['wait', 'drop'];
      }
      return ['complete', 'claim', 'wait', 'drop'];
    case 'running':
      return ['complete', 'release', 'wait', 'drop'];
    case 'waiting':
      return step.wait?.flavor === 'ask'
        ? ['answer', 'complete', 'resume', 'drop']
        : ['complete', 'resume', 'drop'];
    case 'done':
      return ['reopen'];
    case 'dropped':
      return ['reopen'];
  }
}

// roundOf is the round a step's row names: the one a rework step is in,
// or a gate's current one while its turn is yet to come again. A held gate
// has no round under way, and a finished one has ended its loop.
export function roundOf(step: {
  state: StepState;
  held?: boolean;
  round?: { number: number } | null;
  pushbacks?: { number: number }[] | null;
}): number | undefined {
  if (step.round) return step.round.number;
  const last = step.pushbacks?.at(-1);
  if (!last || step.held || finished(step.state)) return undefined;
  return last.number + 1;
}

// canPause says whether a comment on a step may also pause it as an ask:
// the step must be open or running, and the comment must mention a member.
export function canPause(
  state: StepState | undefined,
  body: string,
  handles: string[]
): boolean {
  if (state !== 'open' && state !== 'running') return false;
  return mentions(body).some((h) => handles.includes(h));
}

// ownerText names whom a step is for (or an ask is to), as a person reads
// it.
export function ownerText(owner: string | undefined, me?: string): string {
  if (!owner) return 'unassigned';
  if (owner === me) return 'you';
  if (owner === 'human') return 'any human';
  if (owner === 'agent') return 'any agent';
  return owner;
}

// doer is who a step's work is with: who finished it, who holds it, or
// else who it is for (a handle, a pool, or "" for nobody).
export function doer(step: {
  state: StepState;
  owner?: string;
  claimed_by?: string;
  finished_by?: string;
}): string {
  if (step.state === 'done' || step.state === 'dropped') {
    return step.finished_by ?? '';
  }
  if (step.state === 'running') return step.claimed_by ?? '';
  return step.owner ?? '';
}

export type Kind = 'human' | 'agent';

// kindOf says whether a handle or pool names a person or an agent. Nobody,
// and a handle no longer on the board, count as people.
export function kindOf(who: string, member?: { kind?: string }): Kind {
  return who === 'agent' || member?.kind === 'agent' ? 'agent' : 'human';
}

// yourTurn: the step waits on the member, or they are doing it.
export function yourTurn(
  step: {
    state: StepState;
    ready: boolean;
    owner?: string;
    claimed_by?: string;
    wait?: { flavor: string; to?: string[] | null };
  },
  me: string | undefined
): boolean {
  switch (step.state) {
    case 'running':
      return step.claimed_by === me;
    case 'waiting': {
      const to = step.wait?.flavor === 'ask' ? (step.wait.to ?? []) : [];
      return to.includes(me ?? '') || to.includes('human');
    }
    case 'open':
      return step.ready && (step.owner === me || step.owner === 'human');
    default:
      return false;
  }
}

type StatusLike = {
  kind?: StepKind;
  started_at?: string;
  due?: string;
  state: StepState;
  ready: boolean;
  owner?: string;
  claimed_by?: string;
  claimed_at?: string;
  wait?: {
    flavor: 'ask' | 'wait';
    to?: string[] | null;
    waiting_on?: string;
    until?: string;
  } | null;
};

// status says where a step stands in a few words, and how loudly: whose
// turn it is, who holds it, what it waits on.
export function status(
  step: StatusLike,
  me: string | undefined,
  now: Date,
  tz: string
): { text: string; tone: 'primary' | 'ok' | 'neutral' } {
  const w = step.wait;
  if (
    (step.kind === 'wait' || step.kind === 'timer') &&
    !finished(step.state) &&
    w?.flavor !== 'ask'
  ) {
    return watchStatus(step, me, now, tz);
  }
  switch (step.state) {
    case 'done':
      return { text: 'Done', tone: 'ok' };
    case 'dropped':
      return { text: 'Dropped', tone: 'neutral' };
    case 'running': {
      const who = step.claimed_by === me ? 'You are' : `${step.claimed_by} is`;
      const since = step.claimed_at
        ? ` · since ${moment(new Date(step.claimed_at), now, tz)}`
        : '';
      return {
        text: `${who} on it${since}`,
        tone: step.claimed_by === me ? 'primary' : 'ok',
      };
    }
    case 'waiting':
      if (w?.flavor === 'ask') {
        const to = (w.to ?? []).map((t) => ownerText(t, me));
        const mine =
          (w.to ?? []).includes(me ?? '') || (w.to ?? []).includes('human');
        return {
          text: `Asked ${to.join(', ')}`,
          tone: mine ? 'primary' : 'neutral',
        };
      }
      return {
        text:
          (w?.waiting_on ? `Waiting on ${w.waiting_on}` : 'Waiting') +
          (w?.until ? ` · until ${moment(new Date(w.until), now, tz)}` : ''),
        tone: 'neutral',
      };
    default: {
      const owner = ownerText(step.owner, me);
      if (!step.ready) return { text: `Not ready · ${owner}`, tone: 'neutral' };
      const mine = step.owner === me || step.owner === 'human';
      return { text: `Ready · ${owner}`, tone: mine ? 'primary' : 'neutral' };
    }
  }
}

// watchStatus is status for a wait step or a timer that is neither finished
// nor paused on an ask.
function watchStatus(
  step: StatusLike,
  me: string | undefined,
  now: Date,
  tz: string
): { text: string; tone: 'primary' | 'ok' | 'neutral' } {
  const owner = ownerText(step.owner, me);
  const until = step.wait?.until ?? step.due;
  if (step.kind === 'timer') {
    return {
      text: step.started_at
        ? `Timer${until ? ` · until ${moment(new Date(until), now, tz)}` : ''}`
        : 'Timer · starts after the steps before it',
      tone: 'neutral',
    };
  }
  if (!step.started_at) {
    return { text: `Not started · ${owner} will look`, tone: 'neutral' };
  }
  if (step.state === 'waiting') {
    return {
      text: `Waiting${until ? ` · next look ${moment(new Date(until), now, tz)}` : ''}`,
      tone: 'neutral',
    };
  }
  const mine = step.owner === me || step.owner === 'human';
  return mine
    ? { text: 'Your look: did it happen?', tone: 'primary' }
    : { text: `Look · ${owner}`, tone: 'neutral' };
}

type AfterLike = { path: string; after: string[] };

// laterSteps are the steps that come after this one, directly or through
// others. Naming one of them in this step's after list would make a cycle,
// so the after picker leaves them out.
export function laterSteps(steps: AfterLike[], path: string): Set<string> {
  const later = new Set<string>();
  let grew = true;
  while (grew) {
    grew = false;
    for (const s of steps) {
      if (later.has(s.path) || s.path === path) continue;
      if (s.after.some((a) => a === path || later.has(a))) {
        later.add(s.path);
        grew = true;
      }
    }
  }
  return later;
}

// The media types a file is shown in place for, as the server serves them
// inline: raster images and PDF. SVG can run script, so it downloads like
// everything else.
const INLINE_IMAGES = [
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
  'image/avif',
  'image/bmp',
  'image/heic',
  'image/heif',
];

function baseType(mediaType: string | undefined): string {
  return (mediaType ?? '').split(';')[0].trim().toLowerCase();
}

// fileView says how a file is opened: an image shown in the page, a PDF in
// the browser's own viewer, anything else downloaded.
export function fileView(
  mediaType: string | undefined
): 'image' | 'pdf' | 'download' {
  const t = baseType(mediaType);
  if (INLINE_IMAGES.includes(t)) return 'image';
  if (t === 'application/pdf') return 'pdf';
  return 'download';
}

// whoseTurn is who a task's plan is with now: who holds a running step,
// whom a question waits on, and whom a ready step is for ("" when it is
// for nobody). Wait steps and timers are left out: until their look comes
// they wait on the world, not on anyone. Each comes once, with how many
// steps; the member first, then the most steps.
export function whoseTurn(
  steps: {
    kind?: string;
    state: StepState;
    ready: boolean;
    owner?: string;
    claimed_by?: string;
    wait?: { flavor: string; to?: string[] | null };
  }[],
  me: string | undefined
): { who: string; steps: number }[] {
  const count = new Map<string, number>();
  const add = (who: string) => count.set(who, (count.get(who) ?? 0) + 1);
  for (const s of steps) {
    if (s.kind && s.kind !== 'work') continue;
    if (s.state === 'running') add(s.claimed_by ?? '');
    else if (s.state === 'waiting' && s.wait?.flavor === 'ask') {
      for (const t of s.wait.to ?? []) add(t);
    } else if (s.state === 'open' && s.ready) add(s.owner ?? '');
  }
  return [...count]
    .map(([who, steps]) => ({ who, steps }))
    .sort(
      (a, b) => Number(b.who === me) - Number(a.who === me) || b.steps - a.steps
    );
}

type TurnLike = {
  needs?: { who: string; count: number }[] | null;
  running?: { member: string }[] | null;
  waiting?: { waiting_on?: string; until?: string }[] | null;
  unattended: boolean;
};

// TaskTurn is what a task's line in a board says about whose turn it is:
// the member's own turn first (they are on it, or it needs them), else who
// it is with, else what it waits on; and whether nothing moves, so it is
// back with its driver.
export type TaskTurn = {
  mine?: 'running' | 'turn';
  with: string[]; // handles and pools, those working on it first
  waiting: number;
  unattended?: string; // the driver, when the task is unattended
};

export function taskTurn(
  turn: TurnLike,
  driver: string,
  me: string | undefined
): TaskTurn {
  const running = (turn.running ?? []).map((r) => r.member);
  const needs = (turn.needs ?? []).map((n) => n.who);
  const waiting = (turn.waiting ?? []).length;
  if (me && running.includes(me)) return { mine: 'running', with: [], waiting };
  if (
    (me && needs.includes(me)) ||
    needs.includes('human') ||
    (turn.unattended && driver === me)
  ) {
    return { mine: 'turn', with: [], waiting };
  }
  const withWho = [...new Set([...running, ...needs])].filter(
    (w) => w !== me && w !== 'unassigned'
  );
  return {
    with: withWho,
    waiting,
    unattended: turn.unattended && withWho.length === 0 ? driver : undefined,
  };
}

// turnHint spells a task's turn out in full, for the pointer: what the
// line's few words leave out.
export function turnHint(
  turn: TurnLike & { why?: string },
  driver: string,
  me: string | undefined
): string {
  const parts: string[] = [];
  for (const r of turn.running ?? []) {
    parts.push(`${r.member === me ? 'You are' : `${r.member} is`} working`);
  }
  for (const n of turn.needs ?? []) {
    parts.push(
      n.who === 'unassigned'
        ? `${n.count} ready, unassigned`
        : `Needs ${ownerText(n.who, me)} (${n.count})`
    );
  }
  for (const w of turn.waiting ?? []) {
    parts.push(w.waiting_on ? `Waiting on ${w.waiting_on}` : 'Waiting');
  }
  if (turn.unattended) {
    parts.push(
      `Unattended: back with ${ownerText(driver, me)}${turn.why ? ` (${turn.why})` : ''}`
    );
  }
  return parts.join(' · ');
}

// A round of a gate's that folds: the gate, the rounds, how many steps and
// turn lines fold with them, and when the first began and the last ended.
export type RoundFold = {
  gate: string;
  rounds: number[];
  steps: number;
  turns: number;
  from?: string;
  to?: string;
};

type FoldStep = {
  path: string;
  state: StepState;
  finished_at?: string;
  round?: { gate: string; number: number; over?: boolean } | null;
  pushbacks?: { number: number; pushed_back_at: string }[] | null;
};

// roundFolds finds, by gate, the rounds the plan folds: a round folds once
// it is over and none of its steps is left to do, so the current round
// always shows. Turn n ends round n and folds with it, except the turn that
// ended round 1: the plan as it was is never folded, nor is its no. Round
// n began at the gate's (n-1)th no and ended at its nth, or when it was
// done.
export function roundFolds(
  steps: FoldStep[],
  turns: { gate: string; number: number }[]
): Map<string, RoundFold> {
  const open = new Set<string>();
  const key = (gate: string, n: number) => `${gate}#${n}`;
  for (const s of steps) {
    if (s.round && (!s.round.over || !finished(s.state))) {
      open.add(key(s.round.gate, s.round.number));
    }
  }
  const folds = new Map<string, RoundFold>();
  for (const s of steps) {
    const r = s.round;
    if (!r || open.has(key(r.gate, r.number))) continue;
    const f = folds.get(r.gate) ?? {
      gate: r.gate,
      rounds: [],
      steps: 0,
      turns: 0,
    };
    if (!f.rounds.includes(r.number)) f.rounds.push(r.number);
    f.steps++;
    folds.set(r.gate, f);
  }
  for (const t of turns) {
    const f = folds.get(t.gate);
    if (f && t.number >= 2 && f.rounds.includes(t.number)) f.turns++;
  }
  for (const f of folds.values()) {
    f.rounds.sort((a, b) => a - b);
    const gate = steps.find((s) => s.path === f.gate);
    const nos = gate?.pushbacks ?? [];
    const first = f.rounds[0];
    const last = f.rounds[f.rounds.length - 1];
    f.from = nos.find((p) => p.number === first - 1)?.pushed_back_at;
    f.to =
      nos.find((p) => p.number === last)?.pushed_back_at ?? gate?.finished_at;
  }
  return folds;
}

// folds says whether a step or a gate's turn line folds: a step in a round
// that folds, or turn n of a gate whose round n folds (never turn 1).
export function folds(
  f: Map<string, RoundFold>,
  gate: string,
  round: number
): boolean {
  return round >= 2 && !!f.get(gate)?.rounds.includes(round);
}
