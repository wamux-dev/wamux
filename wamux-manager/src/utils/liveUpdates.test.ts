import { describe, expect, it } from 'vitest';

import type { ChatSummary, HistoryMessage, InstanceEvent } from '@/types/messages';
import type { HistoryPageArray } from '@/services/api/messages';
import type { ThreadData } from '@/utils/chatThread';
import {
  applyLiveMessageToChats,
  applyReceiptToChats,
  eventChatJid,
  eventToHistoryMessage,
  mergeLiveMessageThread,
  patchThreadStatuses,
  receiptUpdate,
} from '@/utils/liveUpdates';

const CHAT = '100@s.whatsapp.net';

const event = (
  name: string,
  data: Record<string, unknown>,
  extra: Record<string, unknown> = {}
): InstanceEvent => ({
  queue: '',
  event: name,
  data,
  raw: { event: name, instanceId: 'inst', data, ...extra },
});

const row = (id: string, overrides: Partial<HistoryMessage> = {}): HistoryMessage =>
  ({
    id,
    message_id: id,
    instance_id: 'inst',
    timestamp: '2026-01-02 10:00:00',
    status: 'Read',
    source: '100',
    chat_jid: CHAT,
    sender_jid: CHAT,
    message_type: 'text',
    text_content: id,
    media_url: '',
    media_mimetype: '',
    quoted_message_id: '',
    is_from_me: false,
    ...overrides,
  }) as HistoryMessage;

const thread = (pages: HistoryMessage[][]): ThreadData => ({
  pages: pages.map((page) => Object.assign(page, { hasMore: true })),
  pageParams: pages.map(() => undefined),
});

const chat = (overrides: Partial<ChatSummary> = {}): ChatSummary => ({
  chat_jid: CHAT,
  last_message_id: 'old',
  last_timestamp: '2026-01-02 09:00:00',
  last_message_type: 'text',
  last_text_content: 'old',
  last_status: 'Read',
  last_media_url: '',
  last_sender_jid: CHAT,
  last_from_me: false,
  message_count: 2,
  ...overrides,
});

describe('eventToHistoryMessage', () => {
  it('maps an inbound whatsmeow text message', () => {
    const mapped = eventToHistoryMessage(
      event('Message', {
        Info: {
          ID: 'm1',
          Chat: CHAT,
          Sender: CHAT,
          IsFromMe: false,
          Timestamp: '2026-01-02T10:00:00Z',
        },
        Message: { conversation: 'hello' },
      }),
      'inst'
    );

    expect(mapped).toMatchObject({
      message_id: 'm1',
      chat_jid: CHAT,
      sender_jid: CHAT,
      message_type: 'text',
      text_content: 'hello',
      timestamp: '2026-01-02 10:00:00',
      status: 'Received',
      is_from_me: false,
      source: '100',
    });
  });

  it('maps an outbound SendMessage to the destination chat', () => {
    const mapped = eventToHistoryMessage(
      event('SendMessage', {
        Info: {
          ID: 'm2',
          Chat: 'me@s.whatsapp.net',
          Sender: 'me@s.whatsapp.net',
          IsFromMe: true,
          Timestamp: '2026-01-02T10:01:00Z',
        },
        Chat: CHAT,
        Message: { extendedTextMessage: { text: 'sent' } },
      }),
      'inst'
    );

    expect(mapped).toMatchObject({
      message_id: 'm2',
      chat_jid: CHAT,
      message_type: 'text',
      text_content: 'sent',
      status: 'Sent',
      is_from_me: true,
    });
  });

  it('maps stored media with its URL and metadata', () => {
    const mapped = eventToHistoryMessage(
      event('Message', {
        Info: {
          ID: 'm3',
          Chat: CHAT,
          Sender: CHAT,
          Timestamp: '2026-01-02T10:02:00Z',
        },
        Message: {
          imageMessage: { caption: 'pic', mimetype: 'image/jpeg' },
          mediaUrl: '/chat/media/m3',
          mimetype: 'image/jpeg',
        },
      }),
      'inst'
    );

    expect(mapped).toMatchObject({
      message_id: 'm3',
      message_type: 'image',
      text_content: 'pic',
      media_url: '/chat/media/m3',
      media_mimetype: 'image/jpeg',
    });
  });

  it('defers media without a stored URL, edits, reactions and revokes to a refresh', () => {
    const info = { ID: 'm4', Chat: CHAT, Sender: CHAT, Timestamp: '2026-01-02T10:00:00Z' };
    expect(
      eventToHistoryMessage(
        event('Message', { Info: info, Message: { imageMessage: { caption: 'x' } } }),
        'inst'
      )
    ).toBeNull();
    expect(
      eventToHistoryMessage(
        event('Message', { Info: info, Message: { protocolMessage: { type: 'MESSAGE_EDIT' } } }),
        'inst'
      )
    ).toBeNull();
    expect(
      eventToHistoryMessage(
        event('Message', { Info: info, messageType: 'reaction', Message: { reactionMessage: {} } }),
        'inst'
      )
    ).toBeNull();
  });

  it('reads the chat JID from an event even when no history row is built', () => {
    expect(
      eventChatJid(
        event('Message', {
          Info: { Chat: CHAT, IsFromMe: false },
          Message: {},
        })
      )
    ).toBe(CHAT);
  });
});

