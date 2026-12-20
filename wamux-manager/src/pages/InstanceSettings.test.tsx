import { act } from 'react';
import { mountUI, waitForUI, type MountedUI } from '@/test/render';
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
  fetchInstanceLogs: vi.fn(),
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
  webhookEnabled: true,
  webhookByEvents: false,
  events: 'MESSAGE',
  rabbitmqEnable: '',
  websocketEnable: 'enabled',
  natsEnable: '',
  kafkaEnable: 'enabled',
  websocketEvents: undefined,
  rabbitmqEvents: undefined,
  natsEvents: undefined,
  kafkaEvents: undefined,
  sqsEvents: undefined,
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
    vi.mocked(instancesApi.fetchInstanceLogs).mockReset().mockResolvedValue([]);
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
    await waitForUI(() => {
      expect(document.querySelector('button[data-section="connection"]')).toBeTruthy();
    });

    for (const id of ['connection', 'webhooks', 'events', 'proxy', 'behavior', 'logs', 'danger']) {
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

    const call = document.querySelector<HTMLInputElement>('#events-websocket-CALL');
    await act(async () => {
      call?.click();
    });
    expect(section('events')?.getAttribute('data-unsaved')).toBe('true');
    expect(document.getElementById('events')?.textContent).toContain('Não salvo');
    expect(saveEvents.disabled).toBe(false);
  });

  it('shows detailed instance logs in the settings page', async () => {
    vi.mocked(instancesApi.fetchInstanceLogs).mockResolvedValue([
      {
        timestamp: '2026-01-02T03:04:05Z',
        level: 'ERROR',
        instance_id: 'inst-1',
        message: '[inst-1] GetProfilePictureInfo failed',
      },
      {
        timestamp: '2026-01-02T03:04:06Z',
        level: 'INFO',
        instance_id: 'inst-1',
        message: '[inst-1] Connected',
      },
    ]);

    await render();
    await waitForUI(() => {
      expect(document.getElementById('logs')?.textContent).toContain('GetProfilePictureInfo failed');
    });

    const logsSection = document.getElementById('logs');
    expect(logsSection?.textContent).toContain('Logs da instância');
    expect(logsSection?.querySelector('[role="log"]')).toBeTruthy();
    expect(logsSection?.textContent).toContain('Connected');
    expect(instancesApi.fetchInstanceLogs).toHaveBeenCalledWith('inst-1', {
      limit: 100,
      level: undefined,
    });
    expect(
      [...(logsSection?.querySelectorAll('button') ?? [])].some(
        (button) => button.getAttribute('aria-label') === 'Fechar'
      )
    ).toBe(false);
  });

  it('shows kafka and pacing from the instance and saves them with the webhook form', async () => {
    const connect = vi
      .spyOn(instancesApi, 'connectInstance')
      .mockResolvedValue({ jid: '', webhookUrl: '', eventString: '' });
    await render();
    await waitForUI(() => {
      expect(document.querySelector('#producer-tab-kafka')).toBeTruthy();
    });
    await act(async () => {
      document.querySelector<HTMLButtonElement>('#producer-tab-kafka')?.click();
    });
    await waitForUI(() => {
      expect(document.querySelector<HTMLInputElement>('#kafkaEnable')).toBeTruthy();
    });

    const kafka = document.querySelector<HTMLInputElement>('#kafkaEnable');
    expect(kafka?.type).toBe('checkbox');
    expect(kafka?.checked).toBe(true);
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
        webhookEnabled: true,
        sendDelayMs: 4500,
        sendJitterMs: 9000,
        subscribe: ['MESSAGE'],
        websocketEvents: ['MESSAGE'],
        kafkaEvents: ['MESSAGE'],
      })
    );
    connect.mockRestore();
  });

  it('edits events per producer channel and supports mark/unmark all', async () => {
    const connect = vi
      .spyOn(instancesApi, 'connectInstance')
      .mockResolvedValue({ jid: '', webhookUrl: '', eventString: '' });
    await render();
    await waitForUI(() => {
      expect(document.querySelector('#producer-tab-rabbitmq')).toBeTruthy();
    });

    // RabbitMQ starts off (default toggle position) and inherits MESSAGE.
    const rabbitTab = document.querySelector<HTMLButtonElement>('#producer-tab-rabbitmq');
    await act(async () => {
      rabbitTab?.click();
    });
    expect(document.querySelector<HTMLInputElement>('#rabbitmqEnable')?.checked).toBe(false);
    expect(document.querySelector<HTMLInputElement>('#events-rabbitmq-MESSAGE')?.checked).toBe(
      true
    );

    // Enable RabbitMQ and add CONNECTION only for it; webhook stays MESSAGE.
    await act(async () => {
      document.querySelector<HTMLInputElement>('#rabbitmqEnable')?.click();
      document.querySelector<HTMLInputElement>('#events-rabbitmq-CONNECTION')?.click();
    });

    // Unmark all in RabbitMQ clears every event for that channel.
    const unmarkAll = [...document.querySelectorAll('#producer-panel-rabbitmq button')].find(
      (button) => button.textContent?.includes('Desmarcar todos')
    ) as HTMLButtonElement;
    await act(async () => {
      unmarkAll.click();
    });
    expect(
      [...document.querySelectorAll<HTMLInputElement>('#producer-panel-rabbitmq input[type=checkbox]')]
        .filter((input) => input.id.startsWith('events-rabbitmq-'))
        .every((input) => !input.checked)
    ).toBe(true);

    // Mark all selects the ALL fast-path for that channel.
    const markAll = [...document.querySelectorAll('#producer-panel-rabbitmq button')].find(
      (button) => button.textContent?.includes('Marcar todos')
    ) as HTMLButtonElement;
    await act(async () => {
      markAll.click();
    });
    expect(document.querySelector<HTMLInputElement>('#events-rabbitmq-PASSKEY')?.checked).toBe(
      true
    );

    const saveEvents = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar eventos')
    ) as HTMLButtonElement;
    expect(saveEvents.disabled).toBe(false);
    await act(async () => {
      saveEvents.click();
    });
    await act(async () => {
      await Promise.resolve();
    });

    expect(connect).toHaveBeenCalledWith(
      'token',
      expect.objectContaining({
        subscribe: ['MESSAGE'],
        websocketEvents: ['MESSAGE'],
        rabbitmqEnable: 'enabled',
        rabbitmqEvents: ['ALL'],
        kafkaEvents: ['MESSAGE'],
      })
    );
    connect.mockRestore();
  });

  it('sends an explicit empty event list as NONE when unmarking the webhook events', async () => {
    const connect = vi
      .spyOn(instancesApi, 'connectInstance')
      .mockResolvedValue({ jid: '', webhookUrl: '', eventString: '' });
    await render();
    await waitForUI(() => {
      expect(document.querySelector('#webhookEnabled')).toBeTruthy();
    });

    const unmark = [...document.querySelectorAll('#webhooks button')].find((button) =>
      button.textContent?.includes('Desmarcar todos')
    ) as HTMLButtonElement;
    await act(async () => {
      unmark.click();
    });
    const save = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar Webhook')
    ) as HTMLButtonElement;
    await act(async () => {
      save.click();
    });
    await act(async () => {
      await Promise.resolve();
    });

    // Empty arrays are sent; the backend normalizes them to the NONE marker.
    expect(connect).toHaveBeenCalledWith(
      'token',
      expect.objectContaining({ subscribe: [], webhookEnabled: true })
    );
    connect.mockRestore();
  });

  it('shows all backend event types, including Passkey and sent messages', async () => {
    await render();
    await waitForUI(() => {
      expect(document.querySelector('#events-webhook-MESSAGE')).toBeTruthy();
    });
    for (const event of [
      'SEND_MESSAGE',
      'BUTTON_CLICK',
      'PICTURE',
      'USER_ABOUT',
      'PASSKEY',
    ]) {
      expect(document.querySelector(`#events-webhook-${event}`)).toBeTruthy();
    }
    expect(document.querySelector('#events-webhook-SEND_MESSAGE')?.closest('label')?.textContent)
      .toContain('Mensagem enviada');
  });

  it('exposes webhook base64 and behavior toggles and saves them', async () => {
    const updateAdvanced = vi
      .spyOn(instancesApi, 'updateAdvancedSettings')
      .mockResolvedValue(undefined);
    await render();
    await waitForUI(() => {
      expect(document.querySelector('#webhookBase64')).toBeTruthy();
    });
    expect(document.querySelector<HTMLInputElement>('#webhookBase64')?.checked).toBe(true);
    expect(document.querySelector<HTMLInputElement>('#readStatus')?.checked).toBe(false);
    expect(document.querySelector<HTMLInputElement>('#syncFullHistory')?.checked).toBe(true);

    await act(async () => {
      document.querySelector<HTMLInputElement>('#readStatus')?.click();
      document.querySelector<HTMLInputElement>('#syncFullHistory')?.click();
    });
    const saveBehavior = [...document.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Salvar comportamento')
    ) as HTMLButtonElement;
    expect(saveBehavior.disabled).toBe(false);
    await act(async () => {
      saveBehavior.click();
    });
    await act(async () => {
      await Promise.resolve();
    });
    expect(updateAdvanced).toHaveBeenCalledWith(
      'inst-1',
      'token',
      expect.objectContaining({ readStatus: true, syncFullHistory: false })
    );
    updateAdvanced.mockRestore();
  });
});
