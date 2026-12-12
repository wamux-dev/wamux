import { describe, expect, it } from 'vitest';

import type { HistoryMessage } from '@/types/messages';
import {
  addOptimisticMessage,
  aggregateReactions,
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

describe('aggregateReactions', () => {
  const reaction = (over: Partial<HistoryMessage>): HistoryMessage =>
    ({
      ...target,
      message_id: `r-${Math.random()}`,
      message_type: 'reaction',
      quoted_message_id: 'TARGET1',
      ...over,
    }) as HistoryMessage;

  it('counts senders per emoji and tracks mine, latest per sender wins', () => {
    const mine1 = reaction({ message_id: 'r1', text_content: '👍', is_from_me: true, sender_jid: 'me@s.whatsapp.net' });
    const other1 = reaction({ message_id: 'r2', text_content: '👍', sender_jid: '5511@s.whatsapp.net' });
    const other2 = reaction({ message_id: 'r3', text_content: '❤️', sender_jid: '5522@s.whatsapp.net' });
    const mine2 = reaction({ message_id: 'r4', text_content: '😂', is_from_me: true, sender_jid: 'me@s.whatsapp.net' });

    // Thread order is newest first; aggregation walks oldest first.
    const out = aggregateReactions([mine2, other2, other1, mine1]);
    const summary = out.get('TARGET1');
    expect(summary?.mine).toBe('😂');
    expect(summary?.reactions).toContainEqual({ emoji: '👍', count: 1 });
    expect(summary?.reactions).toContainEqual({ emoji: '❤️', count: 1 });
    expect(summary?.reactions).toContainEqual({ emoji: '😂', count: 1 });
  });

  it('an empty emoji clears that sender (removal)', () => {
    const mine = reaction({ message_id: 'r1', text_content: '👍', is_from_me: true, sender_jid: 'me@s.whatsapp.net' });
    const removed = reaction({ message_id: 'r2', text_content: '', is_from_me: true, sender_jid: 'me@s.whatsapp.net' });

    expect(aggregateReactions([removed, mine]).has('TARGET1')).toBe(false);
  });

  it('counts multiple senders choosing the same emoji', () => {
    const a = reaction({ message_id: 'r1', text_content: '👍', sender_jid: '5511@s.whatsapp.net' });
    const b = reaction({ message_id: 'r2', text_content: '👍', sender_jid: '5522@s.whatsapp.net' });

    expect(aggregateReactions([b, a]).get('TARGET1')?.reactions).toEqual([{ emoji: '👍', count: 2 }]);
  });

  it('ignores non-reaction rows and reactions without a target', () => {
    const orphan = reaction({ message_id: 'r1', text_content: '👍', quoted_message_id: '' });
    expect(aggregateReactions([orphan, target]).size).toBe(0);
  });
});
