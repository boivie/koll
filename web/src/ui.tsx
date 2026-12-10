import {
  useContext,
  useEffect,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type CSSProperties,
  type ReactNode,
} from 'react';
import { IconAlertTriangle, IconCheck, IconCopy } from '@tabler/icons-react';
import { errText } from './api/client';
import { useTimeZone } from './api/me';
import { useNow } from './now';
import { copyText } from './clipboard';
import { dueText } from './time';
import { InRail } from './rail';

// A page: its title with a mark before it (a board's) and a count after,
// a line under it, and what sits on the title's right (such as who is on
// a board). Above it, what goes behind or over the title (a board's wash).
// Its parts sit on the canvas, parted by room.
export function Page({
  title,
  mark,
  count,
  sub,
  right,
  above,
  children,
}: {
  title: string;
  mark?: ReactNode;
  count?: number;
  sub?: ReactNode;
  right?: ReactNode;
  above?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="mx-auto w-full max-w-2xl px-4 pt-5 pb-28 sm:px-6 md:pb-16 lg:pt-8">
      {above}
      <header className="mb-8 flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h1 className="flex items-baseline gap-2.5 text-[28px] leading-[1.15] font-semibold tracking-[-0.025em] text-ink">
            {mark && <span className="self-center">{mark}</span>}
            <span className="min-w-0 truncate">{title}</span>
            {count !== undefined && count > 0 && (
              <span className="text-xl font-medium tracking-normal text-ink-3 tabular-nums">
                {count}
              </span>
            )}
          </h1>
          {sub && <p className="mt-1.5 text-[15px] text-ink-3">{sub}</p>}
        </div>
        {right && <div className="mt-1 shrink-0">{right}</div>}
      </header>
      <div className="space-y-10">{children}</div>
    </div>
  );
}

// A count beside a heading, in the quieter ink.
export function Count({ n }: { n: number }) {
  return (
    <span className="text-[13px] font-normal tracking-normal text-ink-3 tabular-nums">
      {n}
    </span>
  );
}

// A group of lines under a title, on the canvas with no card around it.
// Lines are not ruled: each lights up under the pointer, as the plan's
// steps do, and is pulled out by its padding so its text lines up with
// the title.
export function Group({
  title,
  count,
  children,
}: {
  title: ReactNode;
  count?: number;
  children: ReactNode;
}) {
  return (
    <Part title={title} count={count}>
      <Lines>{children}</Lines>
    </Part>
  );
}

// Lines of a list, on the canvas: pulled out by a line's padding, so their
// text lines up with what is above them.
export function Lines({ children }: { children: ReactNode }) {
  return <ul className="-mx-2.5 space-y-px">{children}</ul>;
}

// The look of a line in a list, as the plan draws a step: rounded ends that
// light up under the pointer and no rule between one line and the next.
export const lineCls =
  'flex w-full items-start gap-2.5 rounded-xl px-2.5 py-2 text-left outline-none transition-colors hover:bg-sunken focus-visible:ring-2 focus-visible:ring-primary/40';

// What a line holds: its mark, its title with whatever goes under it, and
// a little on the right. The mark and the right side sit on the title's
// line, however many lines follow it.
export function Line({
  mark,
  title,
  quiet,
  meta,
  children,
}: {
  mark: ReactNode;
  title: ReactNode;
  quiet?: boolean; // history, such as a finished task: less ink
  meta?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <>
      <span className="flex h-5 w-[18px] shrink-0 items-center justify-center">
        {mark}
      </span>
      <span className="min-w-0 flex-1">
        <span
          className={`block text-[15px] leading-5 ${quiet ? 'text-ink-3' : 'font-[450] text-ink'}`}
        >
          {title}
        </span>
        {children}
      </span>
      {meta && (
        <span className="flex h-5 max-w-[45%] shrink-0 items-center gap-2.5 text-[13px] text-ink-3 tabular-nums">
          {meta}
        </span>
      )}
    </>
  );
}

