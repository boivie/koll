import type { ReactNode } from 'react';
import { useHandle } from '../../api/me';
import { useBoardMembers } from '../../api/task';
import { inputCls } from '../../ui';

// Whom a step can be for: nobody, a board member, or the pool of any human
// or any agent. The member choosing comes first.
export function OwnerSelect({
  board,
  value,
  onChange,
  id,
  className = '',
}: {
  board: string;
  value: string;
  onChange: (v: string) => void;
  id?: string;
  className?: string;
}) {
  const me = useHandle();
  const members = useBoardMembers(board);
  const humans = members.filter((m) => m.kind === 'human' && m.handle !== me);
  const agents = members.filter((m) => m.kind === 'agent');
  // A step can name someone who has since left the board; keep them
  // choosable rather than silently showing another owner.
  const known =
    value === '' ||
    value === me ||
    value === 'human' ||
    value === 'agent' ||
    members.some((m) => m.handle === value);
  return (
    <select
      id={id}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={`${inputCls} ${className}`}
    >
      <option value="">Nobody yet</option>
      {me && <option value={me}>You ({me})</option>}
      {!known && <option value={value}>{value}</option>}
      {humans.length > 0 && (
        <optgroup label="People">
          {humans.map((m) => (
            <option key={m.handle} value={m.handle}>
              {m.display_name || m.handle} ({m.handle})
            </option>
          ))}
        </optgroup>
      )}
      {agents.length > 0 && (
        <optgroup label="Agents">
          {agents.map((m) => (
            <option key={m.handle} value={m.handle}>
              {m.display_name || m.handle} ({m.handle})
            </option>
          ))}
        </optgroup>
      )}
      <optgroup label="Anyone">
        <option value="human">Any human</option>
        <option value="agent">Any agent</option>
      </optgroup>
    </select>
  );
}

// Times the server reads in the member's own zone; the common ones are a
// tap away.
const dueChips = ['today 17:00', 'tomorrow 09:00', 'fri 09:00', '+1w'];

// A due time as text the server parses (2027-03-01, fri 09:00, +3d), with
// shortcuts; empty means none.
export function DueInput({
  value,
  onChange,
  id,
}: {
  value: string;
  onChange: (v: string) => void;
  id?: string;
}) {
  return (
    <div>
      <input
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder="fri 09:00, +3d or 2027-03-01"
        className={inputCls}
      />
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {dueChips.map((c) => (
          <button
            key={c}
            type="button"
            onClick={() => onChange(c)}
            className={`rounded-full px-2.5 py-1 text-xs font-medium transition-colors ${value === c ? 'bg-ink text-surface' : 'bg-surface text-ink-2 shadow-card hover:text-ink'}`}
          >
            {c}
          </button>
        ))}
        {value && (
          <button
            type="button"
            onClick={() => onChange('')}
            className="rounded-full px-2.5 py-1 text-xs font-medium text-ink-3 hover:bg-sunken"
          >
            No due
          </button>
        )}
      </div>
    </div>
  );
}

// A labelled control in a form.
export function FormRow({
  label,
  htmlFor,
  hint,
  children,
}: {
  label: string;
  htmlFor?: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <div>
      <label
        htmlFor={htmlFor}
        className="mb-1 block text-sm font-medium text-ink-2"
      >
        {label}
      </label>
      {children}
      {hint && <p className="mt-1 text-xs text-ink-3">{hint}</p>}
    </div>
  );
}
