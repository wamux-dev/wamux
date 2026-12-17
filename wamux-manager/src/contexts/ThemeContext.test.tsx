import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { DarkModeProvider } from './ThemeContext';
import { useDarkMode } from '@/hooks/useDarkMode';

function Probe() {
  const { accent, setAccent, density, setDensity } = useDarkMode();
  return (
    <div>
      <span data-testid="accent">{accent}</span>
      <span data-testid="density">{density}</span>
      <button type="button" onClick={() => setAccent('violet')}>
        violet
      </button>
      <button type="button" onClick={() => setDensity('compact')}>
        compact
      </button>
    </div>
  );
}

describe('DarkModeProvider appearance preferences', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.clear();
    delete document.documentElement.dataset.accent;
    delete document.documentElement.dataset.density;
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    localStorage.clear();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <DarkModeProvider>
          <Probe />
        </DarkModeProvider>
      );
    });
  };

  it('defaults to green/comfortable and marks the root element', async () => {
    await render();

    expect(document.querySelector('[data-testid="accent"]')?.textContent).toBe('green');
    expect(document.querySelector('[data-testid="density"]')?.textContent).toBe('comfortable');
    expect(document.documentElement.dataset.accent).toBe('green');
    expect(document.documentElement.dataset.density).toBe('comfortable');
  });

  it('persists accent and density choices', async () => {
    await render();

    const violet = [...document.querySelectorAll('button')].find((b) => b.textContent === 'violet');
    const compact = [...document.querySelectorAll('button')].find((b) => b.textContent === 'compact');
    await act(async () => {
      violet?.click();
    });
    await act(async () => {
      compact?.click();
    });

    expect(document.documentElement.dataset.accent).toBe('violet');
    expect(document.documentElement.dataset.density).toBe('compact');
    expect(localStorage.getItem('wamux-accent')).toBe('violet');
    expect(localStorage.getItem('wamux-density')).toBe('compact');
  });

  it('adds the temporary color-transition class when changing accent or theme', async () => {
    await render();
    const violet = [...document.querySelectorAll('button')].find((b) => b.textContent === 'violet');
    await act(async () => {
      violet?.click();
    });
    expect(document.documentElement.classList.contains('theme-transition')).toBe(true);
  });

  it('restores saved choices on mount', async () => {
    localStorage.setItem('wamux-accent', 'blue');
    localStorage.setItem('wamux-density', 'compact');
    await render();

    expect(document.querySelector('[data-testid="accent"]')?.textContent).toBe('blue');
    expect(document.querySelector('[data-testid="density"]')?.textContent).toBe('compact');
  });
});
