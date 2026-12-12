import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';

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
