import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as callsApi from '@/services/api/calls';
import * as instancesApi from '@/services/api/instances';
import type { Instance } from '@/types/instance';
import Calls from './Calls';

vi.mock('@/services/api/calls', async (original) => ({
  ...(await original<typeof callsApi>()),
  listActiveCalls: vi.fn(),
  startCall: vi.fn(),
  acceptCall: vi.fn(),
  endCall: vi.fn(),
  rejectCall: vi.fn(),
  fetchCallMediaTicket: vi.fn(),
}));

vi.mock('@/services/api/instances', async (original) => ({
  ...(await original<typeof instancesApi>()),
  fetchInstances: vi.fn(),
  fetchInstanceOverview: vi.fn(),
}));

const join = vi.fn(async () => undefined);
vi.mock('@/hooks/useCallAudio', () => ({
  default: () => ({
    state: 'idle',
    callId: null,
    muted: false,
    join,
    leave: vi.fn(),
    toggleMute: vi.fn(),
  }),
}));

const online = {
  id: 'a',
  instanceName: 'Sales',
  status: 'open',
  owner: '5511999990000',
  connected: true,
  apikey: 'tok-a',
  websocketEnable: 'enabled',
} as Instance;

const ringing: callsApi.CallInfo = {
  callId: 'call-1',
  peer: '5511999990001@s.whatsapp.net',
  state: 'ringing',
  video: false,
  incoming: true,
  startedAt: '2026-01-02T03:04:05Z',
};
const active: callsApi.CallInfo = {
  callId: 'call-2',
  peer: '525551234567@lid',
  state: 'active',
  video: true,
  incoming: false,
  startedAt: '2026-01-02T03:04:06Z',
};

const flush = async (ms = 0) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
};

const text = () => document.body.textContent ?? '';
const button = (pattern: RegExp) =>
  [...document.querySelectorAll('button')].find((b) => pattern.test(b.textContent ?? '')) as
    | HTMLButtonElement
    | undefined;

describe('Calls page', () => {
  let ui: MountedUI;

  const render = async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    await act(async () => {
      ui.render(
        <QueryClientProvider client={client}>
          <I18nProvider>
            <MemoryRouter initialEntries={['/manager/calls']}>
              <Calls />
            </MemoryRouter>
          </I18nProvider>
        </QueryClientProvider>
      );
    });
    await flush();
    await flush(1);
  };

  beforeEach(() => {
    vi.useFakeTimers();
    ui = mountUI();
    vi.mocked(instancesApi.fetchInstances).mockResolvedValue([online]);
    vi.mocked(instancesApi.fetchInstanceOverview).mockResolvedValue({} as never);
    vi.mocked(callsApi.listActiveCalls).mockResolvedValue([ringing, active]);
    vi.mocked(callsApi.acceptCall).mockResolvedValue({ ...ringing, state: 'active' });
    vi.mocked(callsApi.startCall).mockResolvedValue(active);
    vi.mocked(callsApi.endCall).mockResolvedValue(undefined);
    vi.mocked(callsApi.rejectCall).mockResolvedValue(undefined);
  });

  afterEach(() => {
    ui.unmount();
    vi.useRealTimers();
  });

  it('lists tracked calls for the connected instance and labels peer numbers', async () => {
    await render();
    expect(callsApi.listActiveCalls).toHaveBeenCalledWith('tok-a');
    expect(text()).toContain('5511999990001');
    // LID peers stay in JID form.
    expect(text()).toContain('525551234567@lid');
    // Incoming ringing offers Answer/Reject; the active outgoing one offers End/Join audio.
    expect(button(/Atender|Answer/)).toBeTruthy();
    expect(button(/Rejeitar|Reject/)).toBeTruthy();
    expect(button(/Encerrar|End/)).toBeTruthy();
  });

  it('rejects a ringing call with its peer as creator', async () => {
    await render();
    await act(async () => {
      button(/Rejeitar|Reject/)?.click();
    });
    await flush();
    expect(callsApi.rejectCall).toHaveBeenCalledWith('tok-a', ringing.peer, 'call-1');
  });

  it('answers and joins browser audio on accept', async () => {
    await render();
    await act(async () => {
      button(/Atender|Answer/)?.click();
    });
    await flush();
    expect(callsApi.acceptCall).toHaveBeenCalledWith('tok-a', 'call-1');
    expect(join).toHaveBeenCalledWith('tok-a', 'call-1');
  });

  it('ends an active call', async () => {
    await render();
    await act(async () => {
      button(/Encerrar|End/)?.click();
    });
    await flush();
    // The ringing call has no End button (Answer/Reject cover it); End
    // belongs to the active outgoing call-2.
    expect(callsApi.endCall).toHaveBeenCalledWith('tok-a', 'call-2');
  });

  it('starts an outgoing call with the typed number', async () => {
    await render();
    const input = document.querySelector<HTMLInputElement>('#calls-number');
    expect(input).toBeTruthy();
    await act(async () => {
      const setter = Object.getOwnPropertyDescriptor(
        window.HTMLInputElement.prototype,
        'value'
      )?.set;
      setter?.call(input, '5511988887777');
      input?.dispatchEvent(new Event('input', { bubbles: true }));
    });
    const form = input?.closest('form');
    await act(async () => {
      form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    });
    await flush();
    expect(callsApi.startCall).toHaveBeenCalledWith('tok-a', '5511988887777', false);
  });
});
