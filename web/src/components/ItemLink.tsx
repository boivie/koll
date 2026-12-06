import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { IconChevronRight } from '@tabler/icons-react';
import { splitPath } from '../api/client';

// A row that opens a task, or one of its steps, at its slug path. An overdue
// row carries a red edge, so it stands out in a list scanned at a glance.
export function ItemLink({
  path,
  overdue,
  children,
}: {
  path: string;
  overdue?: boolean;
  children: ReactNode;
}) {
  const { board, task, step } = splitPath(path);
  const cls = `relative flex items-center gap-3 px-4 py-3.5 transition-colors hover:bg-sunken/60 active:bg-sunken ${overdue ? 'before:absolute before:inset-y-0 before:left-0 before:w-1 before:bg-err' : ''}`;
  const body = (
    <>
      <div className="min-w-0 flex-1">{children}</div>
      <IconChevronRight size={18} className="shrink-0 text-ink-3" aria-hidden />
    </>
  );
  return step ? (
    <Link
      to="/$board/$task/$step"
      params={{ board, task, step }}
      className={cls}
    >
      {body}
    </Link>
  ) : (
    <Link to="/$board/$task" params={{ board, task }} className={cls}>
      {body}
    </Link>
  );
}
