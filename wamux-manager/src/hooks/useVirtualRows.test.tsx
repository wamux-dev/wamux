import { act, useMemo, useRef } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { mountUI, type MountedUI } from '@/test/render';

import { useVirtualRows } from './useVirtualRows';

let observerCallback: (() => void) | null = null;

class FakeResizeObserver {
  constructor(callback: ResizeObserverCallback) {
    observerCallback = () => callback([], this as unknown as ResizeObserver);
  }
  observe() {}
  unobserve() {}
  disconnect() {}
}

function Harness({ heights }: { heights: Record<string, number> }) {
  const ref = useRef<HTMLDivElement | null>(null);
  const keys = useMemo(() => Array.from({ length: 20 }, (_, i) => `m${i}`), []);
  const virtual = useVirtualRows({
    keys,
    scrollRef: ref,
    estimateHeight: 50,
    overscan: 0,
    enabled: true,
  });
  return (
    <div ref={ref} data-testid="vscroll">
      <output data-testid="vinfo">
        {`${virtual.active}:${virtual.range.start}:${virtual.range.end}:${virtual.topPad}:${virtual.bottomPad}`}
      </output>
      {keys.slice(virtual.range.start, virtual.range.end).map((key) => (
        <div
          key={key}
          data-message-row={key}
          style={{ height: `${heights[key] ?? 50}px` }}
        />
      ))}
    </div>
  );
}

describe('useVirtualRows dynamic viewport', () => {
  let ui: MountedUI;
  let rectSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    rectSpy = vi
      .spyOn(HTMLElement.prototype, 'getBoundingClientRect')
      .mockImplementation(function (this: HTMLElement) {
        const height = Number.parseFloat(this.style.height || '0') || 0;
        return {
          x: 0,
          y: 0,
          top: 0,
          left: 0,
          right: 0,
          bottom: height,
          width: 0,
          height,
          toJSON: () => ({}),
        } as DOMRect;
      });
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    document.body.innerHTML = '';
    rectSpy.mockRestore();
    vi.unstubAllGlobals();
  });

  it('activates a measured window and reacts to dynamic media height changes', async () => {
    const renderHarness = async (heights: Record<string, number>) => {
      await act(async () => {
        ui.render(<Harness heights={heights} />);
      });
      await act(async () => {
        await Promise.resolve();
      });
    };
    await renderHarness({});
    const scroller = document.querySelector<HTMLDivElement>('[data-testid="vscroll"]') as HTMLDivElement;
    Object.defineProperty(scroller, 'clientHeight', { value: 200, configurable: true });
    await act(async () => {
      observerCallback?.();
    });
    await act(async () => {
      await Promise.resolve();
    });

    expect(document.querySelector('[data-testid="vinfo"]')?.textContent).toBe('true:0:4:0:800');
    expect(document.querySelectorAll('[data-message-row]')).toHaveLength(4);

    // A media row inside the viewport grows after its image loads; the
    // observer refreshes measured heights and the visible window shrinks.
    await renderHarness({ m0: 180 });
    await act(async () => {
      observerCallback?.();
      await Promise.resolve();
    });
    await act(async () => {
      await Promise.resolve();
    });
    expect(document.querySelector('[data-testid="vinfo"]')?.textContent).toBe('true:0:2:0:900');
    expect(document.querySelectorAll('[data-message-row]')).toHaveLength(2);
  });
});
