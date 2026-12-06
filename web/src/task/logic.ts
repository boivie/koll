// The task view's rules that need no React: how a plan folds, what a step
// shows and offers, and how @mentions are typed. Kept apart so they can be
// tested under node.

import { moment } from '../time.ts';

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
// count: dropped steps are neither done nor to do.
export function progress(steps: { state: StepState }[]): {
  done: number;
  total: number;
} {
  const live = steps.filter((s) => s.state !== 'dropped');
  return {
    done: live.filter((s) => s.state === 'done').length,
    total: live.length,
  };
}

// startsCollapsed: a section whose steps are all done or dropped is history
// and starts folded; an empty one has nothing to hide.
export function startsCollapsed(section: SectionLike): boolean {
  return (
    section.steps.length > 0 && section.steps.every((s) => finished(s.state))
  );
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
  state: StepState;
  claimed_by?: string;
  wait?: { flavor: 'ask' | 'wait' } | null;
};

export type Action =
  | 'answer'
  | 'claim'
  | 'release'
  | 'complete'
  | 'wait'
  | 'resume'
  | 'drop'
  | 'reopen';

// actions are what a human can do to a step in its state. A human may
// answer any ask, release anyone's claim and complete or drop a step
// another member holds; the server has the last word either way.
export function actions(step: StepLike): Action[] {
  switch (step.state) {
    case 'open':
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

type StatusLike = {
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
