import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { touches, type LiveEntry } from './invalidate';

export type LiveStatus = 'connecting' | 'live' | 'offline';

const LIVE_PATH = '/api/v1/live';

// useLiveUpdates keeps one server-sent events stream open for the tab and
// turns each message into stale queries: what is on screen is refetched,
// the rest when next shown. The browser reconnects by itself after a
// dropped connection, sending the last event id so the server replays what
// was missed. When the server ends the stream for good (a restart, an
// error answer), a new stream is opened after a pause, resuming from the
// last id it saw.
export function useLiveUpdates(enabled: boolean): LiveStatus {
  const qc = useQueryClient();
  const [status, setStatus] = useState<LiveStatus>('connecting');

  useEffect(() => {
    if (!enabled) return;
    let es: EventSource | undefined;
    let lastId = '';
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = 1000;
    let stopped = false;

    const open = () => {
      const url = lastId
        ? `${LIVE_PATH}?after=${encodeURIComponent(lastId)}`
        : LIVE_PATH;
      es = new EventSource(url);
      setStatus('connecting');
      const seen = (ev: MessageEvent) => {
        if (ev.lastEventId) lastId = ev.lastEventId;
        delay = 1000;
        setStatus('live');
      };
      es.addEventListener('ready', (ev) => seen(ev as MessageEvent));
      es.addEventListener('changes', (ev) => {
        const msg = ev as MessageEvent<string>;
        seen(msg);
        let entries: LiveEntry[] = [];
        try {
          entries = (JSON.parse(msg.data) as { entries: LiveEntry[] }).entries;
        } catch {
          // A message we cannot read still says something changed.
          void qc.invalidateQueries();
          return;
        }
        void qc.invalidateQueries({
          predicate: (q) => touches(q.queryKey, entries),
        });
      });
      es.addEventListener('reset', (ev) => {
        seen(ev as MessageEvent);
        void qc.invalidateQueries();
      });
      es.onerror = () => {
        if (es?.readyState === EventSource.CLOSED && !stopped) {
          setStatus('offline');
          es.close();
          timer = setTimeout(open, delay);
          delay = Math.min(delay * 2, 30_000);
        } else {
          setStatus('connecting');
        }
      };
    };

    // A phone puts a backgrounded tab to sleep and its stream with it; on
    // coming back, a closed stream is reopened at once rather than after
    // the backoff.
    const onVisible = () => {
      if (document.visibilityState !== 'visible' || stopped) return;
      if (!es || es.readyState === EventSource.CLOSED) {
        clearTimeout(timer);
        delay = 1000;
        open();
      }
    };

    open();
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      stopped = true;
      clearTimeout(timer);
      es?.close();
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [enabled, qc]);

  return status;
}
