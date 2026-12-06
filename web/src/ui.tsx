import { useState, type ButtonHTMLAttributes, type ReactNode } from 'react';
import { IconAlertTriangle, IconCheck, IconCopy } from '@tabler/icons-react';
import { errText } from './api/client';
import { useTimeZone } from './api/me';
import { useNow } from './now';
import { dueText } from './time';

// A page: its title, an optional count beside it, and its content.
export function Page({
  title,
  count,
  sub,
  children,
}: {
  title: string;
  count?: number;
  sub?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="mx-auto w-full max-w-2xl px-4 pt-5 pb-28 md:pb-12">
      <header className="mb-5">
        <h1 className="flex items-baseline gap-2 text-2xl font-semibold tracking-tight">
          {title}
          {count !== undefined && count > 0 && (
            <span className="text-lg font-medium text-ink-3 tabular-nums">
              {count}
            </span>
          )}
        </h1>
        {sub && <p className="mt-1 text-sm text-ink-3">{sub}</p>}
      </header>
      {children}
    </div>
  );
}

// A group of rows under a small heading: one white card, rows parted by a
// hairline.
export function Group({
  title,
  count,
  children,
}: {
  title: string;
  count?: number;
  children: ReactNode;
}) {
  return (
    <section className="mb-6">
      <h2 className="mb-2 flex items-center gap-1.5 px-1 text-xs font-semibold tracking-wide text-ink-3 uppercase">
        {title}
        {count !== undefined && <span className="tabular-nums">· {count}</span>}
      </h2>
      <ul className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card">
        {children}
      </ul>
    </section>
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
    <div className="flex flex-col items-center rounded-2xl bg-surface px-6 py-12 text-center shadow-card">
      <div className="mb-3 text-ink-3">{icon}</div>
      <p className="font-medium">{title}</p>
      {children && (
        <p className="mt-1 max-w-xs text-sm text-ink-3">{children}</p>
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

// A few grey bars where a list is about to be.
export function Loading({ rows = 3 }: { rows?: number }) {
  return (
    <div
      aria-busy
      aria-label="Loading"
      className="divide-y divide-hairline overflow-hidden rounded-2xl bg-surface shadow-card"
    >
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="space-y-2 px-4 py-4">
          <div className="h-3 w-1/3 animate-pulse rounded bg-sunken" />
          <div className="h-4 w-2/3 animate-pulse rounded bg-sunken" />
        </div>
      ))}
    </div>
  );
}

// A small heading over a part of a page, as Group draws it.
export function Heading({
  children,
  right,
}: {
  children: ReactNode;
  right?: ReactNode;
}) {
  return (
    <h2 className="mb-2 flex items-center gap-1.5 px-1 text-xs font-semibold tracking-wide text-ink-3 uppercase">
      {children}
      {right && <span className="ml-auto normal-case">{right}</span>}
    </h2>
  );
}

// A white card.
export function Card({
  children,
  className = '',
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={`rounded-2xl bg-surface shadow-card ${className}`}>
      {children}
    </div>
  );
}

export type ButtonTone = 'primary' | 'neutral' | 'danger' | 'ghost';

const buttonCls: Record<ButtonTone, string> = {
  primary: 'bg-primary text-white active:opacity-90',
  neutral: 'bg-sunken text-ink-2 active:bg-hairline',
  danger: 'bg-err-soft text-on-err-soft active:opacity-90',
  ghost: 'text-ink-2 hover:bg-sunken active:bg-hairline',
};

// A button big enough for a thumb; tall (h-11) for the action that matters
// most on a screen, h-9 otherwise.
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
      className={`inline-flex items-center justify-center gap-1.5 rounded-xl px-3.5 text-sm font-medium transition-colors disabled:opacity-50 ${big ? 'h-11 text-[15px]' : 'h-9'} ${buttonCls[tone]} ${className}`}
      {...props}
    />
  );
}

// The look of a text input or textarea. 16px text, so a phone does not zoom
// in on focus.
export const inputCls =
  'w-full rounded-xl border border-hairline bg-surface px-3 py-2 text-base outline-none placeholder:text-ink-3 focus:border-primary focus:ring-2 focus:ring-primary/20';

// A failed call's message under the control that made it.
export function ErrorLine({ error }: { error: unknown }) {
  if (error === undefined || error === null) return null;
  return (
    <p role="alert" className="mt-2 text-sm text-err">
      {errText(error)}
    </p>
  );
}

// copyText puts text on the clipboard. The clipboard API needs a secure
// page (https or localhost); elsewhere the selected text is copied the old
// way.
async function copyText(text: string, input: HTMLInputElement | null) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    input?.select();
    return document.execCommand('copy');
  }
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
    <li className="px-4 py-3">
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
