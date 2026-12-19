import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as messagesApi from '@/services/api/messages';
import * as serverApi from '@/services/api/server';
import type { ChatSummary, HistoryMessage } from '@/types/messages';
import type { WsStatus } from '@/hooks/useInstanceEvents';
import { clearThreadCache } from '@/utils/threadCache';
import { clearQueuedSendsForTests } from '@/utils/sendQueue';
import Messages from './Messages';


const CHAT = '100@s.whatsapp.net';

const live = vi.hoisted(() => ({
  status: 'open' as WsStatus,
  websocketEnable: 'enabled',
  instances: null as null | Array<Record<string, unknown>>,
  onEvent: (() => {}) as (event: { event: string }) => void,
}));
const toastInfo = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());

vi.mock('@/hooks/useInstanceEvents', () => ({
  default: (_id: string, onEvent: (event: { event: string }) => void) => {
    live.onEvent = onEvent;
    return live.status;
  },
}));

vi.mock('@/hooks/useInstances', () => ({
  default: () => ({
    instances:
      live.instances ??
      [
        {
          id: 'inst',
          instanceName: 'One',
          owner: '',
          apikey: 'instance-token',
          connected: true,
          websocketEnable: live.websocketEnable,
        },
      ],
    isLoading: false,
    fetchInstances: () => Promise.resolve(),
  }),
}));

vi.mock('sonner', () => ({
  toast: { info: toastInfo, success: toastSuccess, error: toastError },
}));

vi.mock('@/services/api/messages', async (original) => ({
  ...(await original<typeof messagesApi>()),
  listChats: vi.fn(),
  getHistory: vi.fn(),
  searchHistory: vi.fn(),
  getSenderNames: vi.fn(),
  sendMedia: vi.fn(),
  sendText: vi.fn(),
  fetchMediaObjectUrl: vi.fn(),
  getMediaDownloadUrl: vi.fn(),
  recoverMessageMedia: vi.fn(),
  recoverChatMedia: vi.fn(),
  listMediaRecoveryJobs: vi.fn(),
  getHistoryContext: vi.fn(),
  getMediaGallery: vi.fn(),
  getContactInfo: vi.fn(),
  sendStatusText: vi.fn(),
  sendStatusMedia: vi.fn(),
  downloadChatMediaArchive: vi.fn(),
}));

vi.mock('@/services/api/server', async (original) => ({
  ...(await original<typeof serverApi>()),
  fetchServerStats: vi.fn(),
}));

const chat: ChatSummary = {
  chat_jid: CHAT,
  last_message_id: 'm2',
  last_text_content: 'second',
  last_message_type: 'text',
  last_timestamp: '2026-01-02 10:00:00',
  message_count: 2,
} as ChatSummary;

const row = (id: string, text: string, overrides: Partial<HistoryMessage> = {}): HistoryMessage =>
  ({
    id,
    message_id: id,
    timestamp: `2026-01-02 10:00:0${id.length % 10}`,
    status: 'Read',
    chat_jid: CHAT,
    sender_jid: CHAT,
    message_type: 'text',
    text_content: text,
    media_url: '',
    media_mimetype: '',
    quoted_message_id: '',
    is_from_me: false,
    ...overrides,
  }) as HistoryMessage;

// A file of any size without allocating it.
const bigFile = (name: string, type: string, size: number) => {
  const file = new File(['x'], name, { type });
  Object.defineProperty(file, 'size', { value: size });
  return file;
};

const flush = async (ms = 0) => {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
};

const button = (name: string) =>
  [...document.querySelectorAll('button')].find(
    (b) => b.textContent?.includes(name) || b.getAttribute('aria-label') === name
  ) as HTMLButtonElement;

const typeInto = async (input: HTMLInputElement, value: string) => {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
};

