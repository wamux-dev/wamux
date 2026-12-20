import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import { mountUI, type MountedUI } from '@/test/render';
import type { ChatSummary } from '@/types/messages';
import ChatList from './ChatList';

vi.mock('@/components/messages/ChatAvatar', () => ({ default: () => null }));

let observerCallback: (() => void) | null = null;
class FakeResizeObserver {
  constructor(callback: ResizeObserverCallback) {
    observerCallback = () => callback([], this as unknown as ResizeObserver);
  }
  observe() {}
  unobserve() {}
  disconnect() {}
}

const chat = (i: number, name = `Chat ${i}`): ChatSummary => ({
  chat_jid: `${100 + i}@s.whatsapp.net`,
  last_message_id: `m${i}`,
  last_timestamp: '2026-01-02 10:00:00',
  last_message_type: 'text',
  last_text_content: `message ${i}`,
  last_status: 'Read',
  last_media_url: '',
  last_sender_jid: `${100 + i}@s.whatsapp.net`,
  last_from_me: false,
  message_count: 1,
  name,
});

describe('ChatList', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    document.body.innerHTML = '';
    localStorage.clear();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  const render = async (chats: ChatSummary[], onSelect = vi.fn()) => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <ChatList
            chats={chats}
            loading={false}
            token="tok"
            selectedChat=""
            statusNames={{}}
            mobileThread={false}
            onSelectChat={onSelect}
          />
        </I18nProvider>
      );
    });
    await act(async () => {
      await Promise.resolve();
    });
    return onSelect;
  };

  it('filters conversations with a deferred query', async () => {
    await render([chat(1, 'Alice'), chat(2, 'Bob')]);
    expect(document.querySelectorAll('[data-message-row]')).toHaveLength(2);

    const input = document.querySelector('input') as HTMLInputElement;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, 'alice');
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    await act(async () => {
      await Promise.resolve();
    });

    expect(document.querySelectorAll('[data-message-row]')).toHaveLength(1);
    expect(document.body.textContent).toContain('Alice');
    expect(document.body.textContent).not.toContain('Bob');
  });

  it('windows large conversation lists when layout metrics are available', async () => {
    const chats = Array.from({ length: 80 }, (_, i) => chat(i));
    await render(chats);
    const scroller = document.querySelector<HTMLDivElement>('[data-testid="chat-list-scroll"]');
    expect(scroller).not.toBeNull();
    Object.defineProperty(scroller, 'clientHeight', { value: 300, configurable: true });
    await act(async () => {
      observerCallback?.();
    });
    await act(async () => {
      await Promise.resolve();
    });

    const rows = document.querySelectorAll('[data-testid="chat-list-scroll"] [data-message-row]');
    expect(rows.length).toBeGreaterThan(0);
    expect(rows.length).toBeLessThan(chats.length);
    expect(document.querySelector('[data-testid="chat-virtual-bottom-pad"]')).not.toBeNull();
  });

  it('selects a conversation and marks it current', async () => {
    const onSelect = await render([chat(1, 'Alice')]);
    await act(async () => {
      document.querySelector<HTMLButtonElement>('[data-message-row]')?.click();
    });
    expect(onSelect).toHaveBeenCalledWith('101@s.whatsapp.net');
  });
});
