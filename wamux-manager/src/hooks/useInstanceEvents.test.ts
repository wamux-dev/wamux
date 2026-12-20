import { act, createElement } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import apiClient from '@/services/api/client';
import useInstanceEvents, { ALL_INSTANCES, type WsStatus } from './useInstanceEvents';


const API_KEY = 'global-key-value';

vi.mock('@/hooks/useAuth', () => ({
  default: () => ({ apiUrl: 'http://api.test', apiKey: API_KEY }),
}));

class FakeSocket {
  static opened: FakeSocket[] = [];
  onopen?: () => void;
  onclose?: (() => void) | null;
  onmessage?: (event: { data: string }) => void;
  onerror?: () => void;
  close = vi.fn();
  constructor(public url: string) {
    FakeSocket.opened.push(this);
  }
}

describe('useInstanceEvents', () => {
  let ui: MountedUI;
  let status: WsStatus;
  const post = vi.spyOn(apiClient, 'post');

  const Probe = ({ id }: { id: string }) => {
    status = useInstanceEvents(id, () => {});
    return null;
  };

  const mount = async (id: string) => {
    await act(async () => {
      ui.render(createElement(Probe, { id }));
    });
  };

  beforeEach(() => {
    vi.useFakeTimers();
    FakeSocket.opened = [];
    vi.stubGlobal('WebSocket', FakeSocket);
    post.mockReset();
    post.mockResolvedValue({ data: { ticket: 'ticket-1' } });
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('opens with a ticket and keeps the API key out of the URL', async () => {
    await mount('inst-1');

    expect(post).toHaveBeenCalledOnce();
    expect(post.mock.calls[0][2]?.headers).toEqual({ apikey: API_KEY });
    expect(FakeSocket.opened).toHaveLength(1);
    const { url } = FakeSocket.opened[0];
    expect(url).toBe('ws://api.test/ws?ticket=ticket-1&instanceId=inst-1');
    expect(url).not.toContain(API_KEY);
  });

  it('leaves the instance out of the URL for all instances', async () => {
    await mount(ALL_INSTANCES);
    expect(FakeSocket.opened[0].url).toBe('ws://api.test/ws?ticket=ticket-1');
  });

  it('gets a new ticket for each reconnect', async () => {
    await mount('inst-1');
    post.mockResolvedValue({ data: { ticket: 'ticket-2' } });

    await act(async () => {
      FakeSocket.opened[0].onclose?.();
      await vi.advanceTimersByTimeAsync(1000);
    });

    expect(post).toHaveBeenCalledTimes(2);
    expect(FakeSocket.opened[1].url).toContain('ticket=ticket-2');
  });

  it('retries when a ticket cannot be fetched', async () => {
    post.mockRejectedValueOnce(new Error('offline'));
    await mount('inst-1');
    expect(FakeSocket.opened).toHaveLength(0);
    expect(status).toBe('connecting');

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });

    expect(FakeSocket.opened).toHaveLength(1);
  });

  it('does not open a socket once unmounted', async () => {
    let release: (value: unknown) => void = () => {};
    post.mockReturnValue(new Promise((resolve) => (release = resolve)));
    await mount('inst-1');

    await act(async () => {
      ui.root.unmount();
      release({ data: { ticket: 'late' } });
    });
    ui = mountUI();

    expect(FakeSocket.opened).toHaveLength(0);
  });

  it('shares one socket between subscribers of the same instance', async () => {
    const received: Array<[string, string]> = [];
    const Multi = ({ ids }: { ids: string[] }) => {
      useInstanceEvents(ids[0], (e) => received.push(['a', e.event]));
      useInstanceEvents(ids[1], (e) => received.push(['b', e.event]));
      return null;
    };
    await act(async () => {
      ui.render(createElement(Multi, { ids: ['inst-1', 'inst-1'] }));
    });

    expect(post).toHaveBeenCalledOnce();
    expect(FakeSocket.opened).toHaveLength(1);
    await act(async () => {
      const frame = JSON.stringify({
        queue: '',
        payload: JSON.stringify({ event: 'Message', instanceId: 'inst-1', data: {} }),
      });
      FakeSocket.opened[0].onmessage?.({ data: frame });
    });
    expect(received).toEqual([
      ['a', 'Message'],
      ['b', 'Message'],
    ]);
  });

  it('moves instance subscribers onto the all-instances socket and filters by instanceId', async () => {
    const received: Array<[string, string]> = [];
    const Multi = ({ ids }: { ids: string[] }) => {
      useInstanceEvents(ids[0], () => received.push(['all', 'Message']));
      useInstanceEvents(ids[1], () => received.push(['inst-1', 'Message']));
      return null;
    };
    await act(async () => {
      ui.render(createElement(Multi, { ids: [ALL_INSTANCES, 'inst-1'] }));
    });

    expect(post).toHaveBeenCalledOnce();
    expect(FakeSocket.opened).toHaveLength(1);
    expect(FakeSocket.opened[0].url).toBe('ws://api.test/ws?ticket=ticket-1');

    await act(async () => {
      for (const instanceId of ['inst-1', 'inst-2']) {
        const frame = JSON.stringify({
          queue: '',
          payload: JSON.stringify({ event: 'Message', instanceId, data: {} }),
        });
        FakeSocket.opened[0].onmessage?.({ data: frame });
      }
    });
    expect(received).toEqual([
      ['all', 'Message'],
      ['inst-1', 'Message'],
      ['all', 'Message'],
    ]);
  });

  it('falls back to a per-instance socket when the all-instances subscriber leaves', async () => {
    const Multi = ({ ids }: { ids: Array<string | undefined> }) => {
      useInstanceEvents(ids[0], () => {});
      useInstanceEvents(ids[1], () => {});
      return null;
    };
    await act(async () => {
      ui.render(createElement(Multi, { ids: [ALL_INSTANCES, 'inst-1'] }));
    });
    expect(FakeSocket.opened).toHaveLength(1);

    await act(async () => {
      ui.render(createElement(Multi, { ids: [undefined, 'inst-1'] }));
    });
    expect(FakeSocket.opened).toHaveLength(2);
    expect(FakeSocket.opened[1].url).toBe(
      'ws://api.test/ws?ticket=ticket-1&instanceId=inst-1'
    );
  });
});