// The small print under a line's title: its parts parted by dots, on one
// line where there is room and wrapping where there is not (a phone), so no
// part loses its words to make room for another; one longer than a whole
// line is cut short. Each part carries its dot in its left padding, and the
// row is pulled left by that much inside a box that clips: a part that
// starts a line has its dot cut away.
export function LineSub({ children }: { children: ReactNode[] }) {
  const parts = children.filter(
    (c) => c !== null && c !== undefined && c !== false && c !== ''
  );
  if (parts.length === 0) return null;
  return (
    <span className="mt-0.5 block overflow-hidden text-[13px] leading-5 text-ink-3">
      <span className="-ml-3.5 flex flex-wrap">
        {parts.map((p, i) => (
          <span
            key={i}
            className="relative max-w-full truncate pl-3.5 before:absolute before:left-[0.32rem] before:content-['·']"
          >
            {p}
          </span>
        ))}
      </span>
    </span>
  );
}

export type Tone = 'neutral' | 'primary' | 'err' | 'warn' | 'ok';

const toneCls: Record<Tone, string> = {
  neutral: 'bg-sunken text-ink-2',
  primary: 'bg-primary-soft text-on-primary-soft',
  err: 'bg-err-soft text-on-err-soft',
  warn: 'bg-warn-soft text-on-warn-soft',
  ok: 'bg-ok-soft text-on-ok-soft',
};

// A small label: a state, a due date, whose turn.
export function Pill({
  tone = 'neutral',
  children,
}: {
  tone?: Tone;
  children: ReactNode;
}) {
  return (
    <span
      className={`inline-flex max-w-full items-center gap-1 truncate rounded-full px-2 py-0.5 text-xs leading-5 font-medium ${toneCls[tone]}`}
    >
      {children}
    </span>
  );
}

// When something is due, red once it is overdue.
export function Due({ due, overdue }: { due?: string; overdue?: boolean }) {
  const tz = useTimeZone();
  const now = useNow();
  if (!due) return null;
  return (
    <Pill tone={overdue ? 'err' : 'neutral'}>
      {dueText(new Date(due), !!overdue, now, tz)}
    </Pill>
  );
}

// When something is due, in a line's small print: red once it is overdue,
// and said in words, not drawn as a label.
export function DueNote({ due, overdue }: { due?: string; overdue?: boolean }) {
  const tz = useTimeZone();
  const now = useNow();
  if (!due) return null;
  const text = dueText(new Date(due), !!overdue, now, tz);
  return (
    <span className={overdue ? 'font-medium text-err' : ''}>
      {text[0].toUpperCase() + text.slice(1)}
    </span>
  );
}

// Nothing to show: said quietly on the page itself, with no card to hold
// an empty list.
export function Empty({
  icon,
  title,
  children,
}: {
  icon: ReactNode;
  title: string;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center px-6 pt-14 pb-16 text-center">
      <div className="mb-4 text-ink-3/70">{icon}</div>
      <p className="text-[15px] font-medium text-ink-2">{title}</p>
      {children && (
        <p className="mt-1.5 max-w-xs text-sm text-ink-3">{children}</p>
      )}
    </div>
  );
}

export function ErrorNote({ error }: { error: unknown }) {
  return (
    <div
      role="alert"
      className="flex items-start gap-2 rounded-2xl bg-err-soft px-4 py-3 text-sm text-on-err-soft"
    >
      <IconAlertTriangle size={18} className="mt-0.5 shrink-0" />
      <span>{errText(error)}</span>
    </div>
  );
}

// Grey lines where a list is about to be, shaped as its lines will be.
export function Loading({ rows = 3 }: { rows?: number }) {
  return (
    <div aria-busy aria-label="Loading" className="-mx-2.5">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-start gap-2.5 px-2.5 py-2.5">
          <div className="size-[18px] shrink-0 animate-pulse rounded-full bg-sunken" />
          <div className="flex-1 space-y-2 pt-0.5">
            <div
              className="h-3.5 animate-pulse rounded bg-sunken"
              style={{ width: `${[62, 48, 70, 55][i % 4]}%` }}
            />
            <div className="h-3 w-1/4 animate-pulse rounded bg-sunken/70" />
          </div>
        </div>
      ))}
    </div>
  );
}

