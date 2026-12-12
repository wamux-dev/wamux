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
            reactions={['👍', '❤️']}
            myReaction="👍"
            onReact={onReact}
          />
        </I18nProvider>
      );
    });

    expect(document.body.textContent).toContain('👍');
    expect(document.body.textContent).toContain('❤️');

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
});
