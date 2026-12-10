// A board's colour, as a hue: from its slug, picked from a short list of
// muted hues, so the same board is the same colour everywhere (its mark,
// the wash behind its tasks, the card under a task's summary). Iris is not
// among them: it is kept for what is the member's own turn, and a summary
// in it would read as a question for them.
const hues = [120, 205, 45, 158, 330, 85, 250, 15];

export function boardHue(slug: string): number {
  let h = 0;
  for (const c of slug) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return hues[h % hues.length];
}