// A heading over a part of a page, in sentence case, as a Part titles
// itself, for a part laid out by hand.
export function Heading({
  children,
  right,
}: {
  children: ReactNode;
  right?: ReactNode;
}) {
  return (
    <h2 className="mb-2.5 flex min-h-8 items-center gap-2 text-base font-semibold tracking-[-0.01em] text-ink">
      {children}
      {right && (
        <span className="ml-auto flex items-center tracking-normal">
          {right}
        </span>
      )}
    </h2>
  );
}

// The one action a part of the page offers, on the right of its heading:
// quiet until wanted, and where a person looks for it.
export const HeadingAction = PartAction;

// A part of a page that sits on the canvas itself, with no card around
// it: a title with an optional count, and the one action it offers on the
// right. Room, not rules, parts one from the next.
export function Part({
  title,
  count,
  action,
  className = '',
  children,
}: {
  title: ReactNode;
  count?: ReactNode;
  action?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  const rail = useContext(InRail);
  return (
    <section className={className}>
      <header
        className={`flex items-center gap-2 ${rail ? 'mb-1 min-h-7' : 'mb-2.5 min-h-8'}`}
      >
        <h2
          className={
            rail
              ? 'text-[13px] font-medium text-ink-3'
              : 'text-base font-semibold tracking-[-0.01em] text-ink'
          }
        >
          {title}
        </h2>
        {count !== undefined && (
          <span className="text-[13px] text-ink-3 tabular-nums">{count}</span>
        )}
        {action && <span className="ml-auto flex items-center">{action}</span>}
      </header>
      {children}
    </section>
  );
}

// The look of a Part's action: quiet ink, round-ended, a tone under the
// pointer. Pressed (a mode, such as editing the plan) it is the accent's
// container.
export const partActionCls =
  '-my-1 -mr-2 inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink aria-pressed:bg-primary-soft aria-pressed:text-on-primary-soft';

export function PartAction({
  pressed,
  className = '',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { pressed?: boolean }) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      className={`${partActionCls} ${className}`}
      {...props}
    />
  );
}

export type MenuItem =
  { label: string; icon?: ReactNode; onSelect: () => void } | 'divider';

// A button that opens a short list of actions, for what is used now and
// then: it keeps those controls off the page until someone asks for them.
// A tap outside, Escape or scrolling closes it. The list is placed against
// the window, not its card, so a card that clips its corners does not cut
// it off; it opens upwards when there is no room below.
export function Menu({
  label,
  items,
  children,
  className = '',
}: {
  label: string; // what the button does, for those who cannot see it
  items: MenuItem[];
  children: ReactNode; // the button's face
  className?: string;
}) {
  const [at, setAt] = useState<CSSProperties>();
  const open = at !== undefined;
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const setOpen = (o: boolean) => {
    const r = button.current?.getBoundingClientRect();
    if (!o || !r) return setAt(undefined);
    const right = window.innerWidth - r.right;
    const tall = (items.length + 1) * 42;
    setAt(
      // 72px: the tab bar a phone shows along the bottom.
      window.innerHeight - 72 - r.bottom < tall && r.top > tall
        ? { right, bottom: window.innerHeight - r.top + 4 }
        : { right, top: r.bottom + 4 }
    );
  };
  useEffect(() => {
    if (!open) return;
    const close = () => setAt(undefined);
    const outside = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) close();
    };
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      close();
      button.current?.focus();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', key);
    addEventListener('scroll', close, { capture: true, passive: true });
    addEventListener('resize', close);
    box.current
      ?.querySelector<HTMLElement>('[role=menuitem]')
      ?.focus({ preventScroll: true });
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', key);
      removeEventListener('scroll', close, { capture: true });
      removeEventListener('resize', close);
    };
  }, [open]);
  return (
    <div ref={box} className="relative inline-flex">
      <button
        ref={button}
        type="button"
        aria-label={label}
        title={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={className}
      >
        {children}
      </button>
      {open && (
        <div
          role="menu"
          aria-label={label}
          style={at}
          className="fixed z-30 w-56 overflow-hidden rounded-2xl bg-surface p-1 text-sm tracking-normal normal-case shadow-lift"
        >
          {items.map((it, i) =>
            it === 'divider' ? (
              <div key={i} className="mx-3 my-1 h-px bg-hairline" />
            ) : (
              <button
                key={i}
                type="button"
                role="menuitem"
                onClick={() => {
                  setOpen(false);
                  it.onSelect();
                }}
                className="flex w-full items-center gap-2.5 rounded-xl px-3 py-2.5 text-left font-medium text-ink-2 outline-none hover:bg-sunken hover:text-ink focus-visible:bg-sunken"
              >
                {it.icon && (
                  <span className="shrink-0 text-ink-3" aria-hidden>
                    {it.icon}
                  </span>
                )}
                {it.label}
              </button>
            )
          )}
        </div>
      )}
    </div>
  );
}