describe('receiptUpdate', () => {
  it('reads IDs and maps forward states', () => {
    expect(
      receiptUpdate(
        event('Receipt', { MessageIDs: ['a', 'b'], Type: 'read' }, { state: 'Played' })
      )
    ).toEqual({ ids: ['a', 'b'], status: 'Played' });
    expect(
      receiptUpdate(event('Receipt', { MessageIDs: ['a'], Type: 'delivered' }))
    ).toEqual({ ids: ['a'], status: 'Delivered' });
  });

  it('returns null for empty or unknown receipts', () => {
    expect(receiptUpdate(event('Receipt', { MessageIDs: [], Type: 'read' }))).toBeNull();
    expect(receiptUpdate(event('Receipt', { MessageIDs: ['a'], Type: 'unknown' }))).toBeNull();
  });
});

describe('mergeLiveMessageThread', () => {
  it('inserts a new message into the newest page sorted newest first and keeps hasMore', () => {
    const current = thread([[row('b', { timestamp: '2026-01-02 10:00:00' })]]);
    const incoming = row('c', { timestamp: '2026-01-02 10:05:00' });
    const merged = mergeLiveMessageThread(current, incoming);
    expect(merged?.pages[0].map((m) => m.message_id)).toEqual(['c', 'b']);
    expect((merged?.pages[0] as HistoryPageArray).hasMore).toBe(true);
  });

  it('merges a duplicate in place, keeps the server id and only moves status forward', () => {
    const current = thread([[row('a', { id: 'server-uuid', status: 'Delivered' })]]);
    const incoming = row('a', { id: 'a', status: 'Read', text_content: 'a' });
    const merged = mergeLiveMessageThread(current, incoming);
    expect(merged?.pages[0][0]).toMatchObject({ id: 'server-uuid', status: 'Read' });
    const stale = mergeLiveMessageThread(merged, row('a', { status: 'Sent' }));
    expect(stale?.pages[0][0].status).toBe('Read');
  });

  it('returns the same reference when a duplicate event changes nothing', () => {
    const current = thread([[row('a')]]);
    expect(mergeLiveMessageThread(current, row('a'))).toBe(current);
  });
});

describe('patchThreadStatuses', () => {
  it('updates matching messages across pages and never regresses status', () => {
    const current = thread([
      [row('a', { status: 'Delivered' }), row('b', { status: 'Read' })],
      [row('c', { status: 'Received' })],
    ]);
    const next = patchThreadStatuses(current, ['a', 'b'], 'Read');
    expect(next?.pages[0][0].status).toBe('Read');
    expect(next?.pages[0][1].status).toBe('Read');
    expect(next?.pages[1][0].status).toBe('Received');
    expect((next?.pages[0] as HistoryPageArray).hasMore).toBe(true);
    expect(patchThreadStatuses(next, ['a'], 'Delivered')).toBe(next);
  });
});

describe('chat summaries', () => {
  it('patches and promotes a known chat for a live message', () => {
    const other = chat({ chat_jid: '200@s.whatsapp.net' });
    const next = applyLiveMessageToChats([other, chat()], row('new', { text_content: 'hi' }), '');
    expect(next?.[0]).toMatchObject({
      chat_jid: CHAT,
      last_message_id: 'new',
      last_text_content: 'hi',
      message_count: 3,
      unread_count: 1,
    });
    expect(next?.[1].chat_jid).toBe('200@s.whatsapp.net');
  });

  it('does not double count a duplicate or bump unread for the open chat', () => {
    const current = [
      chat({
        last_message_id: 'new',
        last_text_content: 'new',
        last_timestamp: '2026-01-02 10:00:00',
        unread_count: 1,
      }),
    ];
    expect(applyLiveMessageToChats(current, row('new'), '')).toBe(current);
    const open = applyLiveMessageToChats([chat()], row('new', { is_from_me: false }), CHAT);
    expect(open?.[0].unread_count).toBeUndefined();
  });

  it('returns null for an unknown chat so the caller can refresh the list', () => {
    expect(applyLiveMessageToChats([], row('new'))).toBeNull();
  });

  it('does not let a late older event replace the chat preview', () => {
    const current = [chat({ last_timestamp: '2026-01-02 12:00:00' })];
    expect(
      applyLiveMessageToChats(
        current,
        row('late', { timestamp: '2026-01-02 09:00:00' }),
        ''
      )
    ).toBe(current);
  });

  it('applies receipt status to matching previews only', () => {
    const current = [
      chat({ last_message_id: 'a', last_status: 'Delivered' }),
      chat({ chat_jid: '200@s.whatsapp.net', last_message_id: 'b', last_status: 'Sent' }),
    ];
    const next = applyReceiptToChats(current, ['a'], 'Read');
    expect(next[0].last_status).toBe('Read');
    expect(next[1].last_status).toBe('Sent');
    expect(applyReceiptToChats(next, ['a'], 'Delivered')).toBe(next);
  });
});