describe('Messages page', () => {
  let ui: MountedUI;

  const openChat = async () => {
    const entry = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('100')
    );
    await act(async () => entry?.click());
    await flush();
  };

  const attach = async (file: File) => {
    const input = document.querySelector<HTMLInputElement>('input[type="file"]');
    Object.defineProperty(input, 'files', { value: [file], configurable: true });
    await act(async () => input?.dispatchEvent(new Event('change', { bubbles: true })));
    await flush();
  };

  const search = async (text: string) => {
    await act(async () => button('Buscar nesta conversa').click());
    const input = document.querySelector<HTMLInputElement>(
      'input[aria-label="Buscar nesta conversa"]'
    );
    await typeInto(input as HTMLInputElement, text);
    await flush(350); // The debounce, which starts the query.
    await flush();
  };

  beforeEach(async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        observe() {}
        disconnect() {}
        unobserve() {}
      }
    );
    vi.stubGlobal('CSS', { escape: (value: string) => value });
    Element.prototype.scrollIntoView = vi.fn();
    localStorage.setItem('wamux-lang', 'pt');
    live.status = 'open';
    live.websocketEnable = 'enabled';
    live.instances = null;
    toastInfo.mockClear();
    toastSuccess.mockClear();
    toastError.mockClear();
    vi.mocked(messagesApi.sendMedia).mockReset();
    vi.mocked(messagesApi.sendText).mockReset().mockResolvedValue({});
    vi.mocked(messagesApi.fetchMediaObjectUrl).mockReset().mockResolvedValue('blob:x');
    vi.mocked(messagesApi.getMediaDownloadUrl).mockReset();
    vi.mocked(messagesApi.recoverMessageMedia)
      .mockReset()
      .mockResolvedValue({ status: 'recovered' });
    vi.mocked(messagesApi.recoverChatMedia)
      .mockReset()
      .mockResolvedValue({ status: 'recovered', total: 0, recovered: 0, pending: 0 });
    vi.mocked(messagesApi.listMediaRecoveryJobs).mockReset().mockResolvedValue([]);
    vi.mocked(messagesApi.getHistoryContext).mockReset().mockResolvedValue({
      messages: [],
      hasOlder: false,
      hasNewer: false,
      targetMessageId: '',
    });
    vi.mocked(messagesApi.getMediaGallery)
      .mockReset()
      .mockResolvedValue({ messages: [], hasMore: false });
    vi.mocked(messagesApi.getContactInfo).mockReset().mockResolvedValue({
      jid: '5511888888888@s.whatsapp.net',
      chat_jid: '5511888888888@s.whatsapp.net',
      name: 'Ana',
      phone: '5511888888888',
      number: '5511888888888',
    });
    vi.mocked(messagesApi.sendStatusText).mockReset().mockResolvedValue({});
    vi.mocked(messagesApi.sendStatusMedia).mockReset().mockResolvedValue({});
    vi.mocked(messagesApi.downloadChatMediaArchive)
      .mockReset()
      .mockResolvedValue(new Blob(['zip'], { type: 'application/zip' }));
    vi.mocked(serverApi.fetchServerStats).mockReset().mockResolvedValue({ system: {}, messages: {} });
    vi.mocked(messagesApi.listChats).mockReset().mockResolvedValue([chat]);
    vi.mocked(messagesApi.getHistory)
      .mockReset()
      .mockResolvedValue([row('m2', 'second'), row('m1', 'first')]);
    vi.mocked(messagesApi.searchHistory).mockReset().mockResolvedValue([]);
    vi.mocked(messagesApi.getSenderNames).mockReset().mockResolvedValue({});

    ui = mountUI();
  });

  const render = async (path = '/') => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    await act(async () => {
      ui.render(
        <QueryClientProvider client={client}>
          <I18nProvider>
            <MemoryRouter initialEntries={[path]}>
              <Messages />
            </MemoryRouter>
          </I18nProvider>
        </QueryClientProvider>
      );
    });
    await flush();
  };

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    document.body.innerHTML = '';
    clearThreadCache();
    clearQueuedSendsForTests();
    localStorage.clear();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('offers a way to connect when nothing is connected', async () => {
    live.instances = [];
    await render();

    expect(document.body.textContent).toContain('Nenhuma instância conectada');
    expect(document.querySelector('a')?.getAttribute('href')).toBe('/manager/instances');
    expect(document.body.textContent).toContain('Conectar uma instância');
  });

  it('shows the contact name with the number underneath', async () => {
    vi.mocked(messagesApi.listChats).mockResolvedValue([{ ...chat, name: 'Ana' }]);
    await render();

    expect(document.body.textContent).toContain('Ana');
    expect(document.body.textContent).toContain('100');
    expect(document.body.textContent).not.toContain(CHAT);
  });

  it('keeps a raw JID out of an unnamed chat title', async () => {
    await render();

    expect(document.body.textContent).toContain('Contato');
    expect(document.body.textContent).toContain('100');
    expect(document.body.textContent).not.toContain(CHAT);
  });

  it('opens the instance named in the URL', async () => {
    live.instances = [
      {
        id: 'a',
        instanceName: 'Alpha',
        owner: '',
        apikey: 'token-a',
        connected: true,
        websocketEnable: 'enabled',
      },
      {
        id: 'b',
        instanceName: 'Beta',
        owner: '',
        apikey: 'token-b',
        connected: true,
        websocketEnable: 'enabled',
      },
    ];
    await render('/manager/messages?instance=b');

    expect(document.querySelector('select')?.value).toBe('b');
    expect(messagesApi.listChats).toHaveBeenCalledWith('token-b');
  });

  it('explains a disabled history in plain language', async () => {
    vi.mocked(serverApi.fetchServerStats).mockResolvedValue({
      system: {},
      messages: {},
      storage: { historyEnabled: false, mediaLocal: true },
    } as Awaited<ReturnType<typeof serverApi.fetchServerStats>>);
    await render();

    const summary = [...document.querySelectorAll('p')].find((p) =>
      p.textContent?.includes('não ficam salvas')
    );
    expect(summary?.textContent).not.toContain('DATABASE_SAVE_MESSAGES');
    expect(document.querySelector('details')?.textContent).toContain('DATABASE_SAVE_MESSAGES');
  });

  it('lists conversations and opens a thread', async () => {
    await render();
    await openChat();

    expect(messagesApi.getHistory).toHaveBeenCalledWith('instance-token', CHAT, 50, undefined);
    expect(document.body.textContent).toContain('first');
    expect(document.body.textContent).toContain('second');
  });

  it('shows pinned, archived and muted chat state', async () => {
    vi.mocked(messagesApi.listChats).mockResolvedValue([
      { ...chat, pinned: true, archived: true, muted_until: -1 },
    ]);
    await render();

    const state = document.querySelector('[data-chat-state]');
    expect(state?.getAttribute('data-chat-state')).toBe('pinned archived muted');
  });

  it('shows an edit as the new text of the original message', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('edit-row', 'corrected', { message_type: 'edit', quoted_message_id: 'm1' }),
      row('m1', 'typo'),
    ]);
    await render();
    await openChat();

    expect(document.body.textContent).toContain('corrected');
    expect(document.body.textContent).not.toContain('typo');
    expect(document.querySelectorAll('[data-message-id]')).toHaveLength(1);
  });

  it('does not apply an edit from a different author', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('edit-row', 'forged text', {
        message_type: 'edit',
        quoted_message_id: 'm1',
        sender_jid: '999@s.whatsapp.net',
      }),
      row('m1', 'original text'),
    ]);
    await render();
    await openChat();

    expect(document.body.textContent).toContain('original text');
    expect(document.body.textContent).not.toContain('forged text');
  });

  it('renders album items as one group in album order', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('a2', 'second album item', { album_id: 'alb-1', album_index: 1 }),
      row('a1', 'first album item', { album_id: 'alb-1', album_index: 0 }),
    ]);
    await render();
    await openChat();

    const groups = document.querySelectorAll('[data-album-id="alb-1"]');
    expect(groups).toHaveLength(1);
    const items = groups[0].querySelectorAll('[data-message-id]');
    expect(items).toHaveLength(2);
    expect(items[0].getAttribute('data-message-id')).toBe('a1');
    expect(items[1].getAttribute('data-message-id')).toBe('a2');
  });

  it.each([
    ['pt', 'jan'],
    ['en', 'Jan'],
  ])('shows dates in the chosen language: %s', async (lang, month) => {
    localStorage.setItem('wamux-lang', lang);
    await render();
    await openChat();

    expect(document.body.textContent).toContain(month);
    expect(document.body.textContent).toContain('2026');
    if (lang === 'en') expect(document.body.textContent).toMatch(/\d{1,2}:\d{2}\s[AP]M/);
  });

  it('polls when the instance publishes no events, even with the socket open', async () => {
    live.websocketEnable = 'disabled';
    await render();
    await openChat();
    vi.mocked(messagesApi.listChats).mockClear();
    vi.mocked(messagesApi.getHistory).mockClear();

    await flush(16_000);

    expect(messagesApi.listChats).toHaveBeenCalled();
    expect(messagesApi.getHistory).toHaveBeenCalled();
  });

  it('polls while the socket is down', async () => {
    live.status = 'connecting';
    await render();
    vi.mocked(messagesApi.listChats).mockClear();

    await flush(16_000);

    expect(messagesApi.listChats).toHaveBeenCalled();
  });

  it('does not poll with live events', async () => {
    await render();
    await openChat();
    vi.mocked(messagesApi.listChats).mockClear();
    vi.mocked(messagesApi.getHistory).mockClear();

    await flush(60_000);

    expect(messagesApi.listChats).not.toHaveBeenCalled();
    expect(messagesApi.getHistory).not.toHaveBeenCalled();
  });

  it('searches the open conversation, highlighting the match', async () => {
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([row('m1', 'first hit')]);
    await render();
    await openChat();
    await search('hit');

    expect(messagesApi.searchHistory).toHaveBeenCalledWith(
      'instance-token',
      CHAT,
      'hit',
      30,
      undefined
    );
    expect(document.querySelector('mark')?.textContent).toBe('hit');
  });

  it('does not search a single character', async () => {
    await render();
    await openChat();
    await search('h');

    expect(messagesApi.searchHistory).not.toHaveBeenCalled();
  });

  it('says so when nothing matches', async () => {
    await render();
    await openChat();
    await search('nothing');

    expect(document.body.textContent).toContain('Nenhuma mensagem encontrada.');
  });

  it('opens a deep hit instantly with a server context window instead of paging back to it', async () => {
    const full = Array.from({ length: 50 }, (_, i) => row(`p${i}`, `row ${i}`));
    vi.mocked(messagesApi.getHistory).mockReset().mockResolvedValue(full);
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([
      row('old', 'older hit', { timestamp: '2025-01-01 10:00:00' }),
    ]);
    vi.mocked(messagesApi.getHistoryContext).mockResolvedValue({
      messages: [
        row('m2', 'second', { timestamp: '2026-01-02 10:00:02' }),
        row('old', 'older hit', { timestamp: '2025-01-01 10:00:00' }),
      ],
      hasOlder: false,
      hasNewer: true,
      targetMessageId: 'old',
    });
    await render();
    await openChat();
    await search('older');

    await act(async () => document.querySelector('mark')?.closest('button')?.click());
    await flush();

    expect(messagesApi.getHistory).toHaveBeenCalledTimes(1);
    expect(messagesApi.getHistoryContext).toHaveBeenCalledWith(
      'instance-token',
      CHAT,
      'old',
      50
    );
    expect(document.querySelector('[data-testid="jump-context-banner"]')).not.toBeNull();
    const bubble = document.querySelector('[data-message-id="old"]');
    expect(bubble?.querySelector('.ring-2')).not.toBeNull();
    expect(Element.prototype.scrollIntoView).toHaveBeenCalled();

    await flush(3000);
    expect(bubble?.querySelector('.ring-2')).toBeNull();
  });

  it('refreshes only the newest page on a live event while a jump context is open, then returns to latest', async () => {
    const full = Array.from({ length: 50 }, (_, i) => row(`p${i}`, `row ${i}`));
    vi.mocked(messagesApi.getHistory)
      .mockReset()
      .mockResolvedValueOnce(full)
      .mockResolvedValue([row('new', 'just arrived', { timestamp: '2027-01-01 10:00:00' }), ...full]);
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([
      row('old', 'older hit', { timestamp: '2025-01-01 10:00:00' }),
    ]);
    vi.mocked(messagesApi.getHistoryContext).mockResolvedValue({
      messages: [row('old', 'older hit', { timestamp: '2025-01-01 10:00:00' })],
      hasOlder: false,
      hasNewer: false,
      targetMessageId: 'old',
    });
    await render();
    await openChat();
    await search('older');
    await act(async () => document.querySelector('mark')?.closest('button')?.click());
    await flush();
    expect(document.querySelector('[data-message-id="old"]')).not.toBeNull();
    vi.mocked(messagesApi.getHistory).mockClear();

    await act(async () => live.onEvent({ event: 'Message' }));
    await flush(1000);

    expect(messagesApi.getHistory).toHaveBeenCalledTimes(1);
    expect(messagesApi.getHistory).toHaveBeenCalledWith('instance-token', CHAT, 50);
    expect(document.querySelector('[data-testid="jump-context-banner"]')).not.toBeNull();
    await act(async () => button('Voltar para as mais recentes').click());
    await flush();
    expect(document.querySelector('[data-message-id="new"]')).not.toBeNull();
  });

  it('folds a live text message and receipt into the open thread without refetching history', async () => {
    await render();
    await openChat();
    vi.mocked(messagesApi.getHistory).mockClear();
    vi.mocked(messagesApi.listChats).mockClear();
    const send = live.onEvent as (event: unknown) => void;

    await act(async () =>
      send({
        event: 'Message',
        data: {
          Info: {
            ID: 'm9',
            Chat: CHAT,
            Sender: CHAT,
            IsFromMe: false,
            Timestamp: '2026-01-02T10:05:00Z',
          },
          Message: { conversation: 'live text' },
        },
        raw: { event: 'Message', instanceId: 'inst' },
      })
    );
    await flush(1000);
    expect(document.body.textContent).toContain('live text');
    expect(messagesApi.getHistory).not.toHaveBeenCalled();
    expect(messagesApi.listChats).not.toHaveBeenCalled();

    await act(async () =>
      send({
        event: 'Receipt',
        data: { MessageIDs: ['m9'], Type: 'delivered' },
        raw: { event: 'Receipt', instanceId: 'inst', state: 'Delivered' },
      })
    );
    await flush(1000);
    expect(messagesApi.getHistory).not.toHaveBeenCalled();
    expect(messagesApi.listChats).not.toHaveBeenCalled();
  });

  it('opens the original when the hit is an edit', async () => {
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([
      row('edit-row', 'new text', { message_type: 'edit', quoted_message_id: 'm1' }),
    ]);
    await render();
    await openChat();
    await search('new');

    await act(async () => document.querySelector('mark')?.closest('button')?.click());
    await flush();

    expect(document.querySelector('[data-message-id="m1"] .ring-2')).not.toBeNull();
  });

  it('explains when a hit context cannot be found', async () => {
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([row('ancient', 'ancient hit')]);
    vi.mocked(messagesApi.getHistoryContext).mockRejectedValue(new Error('not found'));
    await render();
    await openChat();
    await search('ancient');

    await act(async () => document.querySelector('mark')?.closest('button')?.click());
    await flush();

    expect(toastInfo).toHaveBeenCalledOnce();
    expect(document.querySelector('[data-testid="jump-context-banner"]')).toBeNull();
  });

  it.each([
    ['a large MP4 stays a video', 'clip.mp4', 'video/mp4', 'video'],
    ['a large MKV goes as a document', 'clip.mkv', 'video/x-matroska', 'document'],
    ['a large image goes as a document', 'scan.png', 'image/png', 'document'],
  ])('%s', async (_, name, type, kind) => {
    vi.mocked(messagesApi.sendMedia).mockResolvedValue({});
    await render();
    await openChat();
    await attach(bigFile(name, type, 100 * 1024 * 1024));

    await act(async () => button('Enviar').click());
    await flush();

    expect(vi.mocked(messagesApi.sendMedia).mock.calls[0][1].type).toBe(kind);
  });

  it('refuses a file over the server limit before uploading it', async () => {
    vi.mocked(serverApi.fetchServerStats).mockResolvedValue({
      system: {},
      messages: {},
      storage: { maxUploadBytes: 1024 * 1024 },
    });
    await render();
    await openChat();
    await attach(bigFile('big.bin', 'application/zip', 2 * 1024 * 1024));

    await act(async () => button('Enviar').click());
    await flush();

    expect(messagesApi.sendMedia).not.toHaveBeenCalled();
    expect(toastError).toHaveBeenCalledWith('Este arquivo passa do limite de 1.0 MB.');
  });

  const fileRow = (overrides: Partial<HistoryMessage> = {}) =>
    row('doc', '', {
      message_type: 'document',
      media_url: '/chat/media/doc',
      media_mimetype: 'application/pdf',
      file_name: 'report.final.pdf',
      file_size: 2 * 1024 * 1024,
      ...overrides,
    });

  it('shows a file with its name, type, size and a download button', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow()]);
    await render();
    await openChat();

    expect(document.body.textContent).toContain('report.final.pdf');
    expect(document.body.textContent).toContain('PDF · 2.0 MB');
    expect(document.querySelector('[aria-label="Baixar report.final.pdf"]')).not.toBeNull();
  });

  // A 1.9 GB document must not reach the browser just because its chat was opened.
  it('does not fetch a file until it is downloaded', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      fileRow(),
      row('big', '', {
        message_type: 'video',
        media_url: '/chat/media/big',
        media_mimetype: 'video/mp4',
        file_size: 500 * 1024 * 1024,
      }),
    ]);
    await render();
    await openChat();

    expect(messagesApi.fetchMediaObjectUrl).not.toHaveBeenCalled();
  });

  it('downloads through a link the browser can open', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow()]);
    vi.mocked(messagesApi.getMediaDownloadUrl).mockResolvedValue('http://api.test/download/doc?sig=x');
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    await render();
    await openChat();

    await act(async () =>
      document.querySelector<HTMLButtonElement>('[aria-label="Baixar report.final.pdf"]')?.click()
    );
    await flush();

    expect(messagesApi.getMediaDownloadUrl).toHaveBeenCalledWith('instance-token', expect.anything());
    expect(click).toHaveBeenCalledOnce();
    click.mockRestore();
  });

  it('explains a failed download', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow()]);
    vi.mocked(messagesApi.getMediaDownloadUrl).mockRejectedValue(new Error('gone'));
    await render();
    await openChat();

    await act(async () =>
      document.querySelector<HTMLButtonElement>('[aria-label="Baixar report.final.pdf"]')?.click()
    );
    await flush();

    expect(toastError).toHaveBeenCalledWith('Não foi possível baixar o arquivo.');
  });

  it('offers to recover a file that was not stored', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow({ media_url: '' })]);
    await render();
    await openChat();

    expect(document.body.textContent).toContain('report.final.pdf');
    const recoverButton = document.querySelector<HTMLButtonElement>('[aria-label="Obter arquivo"]');
    expect(recoverButton).not.toBeNull();
    expect(document.querySelector('[aria-label="Baixar report.final.pdf"]')).toBeNull();

    await act(async () => recoverButton?.click());
    await flush();

    expect(messagesApi.recoverMessageMedia).toHaveBeenCalledWith('instance-token', 'doc');
    expect(messagesApi.getHistory).toHaveBeenCalled();
    expect(toastSuccess).toHaveBeenCalledWith('Arquivo recuperado.');
  });

  it('offers to recover missing media placeholders instead of only showing the type', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('vid', '', {
        message_type: 'video',
        media_url: '',
        media_mimetype: '',
      }),
    ]);
    await render();
    await openChat();

    const bubble = document.querySelector('[data-message-id="vid"]');
    expect(bubble?.textContent).toContain('[video]');
    const recoverButton = bubble?.querySelector<HTMLButtonElement>('[title="Obter arquivo"]');
    expect(recoverButton).not.toBeNull();

    await act(async () => recoverButton?.click());
    await flush();

    expect(messagesApi.recoverMessageMedia).toHaveBeenCalledWith('instance-token', 'vid');
  });

  it('recovers all missing attachments in a conversation with one batch action and polls job progress', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('vid', '', { message_type: 'video', media_url: '', media_state: 'needs_history_sync' }),
      row('img', '', { message_type: 'image', media_url: '', media_state: 'needs_history_sync' }),
    ]);
    vi.mocked(messagesApi.recoverChatMedia).mockResolvedValue({
      status: 'pending',
      job_id: 'job-1',
      total: 2,
      recovered: 0,
      pending: 2,
    });
    await render();
    await openChat();

    const recover = button('Recuperar mídias ausentes');
    expect(recover).toBeTruthy();
    vi.mocked(messagesApi.getHistory).mockClear();
    await act(async () => recover.click());
    await flush();

    expect(messagesApi.recoverChatMedia).toHaveBeenCalledWith('instance-token', CHAT, 50);
    expect(document.querySelector('[data-testid="media-recovery-progress"]')).not.toBeNull();

    vi.mocked(messagesApi.listMediaRecoveryJobs).mockResolvedValue([
      {
        job_id: 'job-1',
        chat_jid: CHAT,
        status: 'recovered',
        total: 2,
        recovered: 2,
        pending: 0,
        unavailable: 0,
        errors: 0,
        started_at: '2026-01-02T10:00:00Z',
        updated_at: '2026-01-02T10:00:02Z',
      },
    ]);
    await flush(1200);
    expect(messagesApi.listMediaRecoveryJobs).toHaveBeenCalled();
    expect(messagesApi.getHistory).toHaveBeenCalled();
    expect(toastInfo).toHaveBeenCalledWith(
      'Mídias: 2 recuperada(s), 0 pendente(s), 0 indisponível(is).'
    );
  });

  it('queues an offline text send visibly and retries it on demand', async () => {
    vi.mocked(messagesApi.sendText).mockRejectedValueOnce({
      code: 'ERR_NETWORK',
      isAxiosError: true,
      message: 'Network Error',
    });
    await render();
    await openChat();
    const input = document.querySelector<HTMLInputElement>(
      'input[placeholder="Digite uma mensagem…"]'
    ) as HTMLInputElement;
    await typeInto(input, 'mensagem offline');
    await act(async () => button('Enviar').click());
    await flush();

    expect(toastInfo).toHaveBeenCalledWith(
      'Sem conexão: mensagem na fila para reenvio.'
    );
    const queue = document.querySelector('[data-testid="send-queue"]');
    expect(queue?.textContent).toContain('Fila de envio (1)');
    expect(queue?.textContent).toContain('mensagem offline');

    await act(async () => button('Tentar novamente').click());
    await flush();
    expect(messagesApi.sendText).toHaveBeenCalledTimes(2);
    expect(document.querySelector('[data-testid="send-queue"]')).toBeNull();
  });

  it('shares message text through the action menu', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    await render();
    await openChat();
    const toggle = document.querySelector<HTMLButtonElement>(
      '[data-testid="message-actions-toggle"]'
    );
    expect(toggle).not.toBeNull();
    await act(async () => toggle?.click());
    const share = [...document.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')].find(
      (item) => item.textContent?.includes('Compartilhar')
    );
    expect(share).toBeTruthy();
    await act(async () => share?.click());
    await flush();
    expect(writeText).toHaveBeenCalledWith('first');
    expect(toastSuccess).toHaveBeenCalledWith('Conteúdo copiado para compartilhar.');
  });

  it('shows the media archive download action in the gallery and retries a missing item', async () => {
    vi.mocked(messagesApi.getMediaGallery).mockResolvedValue({
      messages: [
        row('missing-img', '', {
          message_type: 'image',
          media_url: '',
          media_state: 'needs_history_sync',
        }),
      ],
      hasMore: false,
    });
    vi.mocked(messagesApi.recoverMessageMedia).mockResolvedValue({
      status: 'recovered',
      media_url: '/chat/media/missing-img',
      media_mimetype: 'image/jpeg',
    });
    const createObjectUrl = vi.fn(() => 'blob:archive');
    const revoke = vi.fn();
    URL.createObjectURL = createObjectUrl;
    URL.revokeObjectURL = revoke;
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    await render();
    await openChat();

    await act(async () => button('Mídia da conversa').click());
    await flush();

    const stateFilter = document.querySelector<HTMLSelectElement>(
      'select[aria-label="Filtrar por estado da mídia"]'
    );
    expect(stateFilter).not.toBeNull();
    await act(async () => {
      if (stateFilter) {
        stateFilter.value = 'missing';
        stateFilter.dispatchEvent(new Event('change', { bubbles: true }));
      }
    });
    await flush();
    expect(messagesApi.getMediaGallery).toHaveBeenLastCalledWith(
      'instance-token',
      CHAT,
      expect.objectContaining({ state: 'missing' })
    );
    await act(async () => button('Baixar arquivo .zip').click());
    await flush();
    expect(messagesApi.downloadChatMediaArchive).toHaveBeenCalledWith('instance-token', CHAT);
    expect(click).toHaveBeenCalled();

    const missingTile = document.querySelector<HTMLButtonElement>(
      '[aria-label="Obter arquivo"]'
    );
    expect(missingTile).not.toBeNull();
    await act(async () => missingTile?.click());
    await flush();
    expect(messagesApi.recoverMessageMedia).toHaveBeenCalledWith('instance-token', 'missing-img');
    click.mockRestore();
  });

  it('windows long loaded threads and reveals earlier loaded messages on demand', async () => {
    const rows = Array.from({ length: 200 }, (_, i) =>
      row(`w${String(i).padStart(3, '0')}`, `message ${i}`, {
        timestamp: `2026-01-01 ${String(Math.floor(i / 60)).padStart(2, '0')}:${String(
          i % 60
        ).padStart(2, '0')}:00`,
      })
    ).reverse();
    vi.mocked(messagesApi.getHistory).mockResolvedValue(rows);
    await render();
    await openChat();

    expect(document.querySelectorAll('[data-message-id]')).toHaveLength(120);
    const showEarlier = button('Mostrar 80 mensagens anteriores já carregadas');
    expect(showEarlier).toBeTruthy();
    await act(async () => showEarlier.click());
    await flush();
    expect(document.querySelectorAll('[data-message-id]')).toHaveLength(200);
  });

  it('shows resolved quoted sender names in groups and opens the contact sidebar', async () => {
    const GROUP = '120363000000000000@g.us';
    const MARIA = '5511999990000@s.whatsapp.net';
    vi.mocked(messagesApi.listChats).mockResolvedValue([
      { ...chat, chat_jid: GROUP, name: 'Grupo Teste', last_text_content: 'resposta' },
    ]);
    vi.mocked(messagesApi.getSenderNames).mockResolvedValue({
      '551100000001': 'João',
      '5511999990000': 'Maria Silva',
    });
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('quote', 'resposta', {
        chat_jid: GROUP,
        sender_jid: '551100000001@s.whatsapp.net',
        quoted_message_id: 'orig',
        timestamp: '2026-01-02 10:00:05',
      }),
      row('orig', 'mensagem original', {
        chat_jid: GROUP,
        sender_jid: MARIA,
        timestamp: '2026-01-02 10:00:02',
      }),
    ]);
    vi.mocked(messagesApi.getContactInfo).mockResolvedValue({
      jid: MARIA,
      chat_jid: MARIA,
      name: 'Maria Silva',
      phone: '5511999990000',
      number: '5511999990000',
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    await render();
    await act(async () => button('Grupo Teste').click());
    await flush();

    expect(messagesApi.getSenderNames).toHaveBeenCalledWith('instance-token', GROUP);
    const quoteBubble = document.querySelector('[data-message-id="quote"]');
    expect(quoteBubble?.textContent).toContain('Maria Silva');
    expect(quoteBubble?.textContent).not.toContain('5511999990000');
    // Group sender label (João) is clickable too.
    expect(
      [...(quoteBubble?.querySelectorAll('button') ?? [])].some((b) =>
        b.textContent?.includes('João')
      )
    ).toBe(true);

    const quotedNameButton = [...(quoteBubble?.querySelectorAll('button') ?? [])].find(
      (b) => b.textContent?.includes('Maria Silva')
    ) as HTMLButtonElement;
    expect(quotedNameButton).toBeTruthy();
    await act(async () => quotedNameButton.click());
    await flush();
    expect(messagesApi.getContactInfo).toHaveBeenCalledWith('instance-token', MARIA);
    const sidebar = document.querySelector('[data-testid="contact-info-sidebar"]');
    expect(sidebar?.textContent).toContain('Informações do contato');
    expect(sidebar?.textContent).toContain('Maria Silva');
    expect(sidebar?.textContent).toContain('5511999990000');
    // The panel is scoped to the chat area on the right, shrinks the chat on
    // wide screens and keeps the conversation visible while open.
    const chatSection = sidebar?.closest('section');
    expect(chatSection).not.toBeNull();
    expect(chatSection?.className).toContain('sm:pr-80');
    expect(sidebar?.className).toContain('right-0');
    expect(document.querySelector('[data-testid="contact-info-overlay"]')).toBeNull();
    expect(document.querySelector('[data-message-id="quote"]')).not.toBeNull();

    await act(async () => button('Copiar número').click());
    expect(writeText).toHaveBeenCalledWith('5511999990000');
    await act(async () => button('Abrir conversa').click());
    await flush();
    expect(messagesApi.getHistory).toHaveBeenCalledWith(
      'instance-token',
      MARIA,
      50,
      undefined
    );
    expect(document.querySelector('[data-testid="contact-info-sidebar"]')).toBeNull();
  });

  it('streams live messages into a jump context and loads older/newer around the hit', async () => {
    const full = Array.from({ length: 50 }, (_, i) => row(`p${i}`, `row ${i}`));
    const hit = row('old', 'older hit', { timestamp: '2025-01-01 10:00:00' });
    const older = row('older-2', 'even older', { timestamp: '2025-01-01 09:00:00' });
    const newer = row('newer-2', 'just after hit', { timestamp: '2025-01-01 11:00:00' });
    vi.mocked(messagesApi.getHistory).mockReset().mockResolvedValue(full);
    vi.mocked(messagesApi.searchHistory).mockResolvedValue([hit]);
    vi.mocked(messagesApi.getHistoryContext)
      .mockReset()
      .mockResolvedValueOnce({
        messages: [hit],
        hasOlder: true,
        hasNewer: true,
        targetMessageId: 'old',
      })
      .mockResolvedValueOnce({
        messages: [older],
        hasOlder: false,
        hasNewer: false,
        targetMessageId: 'old',
      })
      .mockResolvedValueOnce({
        messages: [newer],
        hasOlder: false,
        hasNewer: false,
        targetMessageId: 'old',
      });
    await render();
    await openChat();
    await search('older');
    await act(async () => document.querySelector('mark')?.closest('button')?.click());
    await flush();

    expect(messagesApi.getHistoryContext).toHaveBeenCalledWith(
      'instance-token',
      CHAT,
      'old',
      50
    );
    await act(async () => button('Carregar antigas').click());
    await flush();
    expect(messagesApi.getHistoryContext).toHaveBeenCalledWith(
      'instance-token',
      CHAT,
      'old',
      50,
      'older'
    );
    expect(document.querySelector('[data-message-id="older-2"]')).not.toBeNull();
    await act(async () => button('Carregar recentes').click());
    await flush();
    expect(messagesApi.getHistoryContext).toHaveBeenCalledWith(
      'instance-token',
      CHAT,
      'old',
      50,
      'newer'
    );
    expect(document.querySelector('[data-message-id="newer-2"]')).not.toBeNull();

    // A live event refreshes the newest page; the unseen message streams into
    // the open context instead of being hidden behind the banner.
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('live-new', 'chegou agora', { timestamp: '2027-01-01 10:00:00' }),
      ...full,
    ]);
    await act(async () => live.onEvent({ event: 'Message' }));
    await flush(1000);
    expect(document.querySelector('[data-testid="jump-context-banner"]')).not.toBeNull();
    expect(document.querySelector('[data-message-id="live-new"]')).not.toBeNull();
  });

  it('paginates and filters the media gallery server-side', async () => {
    vi.mocked(messagesApi.getMediaGallery)
      .mockReset()
      .mockResolvedValueOnce({
        messages: [
          row('img-1', '', {
            message_type: 'image',
            media_url: '',
            media_state: 'unavailable',
          }),
        ],
        hasMore: true,
        nextCursor: { before: '2026-01-02 10:00:00', beforeId: 'uuid-1' },
      })
      .mockResolvedValue({
        messages: [
          row('img-2', '', {
            message_type: 'image',
            media_url: '',
            media_state: 'unavailable',
          }),
        ],
        hasMore: false,
      });
    await render();
    await openChat();
    await act(async () => button('Mídia da conversa').click());
    await flush();
    const calls = vi.mocked(messagesApi.getMediaGallery).mock.calls;
    expect(calls[0][2]).toEqual(expect.objectContaining({ limit: 60 }));

    await act(async () => button('Carregar mais mídias').click());
    await flush();
    expect(messagesApi.getMediaGallery).toHaveBeenLastCalledWith(
      'instance-token',
      CHAT,
      expect.objectContaining({
        cursor: { before: '2026-01-02 10:00:00', beforeId: 'uuid-1' },
      })
    );

    const typeFilter = document.querySelector<HTMLSelectElement>(
      'select[aria-label="Filtrar por tipo de mídia"]'
    ) as HTMLSelectElement;
    await act(async () => {
      typeFilter.value = 'video';
      typeFilter.dispatchEvent(new Event('change', { bubbles: true }));
    });
    await flush();
    expect(messagesApi.getMediaGallery).toHaveBeenLastCalledWith(
      'instance-token',
      CHAT,
      expect.objectContaining({ type: 'video' })
    );
    const senderInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Remetente (número ou JID)"]'
    ) as HTMLInputElement;
    await typeInto(senderInput, '5511999');
    await flush(300);
    expect(messagesApi.getMediaGallery).toHaveBeenLastCalledWith(
      'instance-token',
      CHAT,
      expect.objectContaining({ sender: '5511999' })
    );
    const fromInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Data inicial"]'
    ) as HTMLInputElement;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(
        fromInput,
        '2026-01-01'
      );
      fromInput.dispatchEvent(new Event('input', { bubbles: true }));
      fromInput.dispatchEvent(new Event('change', { bubbles: true }));
    });
    await flush();
    expect(messagesApi.getMediaGallery).toHaveBeenLastCalledWith(
      'instance-token',
      CHAT,
      expect.objectContaining({ from: '2026-01-01' })
    );
  });

  it('shows Share and explicit unsupported insights for status stories', async () => {
    const statusChat: ChatSummary = {
      chat_jid: 'status@broadcast',
      last_message_id: 's1',
      last_text_content: 'Status compartilhável',
      last_message_type: 'text',
      last_timestamp: '2026-01-02 11:00:00',
      last_sender_jid: '5511888888888@s.whatsapp.net',
      last_from_me: false,
      message_count: 1,
    } as ChatSummary;
    vi.mocked(messagesApi.listChats).mockResolvedValue([chat, statusChat]);
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('s1', 'Status compartilhável', {
        chat_jid: 'status@broadcast',
        sender_jid: '5511888888888@s.whatsapp.net',
      }),
    ]);
    vi.mocked(messagesApi.getSenderNames).mockResolvedValue({
      '5511888888888': 'Ana',
    });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    await render();
    await flush(50);
    const statusEntry = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizações de status')
    );
    await act(async () => statusEntry?.click());
    await flush();

    const story = document.querySelector('[data-message-id="s1"]') as HTMLElement;
    expect(story.querySelector('[data-testid="reaction-toggle"]')).toBeNull();
    const actionToggle = story.querySelector<HTMLButtonElement>(
      '[data-testid="message-actions-toggle"]'
    );
    expect(actionToggle).not.toBeNull();
    await act(async () => actionToggle?.click());
    const menu = story.querySelector('[role="menu"]');
    expect(menu?.textContent).toContain('Compartilhar');
    const insights = menu?.querySelector('[role="menuitem"][aria-disabled="true"]');
    expect(insights?.textContent).toContain('Visualizações e respostas do status indisponíveis');
    const share = [...(menu?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? [])].find(
      (b) => b.textContent?.includes('Compartilhar')
    );
    await act(async () => share?.click());
    await flush();
    expect(writeText).toHaveBeenCalledWith('Status compartilhável');
  });

  it('accepts pasted status media, retries upload errors, and queues offline statuses', async () => {
    const statusChat: ChatSummary = {
      chat_jid: 'status@broadcast',
      last_message_id: 's1',
      last_text_content: 'Olá status',
      last_message_type: 'text',
      last_timestamp: '2026-01-02 11:00:00',
      message_count: 1,
    } as ChatSummary;
    vi.mocked(messagesApi.listChats).mockResolvedValue([chat, statusChat]);
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('s1', 'Olá status', {
        chat_jid: 'status@broadcast',
        timestamp: '2026-01-02 11:00:00',
      }),
    ]);
    await render();
    await flush(50);
    const statusEntry = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizações de status')
    );
    await act(async () => statusEntry?.click());
    await flush();

    const statusInput = document.querySelector<HTMLInputElement>(
      'input[placeholder="Escreva um status…"]'
    ) as HTMLInputElement;
    const image = new File(['image'], 'clip.jpg', { type: 'image/jpeg' });
    await act(async () => {
      const paste = new Event('paste', { bubbles: true, cancelable: true });
      Object.defineProperty(paste, 'clipboardData', {
        value: { files: [image] },
      });
      statusInput.dispatchEvent(paste);
    });
    await flush();
    expect(document.body.textContent).toContain('clip.jpg');

    vi.mocked(messagesApi.sendStatusMedia)
      .mockRejectedValueOnce({ response: { status: 500 }, message: 'upload failed' })
      .mockResolvedValue({});
    await act(async () => button('Publicar').click());
    await flush();
    expect(document.querySelector('[data-testid="status-error"]')?.textContent).toContain(
      'upload failed'
    );
    await act(async () => button('Tentar novamente').click());
    await flush();
    expect(messagesApi.sendStatusMedia).toHaveBeenCalledTimes(2);
    expect(toastSuccess).toHaveBeenCalledWith('Status publicado.');

    // Drag/drop another supported status attachment into the thread.
    const dropped = new File(['video'], 'drop.mp4', { type: 'video/mp4' });
    const dropEvent = new Event('drop', { bubbles: true, cancelable: true });
    Object.defineProperty(dropEvent, 'dataTransfer', { value: { files: [dropped] } });
    await act(async () => statusInput.closest('section')?.dispatchEvent(dropEvent));
    await flush();
    expect(document.body.textContent).toContain('drop.mp4');
    await act(async () => button('Remover anexo').click());
    await flush();

    vi.mocked(messagesApi.sendStatusText).mockRejectedValueOnce({
      code: 'ERR_NETWORK',
      isAxiosError: true,
      message: 'Network Error',
    });
    await typeInto(statusInput, 'Status offline');
    await act(async () => button('Publicar').click());
    await flush();
    expect(toastInfo).toHaveBeenCalledWith('Sem conexão: status na fila para reenvio.');
    expect(document.querySelector('[data-testid="send-queue"]')?.textContent).toContain(
      'Status offline'
    );
    vi.mocked(messagesApi.sendStatusText).mockResolvedValue({});
    await act(async () => button('Tentar novamente').click());
    await flush();
    expect(messagesApi.sendStatusText).toHaveBeenCalledWith(
      'instance-token',
      'Status offline'
    );
  });

  it('links the selected instance header to its settings page', async () => {
    await render();

    const settings = document.querySelector<HTMLAnchorElement>(
      'a[href="/manager/instances/inst/settings"]'
    );
    expect(settings).not.toBeNull();
    expect(settings?.textContent).toContain('Configurações da instância');
  });

  it('separates status updates, shows status authors and labels every story', async () => {
    const statusChat: ChatSummary = {
      chat_jid: 'status@broadcast',
      last_message_id: 's2',
      last_text_content: '',
      last_message_type: 'image',
      last_timestamp: '2026-01-02 11:00:00',
      last_sender_jid: '5511888888888@s.whatsapp.net',
      last_from_me: false,
      message_count: 2,
    } as ChatSummary;
    vi.mocked(messagesApi.listChats).mockResolvedValue([chat, statusChat]);
    vi.mocked(messagesApi.getSenderNames).mockImplementation(
      async (_token, target): Promise<Record<string, string>> =>
        target === 'status@broadcast' ? { '5511888888888': 'Ana' } : {}
    );
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('s2', '', {
        chat_jid: 'status@broadcast',
        sender_jid: '5511888888888@s.whatsapp.net',
        message_type: 'image',
        media_url: '',
        timestamp: '2026-01-02 11:00:00',
      }),
      row('s1', 'Olá status', {
        chat_jid: 'status@broadcast',
        sender_jid: '5511888888888@s.whatsapp.net',
        timestamp: '2026-01-02 10:59:00',
      }),
    ]);
    await render();
    await flush(50);

    expect(document.body.textContent).toContain('Atualizações de status');
    expect(button('Status')).toBeTruthy();
    expect(document.body.textContent).toContain('Ana: [image]');

    const statusEntry = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizações de status')
    );
    await act(async () => statusEntry?.click());
    await flush();

    expect(messagesApi.getSenderNames).toHaveBeenCalledWith('instance-token', 'status@broadcast');
    const story = document.querySelector('[data-message-id="s1"]');
    expect(story?.textContent).toContain('Ana');
    expect(story?.textContent).toContain('Olá status');
    // Every story labels who posted it, including consecutive stories by the
    // same author.
    expect(document.querySelector('[data-message-id="s2"]')?.textContent).toContain('Ana');
    // Status threads expose the dedicated composer instead of normal chat actions.
    expect(document.querySelector('input[placeholder="Digite uma mensagem…"]')).toBeNull();
    const statusInput = document.querySelector<HTMLInputElement>(
      'input[placeholder="Escreva um status…"]'
    );
    expect(statusInput).not.toBeNull();
    expect(button('Publicar')).toBeTruthy();
    expect(story?.querySelector('[title="Responder"]')).toBeNull();
    expect(story?.querySelector('[title="Editar"]')).toBeNull();

    await typeInto(statusInput as HTMLInputElement, 'Novo status');
    await act(async () => button('Publicar').click());
    await flush();
    expect(messagesApi.sendStatusText).toHaveBeenCalledWith('instance-token', 'Novo status');
    expect(toastSuccess).toHaveBeenCalledWith('Status publicado.');
  });

  it('posts a media status with its caption', async () => {
    const statusChat: ChatSummary = {
      chat_jid: 'status@broadcast',
      last_message_id: 's1',
      last_text_content: 'Olá status',
      last_message_type: 'text',
      last_timestamp: '2026-01-02 11:00:00',
      message_count: 1,
    } as ChatSummary;
    vi.mocked(messagesApi.listChats).mockResolvedValue([chat, statusChat]);
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('s1', 'Olá status', {
        chat_jid: 'status@broadcast',
        timestamp: '2026-01-02 11:00:00',
      }),
    ]);
    await render();
    await flush(50);
    const statusEntry = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizações de status')
    );
    await act(async () => statusEntry?.click());
    await flush();

    const fileInput = document.querySelector<HTMLInputElement>(
      'input[type="file"][accept="image/*,video/mp4"]'
    );
    expect(fileInput).not.toBeNull();
    const image = new File(['image'], 'story.jpg', { type: 'image/jpeg' });
    Object.defineProperty(fileInput, 'files', { value: [image], configurable: true });
    await act(async () => fileInput?.dispatchEvent(new Event('change', { bubbles: true })));
    const statusInput = document.querySelector<HTMLInputElement>(
      'input[placeholder="Escreva um status…"]'
    ) as HTMLInputElement;
    await typeInto(statusInput, 'Legenda');
    await act(async () => button('Publicar').click());
    await flush();

    expect(messagesApi.sendStatusMedia).toHaveBeenCalledWith(
      'instance-token',
      expect.objectContaining({ file: expect.any(File), type: 'image', caption: 'Legenda' }),
      expect.any(Function)
    );
  });

  it('does not repeat a caption that is just the file name', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow({ text_content: 'report.final.pdf' })]);
    await render();
    await openChat();

    const bubble = document.querySelector('[data-message-id="doc"]');
    expect(bubble?.textContent?.match(/report\.final\.pdf/g)).toHaveLength(1);
  });

  it('shows the length of a document', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow({ page_count: 12 })]);
    await render();
    await openChat();

    expect(document.querySelector('[data-message-id="doc"]')?.textContent).toContain(
      '12 páginas · PDF · 2.0 MB'
    );
  });

  describe('document previews', () => {
    const bubbleImage = () => document.querySelector('[data-message-id="doc"] img:not([hidden])');

    // Without an observer the card counts as on screen, so the preview loads.
    beforeEach(() => vi.stubGlobal('IntersectionObserver', undefined));

    it('loads the rendered first page of a PDF', async () => {
      vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow()]);
      vi.mocked(messagesApi.fetchMediaObjectUrl).mockResolvedValue('blob:page');
      await render();
      await openChat();

      expect(messagesApi.fetchMediaObjectUrl).toHaveBeenCalledWith('instance-token', '/chat/media/doc/preview');
      expect(bubbleImage()?.getAttribute('src')).toBe('blob:page');
    });

    it('never fetches the file itself', async () => {
      vi.mocked(messagesApi.getHistory).mockResolvedValue([fileRow()]);
      await render();
      await openChat();

      expect(messagesApi.fetchMediaObjectUrl).not.toHaveBeenCalledWith('instance-token', '/chat/media/doc');
    });

    it('asks for no render of other documents', async () => {
      vi.mocked(messagesApi.getHistory).mockResolvedValue([
        fileRow({ media_mimetype: 'application/zip', file_name: 'a.zip' }),
      ]);
      await render();
      await openChat();

      expect(messagesApi.fetchMediaObjectUrl).not.toHaveBeenCalled();
    });

    // WhatsApp's own can be 21x30, which stretched over the card is a blur.
    it.each([
      ['hides a tiny inline preview', 21, null],
      ['uses a real inline preview', 300, 'data:image/jpeg;base64,AAAA'],
    ])('%s when the render fails', async (_, width, expected) => {
      // Its own id, because a successful preview from another test stays cached.
      const id = `doc-${width}`;
      vi.mocked(messagesApi.getHistory).mockResolvedValue([
        fileRow({ message_id: id, file_thumbnail: 'AAAA' }),
      ]);
      vi.mocked(messagesApi.fetchMediaObjectUrl).mockRejectedValue(new Error('no preview'));
      await render();
      await openChat();

      const bubble = document.querySelector(`[data-message-id="${id}"]`);
      const hidden = bubble?.querySelector<HTMLImageElement>('img[hidden]');
      Object.defineProperty(hidden, 'naturalWidth', { value: width });
      await act(async () => hidden?.dispatchEvent(new Event('load')));

      expect(bubble?.querySelector('img:not([hidden])')?.getAttribute('src') ?? null).toBe(expected);
    });
  });

  it('marks forwarded messages, and only those', async () => {
    vi.mocked(messagesApi.getHistory).mockResolvedValue([
      row('m2', 'passed on', { is_forwarded: true }),
      row('m1', 'mine'),
    ]);
    await render();
    await openChat();

    expect(document.querySelector('[data-message-id="m2"]')?.textContent).toContain('Encaminhada');
    expect(document.querySelector('[data-message-id="m1"]')?.textContent).not.toContain('Encaminhada');
  });

  it('closes the search when another conversation opens', async () => {
    await render();
    await openChat();
    await search('text');
    expect(document.querySelector('input[aria-label="Buscar nesta conversa"]')).not.toBeNull();

    await openChat();

    expect(document.querySelector('input[aria-label="Buscar nesta conversa"]')).toBeNull();
  });
});
