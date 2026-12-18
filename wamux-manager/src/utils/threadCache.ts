import type { HistoryMessage } from '@/types/messages';
import type { ThreadData } from '@/utils/chatThread';

interface CachedThread {
  savedAt: number;
  messages: HistoryMessage[];
}

const MAX_CACHED_THREADS = 25;
const cache = new Map<string, CachedThread>();

function keyOf(instanceId: string, chat: string): string {
  return `${instanceId}|${chat}`;
}

/** Normalize rows by message id, newest first, before caching. */
export function normalizeThreadMessages(messages: HistoryMessage[]): HistoryMessage[] {
  const byId = new Map<string, HistoryMessage>();
  for (const message of messages) {
    if (message && message.message_id) byId.set(message.message_id, message);
  }
  return [...byId.values()].sort((a, b) => {
    if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? 1 : -1;
    return a.id < b.id ? 1 : -1;
  });
}

export function saveThreadCache(
  instanceId: string,
  chat: string,
  messages: HistoryMessage[]
): void {
  if (!instanceId || !chat) return;
  const key = keyOf(instanceId, chat);
  cache.delete(key);
  cache.set(key, { savedAt: Date.now(), messages: normalizeThreadMessages(messages) });
  while (cache.size > MAX_CACHED_THREADS) {
    const oldest = cache.keys().next().value;
    if (oldest === undefined) break;
    cache.delete(oldest);
  }
}

export function loadThreadCache(
  instanceId: string,
  chat: string
): HistoryMessage[] | undefined {
  if (!instanceId || !chat) return undefined;
  const key = keyOf(instanceId, chat);
  const entry = cache.get(key);
  if (!entry) return undefined;
  // Refresh LRU position on read.
  cache.delete(key);
  cache.set(key, entry);
  return entry.messages;
}

/** Rebuild a single-page InfiniteData thread snapshot for instant chat switches. */
export function cachedThreadData(
  instanceId: string,
  chat: string
): ThreadData | undefined {
  const messages = loadThreadCache(instanceId, chat);
  if (!messages) return undefined;
  return {
    pages: [messages],
    pageParams: [undefined],
  };
}

export function clearThreadCache(): void {
  cache.clear();
}
