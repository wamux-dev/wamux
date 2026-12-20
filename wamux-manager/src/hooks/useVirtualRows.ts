import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react';

export interface VirtualRange {
  start: number;
  end: number;
  topPad: number;
  bottomPad: number;
  total: number;
}

/** Build cumulative offsets from cached row heights, using estimate for unmeasured rows. */
export function buildVirtualOffsets(
  keys: readonly string[],
  heights: ReadonlyMap<string, number>,
  estimateHeight: number
): { offsets: Float64Array; total: number } {
  const offsets = new Float64Array(keys.length + 1);
  for (let i = 0; i < keys.length; i += 1) {
    const measured = heights.get(keys[i]);
    const height = measured && measured > 0 ? measured : estimateHeight;
    offsets[i + 1] = offsets[i] + height;
  }
  return { offsets, total: offsets[keys.length] };
}

/** Binary search the first row whose bottom is after top. */
function findStartOffset(offsets: Float64Array, top: number): number {
  let low = 0;
  let high = offsets.length - 1;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (offsets[mid + 1] <= top) low = mid + 1;
    else high = mid;
  }
  return Math.min(low, Math.max(0, offsets.length - 2));
}

/** Find the exclusive end index of rows intersecting bottom. */
function findEndOffset(offsets: Float64Array, bottom: number): number {
  let low = 0;
  let high = offsets.length - 1;
  while (low < high) {
    const mid = (low + high) >> 1;
    if (offsets[mid] < bottom) low = mid + 1;
    else high = mid;
  }
  return Math.min(offsets.length - 1, low);
}

export function computeVirtualRange(
  offsets: Float64Array,
  scrollTop: number,
  viewportHeight: number,
  overscan: number,
  estimateHeight: number
): VirtualRange {
  const count = Math.max(0, offsets.length - 1);
  if (count === 0) return { start: 0, end: 0, topPad: 0, bottomPad: 0, total: 0 };
  const total = offsets[count];
  const top = Math.max(0, scrollTop - overscan * estimateHeight);
  const bottom = Math.min(total, Math.max(scrollTop, 0) + Math.max(viewportHeight, estimateHeight) + overscan * estimateHeight);
  const start = Math.max(0, Math.min(count - 1, findStartOffset(offsets, top)));
  const end = Math.max(start + 1, Math.min(count, findEndOffset(offsets, bottom)));
  return {
    start,
    end,
    topPad: offsets[start],
    bottomPad: Math.max(0, total - offsets[end]),
    total,
  };
}

export interface VirtualRows {
  active: boolean;
  range: VirtualRange;
  topPad: number;
  bottomPad: number;
  total: number;
  scrollTop: number;
  viewportHeight: number;
  estimateHeight: number;
  scrollToKey: (key: string, align?: 'center' | 'start' | 'end') => void;
}

/**
 * Dynamic-height windowing over an existing scroll container. Rows carry a
 * `data-message-row` attribute; their measured heights are cached by message
 * id and updates preserve the current viewport anchor when rows above it
 * change height.
 *
 * Environments without layout metrics (jsdom) fail open (`active=false`) so
 * the caller can keep its deterministic small-window fallback.
 */
