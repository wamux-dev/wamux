import type { ChatSummary, HistoryMessage, ReactionSummary } from '@/types/messages';

const MAX_IN_MEMORY_BYTES = 64 * 1024 * 1024;
import type { InfiniteData } from '@tanstack/react-query';
import type { HistoryCursor } from '@/services/api/messages';

export type ThreadData = InfiniteData<HistoryMessage[], HistoryCursor | undefined>;

export function fileKind(file: File): 'image' | 'video' | 'audio' | 'document' {
  if (file.size > MAX_IN_MEMORY_BYTES) {
    return file.type === 'video/mp4' ? 'video' : 'document';
  }
  if (file.type.startsWith('image/')) return 'image';
  if (file.type.startsWith('video/')) return 'video';
  if (file.type.startsWith('audio/')) return 'audio';
  return 'document';
}

export function parseTs(ts: string): Date | null {
  if (!ts) return null;
  const d = new Date(ts.includes('T') ? ts : ts.replace(' ', 'T'));
  return Number.isNaN(d.getTime()) ? null : d;
}

export function formatShort(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d ? d.toLocaleString(locale, { day: '2-digit', month: '2-digit' }) : '';
}

export function formatTime(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d
    ? d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
    : '';
}

export function formatDay(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d
    ? d.toLocaleDateString(locale, {
        weekday: 'short',
        day: '2-digit',
        month: 'short',
        year: 'numeric',
      })
    : '';
}

export function nowDbTimestamp(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(
    d.getHours()
  )}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

/**
 * The optimistic row for my own reaction: a "reaction" message pointing at
 * the target, so the thread's chip aggregation shows (or, with an empty
 * emoji, clears) my chip before the server row replaces it.
 */
export function optimisticReactionMessage(target: HistoryMessage, emoji: string): HistoryMessage {
  const tempId = `local-reaction-${Date.now()}-${Math.random().toString(36).slice(2)}`;
  return {
    id: tempId,
    message_id: tempId,
    instance_id: target.instance_id,
    timestamp: nowDbTimestamp(),
    status: 'Sent',
    source: target.chat_jid.split('@')[0].split(':')[0],
    chat_jid: target.chat_jid,
    sender_jid: '',
    message_type: 'reaction',
    text_content: emoji,
    media_url: '',
    media_mimetype: '',
    quoted_message_id: target.message_id,
    is_from_me: true,
  };
}

export interface TargetReactions {
  reactions: ReactionSummary[];
  mine?: string;
}

/**
 * Aggregate reaction rows into per-target chips: latest emoji per sender
 * wins (walk oldest first), an empty emoji clears that sender, counts
 * tally senders per emoji. Input order is the thread's (newest first).
 */
export function aggregateReactions(messages: HistoryMessage[]): Map<string, TargetReactions> {
  const byTarget = new Map<string, Map<string, string>>();
  for (const m of [...messages].reverse()) {
    if (m.message_type !== 'reaction' || !m.quoted_message_id) continue;
    const sender = m.is_from_me ? 'me' : m.sender_jid || m.source;
    let perSender = byTarget.get(m.quoted_message_id);
    if (!perSender) {
      perSender = new Map();
      byTarget.set(m.quoted_message_id, perSender);
    }
    const emoji = m.text_content.trim();
    if (!emoji || emoji === 'remove') perSender.delete(sender);
    else perSender.set(sender, emoji);
  }
  const out = new Map<string, TargetReactions>();
  for (const [target, perSender] of byTarget) {
    if (perSender.size === 0) continue;
    const counts = new Map<string, number>();
    for (const emoji of perSender.values()) {
      counts.set(emoji, (counts.get(emoji) ?? 0) + 1);
    }
    out.set(target, {
      reactions: [...counts.entries()].map(([emoji, count]) => ({ emoji, count })),
      mine: perSender.get('me'),
    });
  }
  return out;
}

export function addOptimisticMessage(
  data: ThreadData | undefined,
  message: HistoryMessage
): ThreadData | undefined {
  if (!data || data.pages.length === 0) return data;
  return {
    ...data,
    pages: [[message, ...data.pages[0]], ...data.pages.slice(1)],
  };
}

/** Patch one stored message in place across every loaded page. */
export function patchThreadMessage(
  data: ThreadData | undefined,
  messageId: string,
  patch: Partial<HistoryMessage>
): ThreadData | undefined {
  if (!data) return data;
  return {
    ...data,
    pages: data.pages.map((page) =>
      page.map((m) => (m.message_id === messageId ? { ...m, ...patch } : m))
    ),
  };
}

export function removeMessage(
  data: ThreadData | undefined,
  messageId: string
): ThreadData | undefined {
  if (!data) return data;
  return {
    ...data,
    pages: data.pages.map((page) =>
      page.filter((m) => m.message_id !== messageId)
    ),
  };
}

export function upsertChatSummary(
  chats: ChatSummary[] | undefined,
  chatJid: string,
  patch: Partial<ChatSummary>
): ChatSummary[] | undefined {
  if (!chats) return chats;
  const index = chats.findIndex((c) => c.chat_jid === chatJid);
  if (index >= 0) {
    return chats.map((c, i) => (i === index ? { ...c, ...patch } : c));
  }
  const base: ChatSummary = {
    chat_jid: chatJid,
    last_message_id: '',
    last_timestamp: '',
    last_message_type: '',
    last_text_content: '',
    last_status: '',
    last_media_url: '',
    last_sender_jid: '',
    last_from_me: false,
    message_count: 0,
  };
  return [{ ...base, ...patch }, ...chats];
}

// A small, theme-safe palette for group sender names, picked deterministically
// from the name so the same person keeps the same colour across renders.
const SENDER_COLORS = [
  'text-rose-500',
  'text-emerald-500',
  'text-sky-500',
  'text-amber-500',
  'text-violet-500',
  'text-teal-500',
  'text-pink-500',
  'text-indigo-500',
];

export function senderColor(name: string): string {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
  return SENDER_COLORS[h % SENDER_COLORS.length];
}

