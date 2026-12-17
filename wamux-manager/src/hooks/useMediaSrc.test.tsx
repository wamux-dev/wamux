import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { mountUI, type MountedUI } from '@/test/render';
import * as messagesApi from '@/services/api/messages';

import { clearMediaObjectUrlCache, useMediaSrc } from './useMediaSrc';

vi.mock('@/services/api/messages', async (original) => ({
  ...(await original<typeof messagesApi>()),
  fetchMediaObjectUrl: vi.fn(),
}));

function Probe({ mediaUrl }: { mediaUrl: string }) {
  const state = useMediaSrc(mediaUrl, 'token');
  return <div data-testid="probe" data-src={state.src} data-failed={String(state.failed)} />;
}

describe('useMediaSrc bounded cache', () => {
  let ui: MountedUI;
  let created = 0;
  let revoked: string[] = [];

  beforeEach(() => {
    created = 0;
    revoked = [];
    URL.revokeObjectURL = (url: string) => {
      revoked.push(url);
    };
    URL.createObjectURL = () => `blob:created-${++created}`;
    clearMediaObjectUrlCache();
    revoked = [];
    vi.mocked(messagesApi.fetchMediaObjectUrl)
      .mockReset()
      .mockImplementation(async () => `blob:fetched-${++created}`);
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    clearMediaObjectUrlCache();
    vi.restoreAllMocks();
  });

  const renderUrl = async (mediaUrl: string) => {
    await act(async () => {
      ui.render(<Probe mediaUrl={mediaUrl} />);
      await Promise.resolve();
      await Promise.resolve();
    });
  };

  it('reuses a cached blob URL after navigating away and back', async () => {
    await renderUrl('/chat/media/a');
    expect(ui.host.querySelector('[data-testid="probe"]')?.getAttribute('data-src')).toBe(
      'blob:fetched-1'
    );

    await renderUrl('/chat/media/b');
    await renderUrl('/chat/media/a');

    expect(messagesApi.fetchMediaObjectUrl).toHaveBeenCalledTimes(2);
    expect(ui.host.querySelector('[data-testid="probe"]')?.getAttribute('data-src')).toBe(
      'blob:fetched-1'
    );
    expect(revoked).toHaveLength(0);
  });

  it('evicts and revokes old blob URLs when the cache grows past its bound', async () => {
    for (let i = 0; i < 135; i += 1) {
      await renderUrl(`/chat/media/m${i}`);
    }

    // 135 stored entries with a cap of 128: at least 7 old URLs were revoked.
    expect(revoked.length).toBeGreaterThanOrEqual(7);
    expect(revoked[0]).toBe('blob:fetched-1');
  });
});
