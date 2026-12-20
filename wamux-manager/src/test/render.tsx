import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { vi } from 'vitest';

export interface MountedUI {
  host: HTMLDivElement;
  root: Root;
  render: (node: ReactNode) => void;
  unmount: () => void;
}

// mountUI owns the host/root lifecycle every component test used to repeat in
// beforeEach/afterEach. render stays a plain root.render so callers keep
// wrapping it in their own act() with providers and async flushing.
export function mountUI(): MountedUI {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const root = createRoot(host);
  return {
    host,
    root,
    render: (node) => {
      root.render(node);
    },
    unmount: () => {
      act(() => root.unmount());
      host.remove();
    },
  };
}

/**
 * vi.waitFor polls until an assertion passes. Under Bun's Vitest-compatible
 * runner the updates that satisfy it can land outside act(), so keep the whole
 * wait inside an async act scope.
 */
export async function waitForUI(assertion: () => void): Promise<void> {
  await act(async () => {
    await vi.waitFor(assertion);
  });
}
