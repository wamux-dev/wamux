import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import * as messagesApi from '@/services/api/messages';
import ChatAvatar from './ChatAvatar';

vi.mock('@/services/api/messages', async (original) => ({
  ...(await original<typeof messagesApi>()),
  getAvatars: vi.fn(),
}));

const PIC = 'https://example.test/pic.jpg';

const flush = async () => {
  await act(async () => {
    if (vi.isFakeTimers()) {
      await vi.advanceTimersByTimeAsync(60);
    } else {
      await new Promise((resolve) => setTimeout(resolve, 80));
    }
  });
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
    vi.mocked(messagesApi.getAvatars).mockImplementation(async (_token, jids) =>
      jids.map((jid) => ({ jid, url: PIC }))
    );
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
    expect(messagesApi.getAvatars).toHaveBeenCalledWith(
      'tok',
      ['120363000000000001@g.us'],
      true
    );
    const img = ui.host.querySelector('img');
    expect(img?.getAttribute('src')).toBe(PIC);
  });

  it('renders the contact picture', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="5511999990001@s.whatsapp.net" token="tok" label="Ana" />);
    });
    await flush();
    expect(ui.host.querySelector('img')?.getAttribute('src')).toBe(PIC);
  });

  it('coalesces a list of rows into one batch request', async () => {
    await act(async () => {
      ui.render(
        <>
          <ChatAvatar jid="120363000000000011@g.us" token="tok" label="G1" />
          <ChatAvatar jid="5511999990011@s.whatsapp.net" token="tok" label="Ana" />
          <ChatAvatar jid="120363000000000012@g.us" token="tok" label="G2" />
        </>
      );
    });
    await flush();
    expect(messagesApi.getAvatars).toHaveBeenCalledTimes(1);
    expect(messagesApi.getAvatars).toHaveBeenCalledWith(
      'tok',
      [
        '120363000000000011@g.us',
        '5511999990011@s.whatsapp.net',
        '120363000000000012@g.us',
      ],
      true
    );
    expect(ui.host.querySelectorAll('img')).toHaveLength(3);
  });

  it('keeps the glyph for channels without fetching (endpoint cannot resolve them)', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="120363000000000002@newsletter" token="tok" label="News" />);
    });
    await flush();
    expect(messagesApi.getAvatars).not.toHaveBeenCalled();
    expect(ui.host.querySelector('img')).toBeNull();
  });

  it('uses a status glyph for status broadcasts without fetching an avatar', async () => {
    await act(async () => {
      ui.render(<ChatAvatar jid="status@broadcast" token="tok" label="Status updates" />);
    });
    await flush();
    expect(messagesApi.getAvatars).not.toHaveBeenCalled();
    expect(ui.host.querySelector('img')).toBeNull();
    expect(ui.host.querySelector('svg')).toBeTruthy();
  });

  it('retries after a whole-batch rate-limit rejection instead of caching the failure', async () => {
    vi.useFakeTimers();
    try {
      const { ApiError } = await import('@/services/api/client');
      vi.mocked(messagesApi.getAvatars).mockRejectedValueOnce(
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
      expect(messagesApi.getAvatars).toHaveBeenCalledTimes(2);
      expect(ui.host.querySelector('img')?.getAttribute('src')).toBe(PIC);
    } finally {
      vi.useRealTimers();
    }
  });

  it('retries a per-item rate_limited entry instead of caching it as no-picture', async () => {
    vi.mocked(messagesApi.getAvatars)
      .mockResolvedValueOnce([{ jid: '120363000000000013@g.us', error: 'rate_limited' }])
      .mockResolvedValue([{ jid: '120363000000000013@g.us', url: PIC }]);
    await act(async () => {
      ui.render(<ChatAvatar key="first" jid="120363000000000013@g.us" token="tok" label="Later" />);
    });
    await flush();
    // First mount: glyph, nothing cached.
    expect(ui.host.querySelector('img')).toBeNull();
    await act(async () => {
      ui.render(<ChatAvatar key="second" jid="120363000000000013@g.us" token="tok" label="Later" />);
    });
    await flush();
    expect(messagesApi.getAvatars).toHaveBeenCalledTimes(2);
    expect(ui.host.querySelector('img')?.getAttribute('src')).toBe(PIC);
  });

  it('falls back to the group glyph when the group has no picture', async () => {
    vi.mocked(messagesApi.getAvatars).mockResolvedValue([
      { jid: '120363000000000003@g.us' },
    ]);
    await act(async () => {
      ui.render(<ChatAvatar jid="120363000000000003@g.us" token="tok" label="No Pic" />);
    });
    await flush();
    expect(ui.host.querySelector('img')).toBeNull();
    expect(ui.host.querySelector('svg')).toBeTruthy();
  });

  it('pairs results by position when the echoed jid is normalized', async () => {
    vi.mocked(messagesApi.getAvatars).mockResolvedValue([
      { jid: '+5511999990021@s.whatsapp.net', url: PIC },
    ]);
    await act(async () => {
      ui.render(<ChatAvatar jid="5511999990021@s.whatsapp.net" token="tok" label="Echo" />);
    });
    await flush();
    expect(ui.host.querySelector('img')?.getAttribute('src')).toBe(PIC);
  });

  it('caches a definitive no-picture so a remount does not refetch', async () => {
    vi.mocked(messagesApi.getAvatars).mockResolvedValue([
      { jid: '120363000000000014@g.us' },
    ]);
    await act(async () => {
      ui.render(<ChatAvatar key="first" jid="120363000000000014@g.us" token="tok" label="No Pic" />);
    });
    await flush();
    await act(async () => {
      ui.render(<ChatAvatar key="second" jid="120363000000000014@g.us" token="tok" label="No Pic" />);
    });
    await flush();
    expect(messagesApi.getAvatars).toHaveBeenCalledTimes(1);
  });
});
