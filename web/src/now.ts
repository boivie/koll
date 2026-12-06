import { useEffect, useState } from 'react';

// useNow is the current time, ticking once a minute, so "5m ago" and
// "overdue" move on a page left open.
export function useNow(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 60_000);
    return () => clearInterval(t);
  }, []);
  return now;
}
