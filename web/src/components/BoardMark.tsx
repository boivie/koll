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

// A board's colour as a wash behind the top of a page about it (the board,
// one of its tasks): strongest at the top left, gone by the content below.
export function BoardWash({ hue }: { hue: number }) {
  return (
    <div
      aria-hidden
      className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[380px]"
      style={{
        background: `radial-gradient(110% 100% at 30% 0%, oklch(0.935 0.045 ${hue} / 0.9) 0%, oklch(0.96 0.025 ${hue} / 0.5) 45%, transparent 100%)`,
      }}
    />
  );
}
