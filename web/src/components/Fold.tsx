import { IconChevronDown } from '@tabler/icons-react';
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';

// Long text folds to its first few lines, so a long description or comment
// does not push the rest of the page out of reach. It measures what it
// renders: markdown's lists and code take more room than their characters.
export function Fold({
  children,
  height,
  more = 'Show more',
  fade = 'from-surface',
}: {
  children: ReactNode;
  height: number; // px shown while folded
  more?: string;
  fade?: string; // the gradient's start: the colour the text sits on
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [long, setLong] = useState(false);
  const [open, setOpen] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    // Folding away less than about two lines would hide them behind a
    // button as tall as they are.
    const check = () => setLong(el.scrollHeight > height + 40);
    check();
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(check);
    ro.observe(el);
    return () => ro.disconnect();
  }, [height]);
  const folded = long && !open;
  return (
    <>
      <div
        className={folded ? 'relative overflow-hidden' : ''}
        style={folded ? { maxHeight: height } : undefined}
      >
        <div ref={ref}>{children}</div>
        {folded && (
          <div
            className={`absolute inset-x-0 bottom-0 h-12 bg-gradient-to-t ${fade}`}
          />
        )}
      </div>
      {long && (
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="mt-1 -ml-2.5 inline-flex h-8 items-center gap-1 rounded-full px-2.5 text-[13px] font-medium text-ink-2 transition-colors hover:bg-sunken hover:text-ink"
        >
          {open ? 'Show less' : more}
          <IconChevronDown
            size={15}
            className={open ? 'rotate-180' : ''}
            aria-hidden
          />
        </button>
      )}
    </>
  );
}
