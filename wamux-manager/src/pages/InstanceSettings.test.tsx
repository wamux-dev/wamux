import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as instancesApi from '@/services/api/instances';
import type { Instance } from '@/types/instance';
import InstanceSettings from './InstanceSettings';


vi.mock('sonner', () => ({
  toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() },
}));

vi.mock('@/services/api/instances', async (original) => ({
  ...(await original<typeof instancesApi>()),
  fetchInstance: vi.fn(),
  fetchInstanceOverview: vi.fn(),
  getProxy: vi.fn(),
}));

const instance = {
  id: 'inst-1',
  instanceName: 'Desk',
  status: 'close',
  owner: '',
  apikey: 'token',
  connected: false,
  webhook: 'https://example.com/hook',
  events: 'MESSAGE',
  rabbitmqEnable: '',
  websocketEnable: 'enabled',
  natsEnable: '',
  kafkaEnable: 'enabled',
  sendDelayMs: 3000,
  sendJitterMs: 9000,
  alwaysOnline: false,
  rejectCall: false,
  readMessages: false,
  ignoreGroups: false,
  ignoreStatus: false,
} as Instance;

const section = (id: string) =>
  document.querySelector(`button[data-section="${id}"]`);

describe('Instance settings sections', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    vi.mocked(instancesApi.fetchInstance).mockResolvedValue(instance);
    vi.mocked(instancesApi.fetchInstanceOverview).mockResolvedValue({
      connected: false,
      contactsCount: 0,
      chatsCount: 0,
      messagesCount: 0,
    });
    vi.mocked(instancesApi.getProxy).mockResolvedValue(null);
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
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
          <I18nProvider>
            <MemoryRouter initialEntries={['/manager/instances/inst-1/settings']}>
              <Routes>
                <Route
                  path="/manager/instances/:instanceId/settings"
                  element={<InstanceSettings />}
                />
              </Routes>
            </MemoryRouter>
          </I18nProvider>
        </QueryClientProvider>
      );
    });
    await act(async () => {
      await Promise.resolve();
    });
  };

  const typeInto = async (input: HTMLInputElement, value: string) => {
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(
        input,
        value
      );
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
    });
  };

  it('lists the sections and marks only the form that changed', async () => {
    await render();
    // The page loads async (instance query); under CI load a single act
    // flush may leave it in the skeleton state. Wait for the sections.
    await vi.waitFor(() => {
      expect(document.querySelector('button[data-section="connection"]')).toBeTruthy();
    });

    for (const id of ['connection', 'webhooks', 'events', 'proxy', 'behavior', 'danger']) {
      expect(section(id)?.textContent).toBeTruthy();
      expect(section(id)?.getAttribute('data-unsaved')).toBe('false');
    }

    const url = document.querySelector<HTMLInputElement>('#webhookUrl');
    await typeInto(url as HTMLInputElement, 'https://example.com/other');

    expect(section('webhooks')?.getAttribute('data-unsaved')).toBe('true');
    expect(document.getElementById('webhooks')?.textContent).toContain('Não salvo');
    expect(section('events')?.getAttribute('data-unsaved')).toBe('false');
    expect(section('proxy')?.getAttribute('data-unsaved')).toBe('false');
    expect(section('behavior')?.getAttribute('data-unsaved')).toBe('false');

    const save = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar Webhook')
    ) as HTMLButtonElement;
    const saveEvents = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar eventos')
    ) as HTMLButtonElement;
    expect(save.disabled).toBe(false);
    expect(saveEvents.disabled).toBe(true);

    const call = [...document.querySelectorAll('label')].find((label) =>
      label.textContent?.includes('Chamada')
    );
    await act(async () => {
      call?.querySelector('input')?.click();
    });
    expect(section('events')?.getAttribute('data-unsaved')).toBe('true');
    expect(document.getElementById('events')?.textContent).toContain('Não salvo');
    expect(saveEvents.disabled).toBe(false);
  });

  it('shows kafka and pacing from the instance and saves them with the webhook form', async () => {
    const connect = vi
      .spyOn(instancesApi, 'connectInstance')
      .mockResolvedValue({ jid: '', webhookUrl: '', eventString: '' });
    await render();
    await vi.waitFor(() => {
      expect(document.querySelector<HTMLSelectElement>('#kafkaEnable')).toBeTruthy();
    });

    const kafka = document.querySelector<HTMLSelectElement>('#kafkaEnable');
    expect(kafka?.value).toBe('enabled');
    const delay = document.querySelector<HTMLInputElement>('#sendDelayMs');
    const jitter = document.querySelector<HTMLInputElement>('#sendJitterMs');
    expect(delay?.value).toBe('3000');
    expect(jitter?.value).toBe('9000');

    await typeInto(delay as HTMLInputElement, '4500');
    const save = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar Webhook')
    ) as HTMLButtonElement;
    expect(save.disabled).toBe(false);
    await act(async () => {
      save.click();
    });
    await act(async () => {
      await Promise.resolve();
    });

    expect(connect).toHaveBeenCalledWith(
      'token',
      expect.objectContaining({
        kafkaEnable: 'enabled',
        sendDelayMs: 4500,
        sendJitterMs: 9000,
      })
    );
    connect.mockRestore();
  });
});
