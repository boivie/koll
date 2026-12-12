import type { Task } from '../../api/task';
import { readableTimes } from '../../time';

// attentionText is an Attention item's reason as the member reads it: its
// times in their zone, and an overdue item names the step it is about.
export function attentionText(
  a: Task['attention'][number],
  task: Task,
  now: Date,
  tz: string
): string {
  const text = readableTimes(a.reason_text || a.reason, now, tz);
  if (a.reason !== 'overdue' || !a.step) return text;
  const step = task.sections
    .flatMap((s) => s.steps)
    .find((s) => s.path === a.step);
  return step ? `${step.title}: ${text}` : text;
}
