import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import PageSkeleton from './PageSkeleton';


describe('PageSkeleton', () => {
  let ui: MountedUI;

  const blocks = async (path: string) => {
    await act(async () => {
      ui.render(
        <MemoryRouter key={path} initialEntries={[path]}>
          <PageSkeleton />
        </MemoryRouter>
      );
    });
    return ui.host.querySelectorAll('[data-slot="skeleton"]').length;
  };

  beforeEach(() => {
    localStorage.clear();
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
  });

  // The path is written on the wrapper, so it is left out of the comparison.
  const shape = () => ui.host.innerHTML.replace(/data-page-skeleton="[^"]*"/, '');

  it('gives every page its own shape', async () => {
    const paths = [
      '/manager',
      '/manager/instances',
      '/manager/instances/abc/settings',
      '/manager/messages',
      '/manager/events',
      '/manager/api-tester',
      '/manager/about',
    ];
    const shapes = new Set<string>();
    for (const path of paths) {
      await blocks(path);
      shapes.add(shape());
    }

    expect(shapes.size).toBe(paths.length);
  });

  it('does not take instance settings for the instance list', async () => {
    await blocks('/manager/instances/abc/settings');

    expect(ui.host.querySelector('.max-w-4xl')).not.toBeNull();
  });

  it('falls back to the dashboard', async () => {
    const unknown = await blocks('/manager/anything');
    const dashboard = await blocks('/manager');

    expect(unknown).toBe(dashboard);
  });

  it('matches the conversation list width the user chose', async () => {
    localStorage.setItem('wamux.messages.listWidth', '500');
    await blocks('/manager/messages');

    expect(ui.host.innerHTML).toContain('--list-width: 500px');
  });

  it('announces that the page is loading', async () => {
    await blocks('/manager');

    expect(ui.host.querySelector('[role="status"]')?.getAttribute('aria-busy')).toBe('true');
  });
});
