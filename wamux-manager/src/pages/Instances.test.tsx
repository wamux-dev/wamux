import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as instancesApi from '@/services/api/instances';
import type { Instance } from '@/types/instance';
import Instances from './Instances';

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

const hookMocks = vi.hoisted(() => ({
  fetchInstances: vi.fn(async () => undefined),
  refreshInstances: vi.fn(async () => undefined),
  removeInstance: vi.fn(),
  updateInstance: vi.fn(),
}));

const fixture = vi.hoisted(() => [
  {
    id: 'id-a',
    instanceName: 'Sales',
    status: 'open',
    connected: true,
    apikey: 'tok-a',
    integration: 'WHATSAPP-BAILEYS',
    profileName: 'Sales',
  },
  {
    id: 'id-b',
    instanceName: 'Support',
    status: 'close',
    connected: false,
    apikey: 'tok-b',
    integration: 'WHATSAPP-BAILEYS',
    profileName: 'Support',
  },
  {
    id: 'id-c',
    instanceName: 'Cloud',
    status: 'close',
    connected: false,
    apikey: 'tok-c',
    integration: 'WHATSAPP-BUSINESS',
    profileName: 'Cloud',
  },
] as Instance[]);

vi.mock('@/hooks/useInstances', () => ({
  default: () => ({
    instances: fixture,
    isLoading: false,
    fetchInstances: hookMocks.fetchInstances,
    refreshInstances: hookMocks.refreshInstances,
    isRefreshing: false,
    removeInstance: hookMocks.removeInstance,
    updateInstance: hookMocks.updateInstance,
    overviews: {},
  }),
}));

vi.mock('@/services/api/instances', async (original) => ({
  ...(await original<typeof instancesApi>()),
  fetchInstance: vi.fn(),
  getQrCode: vi.fn(),
  connectInstance: vi.fn(async () => ({ jid: '', webhookUrl: '', eventString: '' })),
  logoutInstance: vi.fn(async () => undefined),
  deleteInstance: vi.fn(async () => undefined),
  verifyCloud: vi.fn(async () => ({}) as never),
}));

const bodyText = () => document.body.textContent ?? '';
const checkboxes = () =>
  [...document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
const button = (label: string | RegExp) =>
  [...document.querySelectorAll('button')].find((b) => {
    const text = (b.textContent ?? '').trim();
    return typeof label === 'string' ? text === label : label.test(text);
  }) as HTMLButtonElement | undefined;

const flush = async () => {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
};

describe('Instances page bulk actions', () => {
  let ui: MountedUI;

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <MemoryRouter initialEntries={['/manager/instances']}>
            <Instances />
          </MemoryRouter>
        </I18nProvider>
      );
    });
    await flush();
  };

  const selectAll = async () => {
    const boxes = checkboxes();
    expect(boxes).toHaveLength(fixture.length);
    await act(async () => {
      boxes.forEach((box) => box.click());
    });
    await flush();
  };

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'en');
    ui = mountUI();
    vi.mocked(instancesApi.deleteInstance).mockClear();
    vi.mocked(instancesApi.connectInstance).mockClear();
    vi.mocked(instancesApi.verifyCloud).mockClear();
    hookMocks.removeInstance.mockClear();
    hookMocks.updateInstance.mockClear();
    hookMocks.fetchInstances.mockClear();
  });

  afterEach(() => {
    ui.unmount();
    localStorage.clear();
  });

  it('shows the bulk selection bar and clears the selection', async () => {
    await render();
    await selectAll();

    expect(bodyText()).toContain('3');
    expect(button('Delete selected')).toBeTruthy();
    expect(button('Connect selected')).toBeTruthy();
    expect(button('Disconnect selected')).toBeTruthy();

    await act(async () => {
      button('Clear')?.click();
    });
    await flush();

    expect(button('Delete selected')).toBeUndefined();
    expect(checkboxes().every((box) => !box.checked)).toBe(true);
  });

  it('deletes the selected instances after confirmation and clears selection', async () => {
    await render();
    await selectAll();

    await act(async () => {
      button('Delete selected')?.click();
    });
    await flush();

    // Confirm dialog opens with the bulk description; only the confirm button is
    // labelled exactly "Delete".
    expect(bodyText()).toContain('The 3 selected instances will be permanently deleted.');
    await act(async () => {
      button('Delete')?.click();
    });
    await flush();

    expect(instancesApi.deleteInstance).toHaveBeenCalledTimes(3);
    expect(instancesApi.deleteInstance).toHaveBeenCalledWith('id-a');
    expect(instancesApi.deleteInstance).toHaveBeenCalledWith('id-b');
    expect(instancesApi.deleteInstance).toHaveBeenCalledWith('id-c');
    expect(hookMocks.removeInstance).toHaveBeenCalledTimes(3);
    expect(hookMocks.fetchInstances).toHaveBeenCalled();
    expect(button('Delete selected')).toBeUndefined();
  });

  it('connects Baileys instances and verifies Cloud ones', async () => {
    await render();
    await selectAll();

    await act(async () => {
      button('Connect selected')?.click();
    });
    await flush();

    expect(instancesApi.connectInstance).toHaveBeenCalledWith('tok-a', {});
    expect(instancesApi.connectInstance).toHaveBeenCalledWith('tok-b', {});
    expect(instancesApi.verifyCloud).toHaveBeenCalledWith('tok-c');
    expect(button('Delete selected')).toBeUndefined();
  });
});
