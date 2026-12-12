import type { InstanceEvent } from '@/types/messages';
import { toFeedEvent } from '@/utils/instanceEvents';

export interface MessageNotification {
  title: string;
  body: string;
  instanceId: string;
  chat: string;
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
}

function asText(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

/**
 * Derives a system-notification payload from one live Message event, or
 * null when the event carries nothing worth interrupting the operator for
 * (non-Message events, own echoes are filtered by the caller via data).
 */
export function notificationForEvent(event: InstanceEvent, id: number): MessageNotification | null {
  if (event.event !== 'Message' && event.event !== 'SendMessage') return null;
  const data = asRecord(event.raw.data);
  const info = asRecord(data.Info);
  const chat = asText(info.Chat) || asText(asRecord(data.key).remoteJid) || asText(data.chat);
  if (!chat) return null;
  const feed = toFeedEvent(event, id, Date.now());
  return {
    title: feed.instanceName || 'WaMux',
    body: feed.summary,
    instanceId: feed.instanceId,
    chat,
  };
}
