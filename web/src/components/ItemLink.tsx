import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { splitPath } from '../api/client';
import { lineCls } from '../ui';

// A line that opens a task, or one of its steps, at its slug path. What it
// holds is laid out by Line.
export function ItemLink({
  path,
  children,
}: {
  path: string;
  children: ReactNode;
}) {
  const { board, task, step } = splitPath(path);
  return step ? (
    <Link
      to="/$board/$task/$step"
      params={{ board, task, step }}
      className={lineCls}
    >
      {children}
    </Link>
  ) : (
    <Link to="/$board/$task" params={{ board, task }} className={lineCls}>
      {children}
    </Link>
  );
}
