import { describe, expect, it } from 'vitest';

import type { HistoryMessage } from '@/types/messages';
import {
  addOptimisticMessage,
  optimisticReactionMessage,
  removeMessage,
  type ThreadData,
} from './chatThread';

const target = {
  id: 'row-1',
  message_id: 'TARGET1',
  instance_id: 'inst-1',
  timestamp: '2026-12-12 10:00:00',
  status: 'Received',
  source: '5511999999999',
  chat_jid: '5511999999999@s.whatsapp.net',
  sender_jid: '5511999999999@s.whatsapp.net',
  message_type: 'text',
  text_content: 'oi',
  media_url: '',
  media_mimetype: '',
  quoted_message_id: '',
  is_from_me: false,
} as HistoryMessage;

describe('optimisticReactionMessage', () => {
  it('builds a reaction row pointing at the target', () => {
    const row = optimisticReactionMessage(target, '👍');

    expect(row.message_type).toBe('reaction');
    expect(row.text_content).toBe('👍');
    expect(row.quoted_message_id).toBe('TARGET1');
    expect(row.is_from_me).toBe(true);
    expect(row.message_id).toMatch(/^local-reaction-/);
    expect(row.chat_jid).toBe(target.chat_jid);
  });

  it('carries an empty emoji for removal', () => {
    expect(optimisticReactionMessage(target, '').text_content).toBe('');
  });

  it('inserts ahead of the newest page and can be removed again', () => {
    const data = {
      pages: [[target]],
      pageParams: [undefined],
    } as unknown as ThreadData;

    const row = optimisticReactionMessage(target, '❤️');
    const withRow = addOptimisticMessage(data, row);
    expect(withRow?.pages[0][0].message_id).toBe(row.message_id);
    expect(withRow?.pages[0][1].message_id).toBe('TARGET1');

    const removed = removeMessage(withRow, row.message_id);
    expect(removed?.pages[0]).toHaveLength(1);
    expect(removed?.pages[0][0].message_id).toBe('TARGET1');
  });
});
