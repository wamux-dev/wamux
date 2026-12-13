import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import * as messagesApi from '@/services/api/messages';
import ChatAvatar from './ChatAvatar';

vi.mock('@/services/api/messages', async (original) => ({
  ...(await original<typeof messagesApi>()),
  getAvatar: vi.fn(),
}));

const flush = async () => {
  await act(async () => {
    await Promise.resolve();
  });
  await act(async () => {
    await Promise.resolve();
  });
};

describe('ChatAvatar', () => {
  let ui: MountedUI;

  beforeEach(() => {
    ui = mountUI();
    vi.mocked(messagesApi.getAvatar).mockResolvedValue('https://example.test/pic.jpg');
  });

  afterEach(() => {
    ui.unmount();
    vi.clearAllMocks();
  });

  it('fetches and renders the group picture like a contact picture', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="120363000000000001@g.us" token="tok" label="My Group" />);
    });
    await flush();
    expect(messagesApi.getAvatar).toHaveBeenCalledWith('tok', '120363000000000001');
    const img = ui.host.querySelector('img');
    expect(img?.getAttribute('src')).toBe('https://example.test/pic.jpg');
  });

  it('renders the contact picture', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="5511999990001@s.whatsapp.net" token="tok" label="Ana" />);
    });
    await flush();
    expect(ui.host.querySelector('img')?.getAttribute('src')).toBe('https://example.test/pic.jpg');
  });

  it('keeps the glyph for channels without fetching (endpoint cannot resolve them)', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="120363000000000002@newsletter" token="tok" label="News" />);
    });
    await flush();
    expect(messagesApi.getAvatar).not.toHaveBeenCalled();
    expect(ui.host.querySelector('img')).toBeNull();
  });

  it('retries after a rate-limit rejection instead of caching the failure', async () => {
    vi.useFakeTimers();
    try {
      const { ApiError } = await import('@/services/api/client');
      vi.mocked(messagesApi.getAvatar).mockRejectedValueOnce(
        new ApiError('avatar rate limit exceeded; retry shortly', { code: 'AVATAR_RATE_LIMITED' })
      );
      await act(async () => {
        ui.render(<ChatAvatar jid="120363000000000009@g.us" token="tok" label="RL Group" />);
      });
      await flush();
      expect(ui.host.querySelector('img')).toBeNull();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(20000);
      });
      await flush();
      expect(messagesApi.getAvatar).toHaveBeenCalledTimes(2);
      expect(ui.host.querySelector('img')?.getAttribute('src')).toBe('https://example.test/pic.jpg');
    } finally {
      vi.useRealTimers();
    }
  });

  it('falls back to the group glyph when the group has no picture', async () => {
    vi.mocked(messagesApi.getAvatar).mockResolvedValue('');
    await act(async () => {
      ui.render(<ChatAvatar jid="120363000000000003@g.us" token="tok" label="No Pic" />);
    });
    await flush();
    expect(ui.host.querySelector('img')).toBeNull();
    expect(ui.host.querySelector('svg')).toBeTruthy();
  });
});
