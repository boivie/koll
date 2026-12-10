import { useSyncExternalStore } from 'react';

// The width from which a page may set a column beside its content (the
// task page's properties), as Tailwind's lg breakpoint.
const query = '(min-width: 1024px)';

function subscribe(change: () => void) {
  const m = matchMedia(query);
  m.addEventListener('change', change);
  return () => m.removeEventListener('change', change);
}

// useWide is whether the window is wide enough for that column. A part
// drawn in one place or the other is rendered once, where it shows, rather
// than twice with one copy hidden.
export function useWide(): boolean {
  return useSyncExternalStore(subscribe, () => matchMedia(query).matches);
}
