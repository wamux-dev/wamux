import { afterEach, describe, expect, it } from 'vitest';

import type { HistoryMessage } from '@/types/messages';
import {
  cachedThreadData,
  clearThreadCache,
  loadThreadCache,
  normalizeThreadMessages,
  saveThreadCache,
} from './threadCache';

const row = (id: string, timestamp: string): HistoryMessage =>
  ({
    id,
    message_id: id,
    timestamp,
    message_type: 'text',
    text_content: id,
  }) as HistoryMessage;

afterEach(() => clearThreadCache());

describe('normalized thread cache', () => {
  it('dedupes, sorts newest-first and survives reads', () => {
    saveThreadCache('inst', 'c1', [
      row('b', '2026-01-01 10:00:00'),
      row('a', '2026-01-01 09:00:00'),
      row('b', '2026-01-01 10:00:00'),
    ]);
    expect(loadThreadCache('inst', 'c1')?.map((m) => m.message_id)).toEqual(['b', 'a']);
    const data = cachedThreadData('inst', 'c1');
    expect(data?.pages[0][0].message_id).toBe('b');
    expect(data?.pageParams).toEqual([undefined]);
  });

  it('bounds the cache with LRU eviction', () => {
    for (let i = 0; i < 30; i += 1) {
      saveThreadCache('inst', `c${i}`, [row(`m${i}`, '2026-01-01 10:00:00')]);
    }
    expect(loadThreadCache('inst', 'c0')).toBeUndefined();
    expect(loadThreadCache('inst', 'c29')).toHaveLength(1);
  });

  it('keeps normalize pure for empty and duplicate arrays', () => {
    expect(normalizeThreadMessages([])).toEqual([]);
    expect(normalizeThreadMessages([row('a', 'same'), row('b', 'same')]).map((m) => m.message_id)).toEqual([
      'b',
      'a',
    ]);
  });
});
