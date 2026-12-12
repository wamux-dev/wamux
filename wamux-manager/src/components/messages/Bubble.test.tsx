import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import type { HistoryMessage } from '@/types/messages';
import Bubble from './Bubble';

const stickerMessage = (extra: Partial<HistoryMessage>): HistoryMessage =>
  ({
    id: '1',
    message_id: 'MSG1',
    instance_id: 'inst-1',
    timestamp: '2026-12-12 18:00:00',
    status: 'Received',
    source: '5511999999999',
    chat_jid: '5511999999999@s.whatsapp.net',
    sender_jid: '5511999999999@s.whatsapp.net',
    message_type: 'sticker',
    text_content: '',
    media_url: 'https://example.com/sticker.webp',
    media_mimetype: 'image/webp',
    quoted_message_id: '',
    is_from_me: false,
    ...extra,
  }) as HistoryMessage;

describe('Bubble sticker with sound', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    localStorage.clear();
  });

  const render = async (message: HistoryMessage) => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <Bubble message={message} token="tok" mediaLocal showSender={false} />
        </I18nProvider>
      );
    });
  };

  it('plays the embedded clip under a sound sticker', async () => {
    await render(
      stickerMessage({
        audio_media_url: 'https://example.com/clip.ogg',
        audio_mimetype: 'audio/ogg',
      })
    );

    expect(document.querySelector('img')?.getAttribute('src')).toBe(
      'https://example.com/sticker.webp'
    );
    const audio = document.querySelector('audio');
    expect(audio?.getAttribute('src')).toBe('https://example.com/clip.ogg');
  });

  it('renders no audio player for a plain sticker', async () => {
    await render(stickerMessage({}));

    expect(document.querySelector('img')).toBeTruthy();
    expect(document.querySelector('audio')).toBeNull();
    expect(document.querySelector('[data-testid="sticker-sound-toggle"]')).toBeNull();
  });

  it('renders a sound sticker borderless with a speaker badge that toggles playback', async () => {
    const play = vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue(undefined);
    await render(
      stickerMessage({ audio_media_url: 'https://example.com/clip.ogg', audio_mimetype: 'audio/ogg' })
    );

    const bubble = document.querySelector('[data-message-id="MSG1"] > div');
    expect(bubble?.className).toContain('bg-transparent');
    expect(bubble?.className).not.toContain('bg-primary');
    expect(bubble?.className).not.toContain('bg-muted');

    const badge = document.querySelector<HTMLButtonElement>('[data-testid="sticker-sound-toggle"]');
    expect(badge).toBeTruthy();
    await act(async () => {
      badge?.click();
    });
    expect(play).toHaveBeenCalled();
    play.mockRestore();
  });

  it('shows reaction chips and sends the picked emoji (again to remove)', async () => {
    const onReact = vi.fn();
    await act(async () => {
      ui.render(
        <I18nProvider>
          <Bubble
            message={stickerMessage({})}
            token="tok"
            mediaLocal
            showSender={false}
            reactions={[
              { emoji: '👍', count: 2 },
              { emoji: '❤️', count: 1 },
            ]}
            myReaction="👍"
            onReact={onReact}
          />
        </I18nProvider>
      );
    });

    const chips = document.querySelector('[data-testid="reaction-chips"]');
    expect(chips?.textContent).toContain('👍2');
    expect(chips?.textContent).toContain('❤️');
    expect(chips?.className).toContain('-bottom-2.5');

    const toggle = document.querySelector<HTMLButtonElement>('[data-testid="reaction-toggle"]');
    expect(toggle).toBeTruthy();
    await act(async () => {
      toggle?.click();
    });

    const heart = [...document.querySelectorAll('button')].find((b) => b.textContent === '❤️');
    await act(async () => {
      heart?.click();
    });
    expect(onReact).toHaveBeenCalledWith('❤️');

    await act(async () => {
      toggle?.click();
    });
    const thumbsUp = [...document.querySelectorAll('button')].find((b) => b.textContent === '👍');
    await act(async () => {
      thumbsUp?.click();
    });
    expect(onReact).toHaveBeenCalledWith('');
  });

  it('opens the actions menu and fires reply/edit/delete', async () => {
    const onReply = vi.fn();
    const onEdit = vi.fn();
    const onDeleteRequest = vi.fn();
    await act(async () => {
      ui.render(
        <I18nProvider>
          <Bubble
            message={stickerMessage({ message_type: 'text', text_content: 'olá', is_from_me: true })}
            token="tok"
            mediaLocal
            showSender={false}
            onReact={vi.fn()}
            onReply={onReply}
            onEdit={onEdit}
            onDeleteRequest={onDeleteRequest}
          />
        </I18nProvider>
      );
    });

    const toggle = document.querySelector<HTMLButtonElement>('[data-testid="message-actions-toggle"]');
    expect(toggle).toBeTruthy();
    await act(async () => {
      toggle?.click();
    });

    // The menu must carry its own foreground token: items would otherwise
    // inherit the bubble's white-on-accent text onto the white popover.
    expect(document.querySelector('[role="menu"]')?.className).toContain('text-popover-foreground');

    const byLabel = (label: string) =>
      [...document.querySelectorAll('button')].find((b) => b.textContent?.includes(label));
    await act(async () => {
      byLabel('Responder')?.click();
    });
    expect(onReply).toHaveBeenCalledOnce();

    await act(async () => {
      toggle?.click();
    });
    await act(async () => {
      byLabel('Editar')?.click();
    });
    expect(onEdit).toHaveBeenCalledOnce();

    await act(async () => {
      toggle?.click();
    });
    await act(async () => {
      byLabel('Apagar para todos')?.click();
    });
    expect(onDeleteRequest).toHaveBeenCalledOnce();
  });
});
