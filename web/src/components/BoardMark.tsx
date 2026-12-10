import { boardHue } from '../boards';

// A board's mark: its first letter on a soft tile of the board's colour,
// so a board is known by colour before its name is read.

export function BoardMark({
  slug,
  name,
  size = 20,
}: {
  slug: string;
  name?: string;
  size?: number;
}) {
  const hue = boardHue(slug);
  const letter = [...(name || slug)][0]?.toUpperCase() ?? '?';
  return (
    <span
      aria-hidden
      style={{
        width: size,
        height: size,
        fontSize: size * 0.55,
        background: `oklch(0.9 0.06 ${hue})`,
        color: `oklch(0.4 0.11 ${hue})`,
      }}
      className="inline-flex shrink-0 items-center justify-center rounded-[30%] leading-none font-semibold"
    >
      {letter}
    </span>
  );
}