export function useVirtualRows({
  keys,
  scrollRef,
  focusKey,
  estimateHeight = 84,
  overscan = 6,
  enabled = true,
}: {
  keys: readonly string[];
  scrollRef: RefObject<HTMLElement | null>;
  focusKey?: string;
  estimateHeight?: number;
  overscan?: number;
  enabled?: boolean;
}): VirtualRows {
  const [heights, setHeights] = useState<Map<string, number>>(() => new Map());
  const [viewport, setViewport] = useState({ height: 0, scrollTop: 0 });
  const frameRef = useRef<number>(0);

  const layout = useMemo(
    () => buildVirtualOffsets(keys, heights, estimateHeight),
    [keys, heights, estimateHeight]
  );

  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const update = () => {
      setViewport((previous) => {
        const next = { height: element.clientHeight, scrollTop: element.scrollTop };
        return previous.height === next.height && previous.scrollTop === next.scrollTop
          ? previous
          : next;
      });
    };
    update();
    const onScroll = () => {
      if (frameRef.current) return;
      frameRef.current = window.requestAnimationFrame(() => {
        frameRef.current = 0;
        update();
      });
    };
    element.addEventListener('scroll', onScroll, { passive: true });
    let observer: ResizeObserver | undefined;
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(update);
      observer.observe(element);
    } else {
      window.addEventListener('resize', update);
    }
    return () => {
      element.removeEventListener('scroll', onScroll);
      if (frameRef.current) window.cancelAnimationFrame(frameRef.current);
      observer?.disconnect();
      window.removeEventListener('resize', update);
    };
  }, [scrollRef]);

  const active = enabled && viewport.height > 0;

  const range = useMemo(() => {
    const base = active
      ? computeVirtualRange(layout.offsets, viewport.scrollTop, viewport.height, overscan, estimateHeight)
      : { start: 0, end: keys.length, topPad: 0, bottomPad: 0, total: layout.total };
    if (base.start === 0 && base.end === keys.length) return base;
    if (!active || !focusKey) return base;
    const focusIndex = keys.indexOf(focusKey);
    if (focusIndex < 0) return base;
    if (focusIndex >= base.start && focusIndex < base.end) return base;
    const start = Math.max(0, Math.min(base.start, focusIndex - 3));
    const end = Math.max(base.end, Math.min(keys.length, focusIndex + 4));
    return {
      start,
      end,
      topPad: layout.offsets[start],
      bottomPad: Math.max(0, layout.total - layout.offsets[end]),
      total: layout.total,
    };
  }, [active, layout, viewport, overscan, estimateHeight, keys, focusKey]);

  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element || !active) return;
    let disposed = false;
    const measure = () => {
      if (disposed) return;
      const nodes = element.querySelectorAll<HTMLElement>('[data-message-row]');
      const containerTop = element.getBoundingClientRect().top;
      const updates = new Map<string, number>();
      for (const node of nodes) {
        const key = node.dataset.messageRow;
        if (!key) continue;
        const height = node.getBoundingClientRect().height;
        if (!height || height <= 0) continue;
        const previous = heights.get(key) ?? estimateHeight;
        if (Math.abs(height - previous) <= 1) continue;
        const rowTop = node.getBoundingClientRect().top;
        if (rowTop < containerTop) {
          // Keep the row the reader is looking at stable when a media item
          // above the viewport finishes loading or changes height.
          element.scrollTop += height - previous;
        }
        updates.set(key, height);
      }
      if (updates.size === 0) return;
      queueMicrotask(() => {
        if (disposed) return;
        setHeights((previous) => {
          const next = new Map(previous);
          for (const [key, height] of updates) next.set(key, height);
          return next;
        });
      });
    };
    measure();
    let observer: ResizeObserver | undefined;
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(() => measure());
      for (const node of element.querySelectorAll<HTMLElement>('[data-message-row]')) {
        observer.observe(node);
      }
    }
    return () => {
      disposed = true;
      observer?.disconnect();
    };
  }, [keys, range.start, range.end, active, estimateHeight, scrollRef, heights]);

  const scrollToKey = useCallback(
    (key: string, align: 'center' | 'start' | 'end' = 'center') => {
      const element = scrollRef.current;
      if (!element) return;
      const index = keys.indexOf(key);
      if (index < 0) return;
      const top = layout.offsets[index];
      const height = layout.offsets[index + 1] - top;
      let target = top - Math.max(0, (element.clientHeight - height) / 2);
      if (align === 'start') target = top;
      else if (align === 'end') target = top - element.clientHeight + height;
      element.scrollTop = Math.max(0, target);
      setViewport({ height: element.clientHeight, scrollTop: element.scrollTop });
    },
    [keys, layout, scrollRef]
  );

  return {
    active,
    range,
    topPad: range.topPad,
    bottomPad: range.bottomPad,
    total: layout.total,
    scrollTop: viewport.scrollTop,
    viewportHeight: viewport.height,
    estimateHeight,
    scrollToKey,
  };
}
