import { useEffect, useRef } from 'react';

/**
 * Runs fn every intervalMs while enabled, cleaning up on unmount or when the
 * interval/enabled flag changes. fn is kept in a ref (updated after every
 * commit) so callers don't recreate the interval on each render, and ticks
 * are skipped while a previous async tick is still running. delayMs defers
 * the first tick (QR pairing checks promptly, then settles into the interval).
 */
export function usePolling(
  fn: () => void | Promise<void>,
  intervalMs: number,
  enabled = true,
  delayMs = 0,
) {
  const fnRef = useRef(fn);
  useEffect(() => {
    fnRef.current = fn;
  });

  const running = useRef(false);
  useEffect(() => {
    if (!enabled || intervalMs <= 0) return;
    let interval: number | undefined;
    const tick = async () => {
      if (running.current) return;
      // Background tabs have no visible UI to update; skip the request until
      // the next tick after the operator returns.
      if (typeof document !== 'undefined' && document.hidden) return;
      running.current = true;
      try {
        await fnRef.current();
      } finally {
        running.current = false;
      }
    };
    const start = () => {
      interval = window.setInterval(() => {
        void tick();
      }, intervalMs);
    };
    const timeout = delayMs > 0 ? window.setTimeout(start, delayMs) : undefined;
    if (delayMs <= 0) start();
    return () => {
      if (timeout !== undefined) window.clearTimeout(timeout);
      if (interval !== undefined) window.clearInterval(interval);
    };
  }, [enabled, intervalMs, delayMs]);
}

export default usePolling;