// A tonal container, a step down from the canvas, for a form that stays on
// the page (a setting). Its fields are white, so they read as fields on a
// toned ground. What is opened to be worked on is lifted instead (Raised).
export function Card({
  children,
  className = '',
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={`rounded-[24px] bg-sunken/70 [&_:is(input,textarea,select)]:bg-surface ${className}`}
    >
      {children}
    </div>
  );
}

// A white surface lifted off the canvas: what is being worked on now (a
// form opened, a task being written).
export function Raised({
  children,
  className = '',
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={`rounded-[24px] bg-surface shadow-lift ${className}`}>
      {children}
    </div>
  );
}

// Something quiet said where a list would be ("None yet."), with no card
// to hold it.
export function Quiet({ children }: { children: ReactNode }) {
  return <p className="text-sm text-ink-3">{children}</p>;
}

// A round-ended switch between a few kinds (human or agent, work or
// wait): the chosen one is a white pill on the toned track.
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  className = '',
}: {
  label: string;
  value: T;
  options: { value: T; label: ReactNode }[];
  onChange: (v: T) => void;
  className?: string;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className={`inline-flex rounded-full bg-sunken p-1 ${className}`}
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={`inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-sm font-medium transition-colors ${value === o.value ? 'bg-surface text-ink shadow-[0_1px_2px_oklch(0.3_0.05_285/0.12)]' : 'text-ink-3 hover:text-ink'}`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

// The look of a choice chip (a due date, a pick from a few): toned, and
// the accent's container once chosen (aria-pressed).
export const chipCls =
  'rounded-full px-3 py-1 text-xs font-medium transition-colors bg-sunken text-ink-2 hover:bg-sunken-2 hover:text-ink aria-pressed:bg-primary-soft aria-pressed:text-on-primary-soft';

// Rows of a settings or admin list, on the canvas, parted by room and
// pulled out by a row's padding.
export const rowsCls = '-mx-3 space-y-px';

export type ButtonTone = 'primary' | 'neutral' | 'danger' | 'ghost';

const buttonCls: Record<ButtonTone, string> = {
  primary: 'bg-primary text-white hover:bg-primary/92 active:bg-primary/85',
  neutral: 'bg-sunken text-ink hover:bg-sunken-2 active:bg-hairline',
  danger: 'bg-err-soft text-on-err-soft hover:brightness-97 active:opacity-90',
  ghost: 'text-ink-2 hover:bg-sunken hover:text-ink active:bg-sunken-2',
};

// A button big enough for a thumb, round-ended; tall (h-11) for the action
// that matters most on a screen, h-9 otherwise.
export function Button({
  tone = 'neutral',
  big,
  className = '',
  type = 'button',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  tone?: ButtonTone;
  big?: boolean;
}) {
  return (
    <button
      type={type}
      className={`inline-flex items-center justify-center gap-1.5 rounded-full text-sm font-medium transition-colors disabled:pointer-events-none disabled:opacity-45 ${big ? 'h-11 px-5 text-[15px]' : 'h-9 px-4'} ${buttonCls[tone]} ${className}`}
      {...props}
    />
  );
}

// The look of a text input or textarea: a filled field, toned rather than
// ruled, that turns white with an iris edge while it is written in. 16px
// text, so a phone does not zoom in on focus.
export const inputCls =
  'w-full rounded-2xl border border-transparent bg-sunken px-3.5 py-2.5 text-base text-ink outline-none transition-colors placeholder:text-ink-3 hover:bg-sunken-2 focus:border-primary/45 focus:bg-surface focus:ring-4 focus:ring-primary/10';

// A failed call's message under the control that made it.
export function ErrorLine({ error }: { error: unknown }) {
  if (error === undefined || error === null) return null;
  return (
    <p role="alert" className="mt-2 text-sm text-err">
      {errText(error)}
    </p>
  );
}

// A value to copy, in a read-only box with a Copy button: a sign-in link,
// a token or a secret. Tapping the box selects it all.
export function CopyField({ value, label }: { value: string; label: string }) {
  const [copied, setCopied] = useState(false);
  const [input, setInput] = useState<HTMLInputElement | null>(null);
  return (
    <div className="flex gap-2">
      <input
        ref={setInput}
        readOnly
        value={value}
        aria-label={label}
        onFocus={(e) => e.currentTarget.select()}
        className={`${inputCls} min-w-0 flex-1 font-mono text-sm`}
      />
      <Button
        tone="primary"
        onClick={() =>
          void copyText(value, input).then((ok) => {
            setCopied(ok);
            if (ok) setTimeout(() => setCopied(false), 2000);
          })
        }
        className="h-auto shrink-0"
      >
        {copied ? (
          <IconCheck size={16} aria-hidden />
        ) : (
          <IconCopy size={16} aria-hidden />
        )}
        {copied ? 'Copied' : 'Copy'}
      </Button>
    </div>
  );
}

// A secret the server shows only once: a token or a signing secret, with
// a warning that it cannot be shown again and a way to put it away.
export function ShownOnce({
  title,
  value,
  children,
  onDone,
}: {
  title: string;
  value: string;
  children?: ReactNode;
  onDone: () => void;
}) {
  return (
    <div className="rounded-2xl bg-warn-soft p-4 text-on-warn-soft">
      <p className="font-medium">{title}</p>
      <p className="mt-1 mb-3 text-sm">
        Copy it now: it is shown only this once and cannot be shown again.
        {children && <> {children}</>}
      </p>
      <CopyField value={value} label={title} />
      <div className="mt-3 text-right">
        <Button tone="ghost" onClick={onDone}>
          I have copied it
        </Button>
      </div>
    </div>
  );
}

// A row of a settings or admin list: what it is, a line under it, and
// controls on the right.
export function Row({
  title,
  sub,
  right,
  children,
}: {
  title: ReactNode;
  sub?: ReactNode;
  right?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li className="rounded-[18px] px-3 py-2.5 transition-colors hover:bg-sunken/60">
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium">{title}</div>
          {sub && <div className="mt-0.5 text-sm text-ink-3">{sub}</div>}
        </div>
        {right && <div className="flex shrink-0 gap-2">{right}</div>}
      </div>
      {children}
    </li>
  );
}

// A button for a change that is hard to take back (revoke, remove): the
// first tap asks, the second does it.
export function ConfirmButton({
  children,
  confirm,
  onConfirm,
  disabled,
}: {
  children: ReactNode;
  confirm: string;
  onConfirm: () => void;
  disabled?: boolean;
}) {
  const [asking, setAsking] = useState(false);
  return asking ? (
    <span className="flex gap-2">
      <Button
        tone="danger"
        disabled={disabled}
        onClick={() => {
          setAsking(false);
          onConfirm();
        }}
      >
        {confirm}
      </Button>
      <Button tone="ghost" onClick={() => setAsking(false)}>
        Cancel
      </Button>
    </span>
  ) : (
    <Button disabled={disabled} onClick={() => setAsking(true)}>
      {children}
    </Button>
  );
}
