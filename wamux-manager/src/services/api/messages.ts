/**
 * Message-history API.
 *
 * These endpoints are scoped to one instance, so the instance token is sent in
 * the `apikey` header (the request interceptor leaves it untouched because a
 * value is already present).
 */

import apiClient, { asInstance } from './client';
import type { ChatContact, ChatSummary, HistoryMessage } from '@/types/messages';

/** Keyset cursor for the next (older) history page. */
export type HistoryCursor = {
  before: string;
  beforeId: string;
};

/** The server's page plus the exact has_more flag. The array shape keeps the
 * existing consumers and tests working; hasMore is absent on mocked arrays. */
export type HistoryPageArray = HistoryMessage[] & { hasMore?: boolean };

const cursorParams = (cursor?: HistoryCursor) => ({
  keyset: true,
  ...(cursor ? { before: cursor.before, before_id: cursor.beforeId } : {}),
});

/**
 * List conversations with their newest message. GET /chat/chats
 */
export const listChats = async (
  instanceToken: string,
  limit = 50
): Promise<ChatSummary[]> => {
  const response = await apiClient.get<{ message: string; data: ChatSummary[] }>(
    '/chat/chats',
    { ...asInstance(instanceToken), params: { limit } }
  );
  return response.data.data ?? [];
};

/**
 * Read one conversation's stored messages, newest first.
 * The cursor is `(before, beforeId)`; the server also accepts the legacy
 * timestamp-only `before`.
 * GET /chat/history
 */
export const searchHistory = async (
  instanceToken: string,
  chat: string,
  q: string,
  limit = 50,
  cursor?: HistoryCursor
): Promise<HistoryPageArray> => {
  const response = await apiClient.get<{
    message: string;
    data: HistoryMessage[];
    has_more?: boolean;
  }>('/chat/history/search', {
    ...asInstance(instanceToken),
    // An empty chat searches every conversation of the instance.
    params: { ...(chat ? { chat } : {}), q, limit, ...cursorParams(cursor) },
  });
  const data = response.data.data ?? [];
  return Object.assign(data, {
    hasMore: response.data.has_more ?? data.length >= limit,
  });
};

export const getHistory = async (
  instanceToken: string,
  chat: string,
  limit = 50,
  cursor?: HistoryCursor,
  type?: string
): Promise<HistoryPageArray> => {
  const response = await apiClient.get<{
    message: string;
    data: HistoryMessage[];
    has_more?: boolean;
  }>('/chat/history', {
    ...asInstance(instanceToken),
    params: { chat, limit, ...(type ? { type } : {}), ...cursorParams(cursor) },
  });
  const data = response.data.data ?? [];
  return Object.assign(data, {
    hasMore: response.data.has_more ?? data.length >= limit,
  });
};

/**
 * List known contacts and groups (resolved names) for the picker.
 * GET /chat/contacts
 */
export const listChatContacts = async (
  instanceToken: string
): Promise<ChatContact[]> => {
  const response = await apiClient.get<{ message: string; data: ChatContact[] }>(
    '/chat/contacts',
    asInstance(instanceToken)
  );
  return response.data.data ?? [];
};

/**
 * Map a conversation's senders (by JID user part) to display names.
 * GET /chat/senders
 */
export const getSenderNames = async (
  instanceToken: string,
  chat: string
): Promise<Record<string, string>> => {
  const response = await apiClient.get<{
    message: string;
    data: Record<string, string>;
  }>('/chat/senders', {
    ...asInstance(instanceToken),
    params: { chat },
  });
  return response.data.data ?? {};
};

/** Edit one of my own messages. POST /message/edit */
export const editMessage = async (
  instanceToken: string,
  payload: { chat: string; message: string; messageId: string }
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/message/edit',
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

/** Delete a message for everyone (revoke). POST /message/delete */
export const deleteMessage = async (
  instanceToken: string,
  payload: { chat: string; messageId: string }
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/message/delete',
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

/**
 * Send a text message. POST /send/text
 */
/**
 * React to (or remove the reaction from) a message. POST /message/react.
 * An empty reaction removes the existing one.
 */
export const reactToMessage = async (
  instanceToken: string,
  payload: {
    number: string;
    id: string;
    reaction: string;
    fromMe?: boolean;
    participant?: string;
  }
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/message/react',
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export interface QuotedPayload {
  messageId: string;
  participant?: string;
  message?: string;
}

export const sendText = async (
  instanceToken: string,
  payload: { number: string; text: string; quoted?: QuotedPayload }
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/text',
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

/**
 * Send a media message as a multipart upload. POST /send/media
 * `type` is one of image | video | audio | document | sticker.
 */
export const sendMedia = async (
  instanceToken: string,
  payload: {
    number: string;
    type: string;
    caption?: string;
    filename?: string;
    file: File;
    quoted?: QuotedPayload;
  },
  onProgress?: (percent: number) => void
): Promise<unknown> => {
  const form = new FormData();
  form.append('number', payload.number);
  form.append('type', payload.type);
  if (payload.caption) form.append('caption', payload.caption);
  if (payload.quoted?.messageId) {
    form.append('quoted.messageId', payload.quoted.messageId);
    if (payload.quoted.participant) form.append('quoted.participant', payload.quoted.participant);
  }
  if (payload.filename) form.append('filename', payload.filename);
  form.append('file', payload.file, payload.filename || payload.file.name);

  // Do not let the client's default `Content-Type: application/json` apply:
  // axios would then JSON-stringify the FormData (turning the file into `{}`).
  // `null` removes the header so the browser sends multipart with a boundary.
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/media',
    form,
    {
      headers: { apikey: instanceToken, 'Content-Type': null },
      // A large file takes minutes: the upload here, then WhatsApp's on the server.
      timeout: 0,
      onUploadProgress: (event) => {
        if (!onProgress) return;
        const total = event.total ?? 0;
        if (total <= 0) return;
        onProgress(Math.min(100, Math.round((event.loaded / total) * 100)));
      },
    }
  );
  return response.data.data;
};

export const recoverMessageMedia = async (
  instanceToken: string,
  messageId: string
): Promise<{
  status: 'recovered' | 'pending';
  media_url?: string;
  media_mimetype?: string;
}> => {
  const response = await apiClient.post<{
    message: string;
    data: {
      status: 'recovered' | 'pending';
      media_url?: string;
      media_mimetype?: string;
    };
  }>(
    `/chat/media/${encodeURIComponent(messageId)}/retry`,
    null,
    asInstance(instanceToken)
  );
  return response.data.data ?? { status: 'recovered' };
};

export interface ChatMediaRecoveryResult {
  status: 'recovered' | 'pending';
  total: number;
  recovered: number;
  pending: number;
  unavailable?: number;
}

/** Request one history batch covering a chat's missing media. POST /chat/media/recover */
export const recoverChatMedia = async (
  instanceToken: string,
  chat: string,
  limit = 50
): Promise<ChatMediaRecoveryResult> => {
  const response = await apiClient.post<{
    message: string;
    data: ChatMediaRecoveryResult;
  }>('/chat/media/recover', { chat, limit }, asInstance(instanceToken));
  return (
    response.data.data ?? { status: 'recovered', total: 0, recovered: 0, pending: 0 }
  );
};

/**
 * Fetch a stored attachment as an object URL for in-thread previews.
 *
 * `media_url` is either an absolute object-store URL (used directly, no auth)
 * or an API path like `/chat/media/<id>`, which requires the instance token.
 * GET /chat/media/:messageId
 */
/** A link the browser can download on its own, without the API key. */
export const getMediaDownloadUrl = async (
  instanceToken: string,
  message: HistoryMessage
): Promise<string> => {
  // An object-store URL is already public.
  if (/^https?:\/\//.test(message.media_url)) return message.media_url;

  const response = await apiClient.post<{ data: { url: string } }>(
    `/chat/media/${encodeURIComponent(message.message_id)}/link`,
    null,
    asInstance(instanceToken)
  );
  return new URL(response.data.data.url, response.config.baseURL).toString();
};

export const fetchMediaObjectUrl = async (
  instanceToken: string,
  path: string
): Promise<string> => {
  const response = await apiClient.get(path, {
    ...asInstance(instanceToken),
    responseType: 'blob',
  });
  return URL.createObjectURL(passiveBlob(response.data as Blob));
};

/**
 * A blob: URL runs on the manager's origin, where the API key lives. Its type
 * comes from whoever sent the file, so anything that is not passive media
 * (HTML, SVG, XML...) is re-typed as opaque bytes: opened in a tab it then
 * downloads instead of running.
 */
export function passiveBlob(blob: Blob): Blob {
  const type = (blob.type || '').split(';')[0].trim().toLowerCase();
  const passive =
    type !== 'image/svg+xml' &&
    (type.startsWith('image/') ||
      type.startsWith('audio/') ||
      type.startsWith('video/') ||
      type === 'application/pdf');
  return passive ? blob : new Blob([blob], { type: 'application/octet-stream' });
}

export interface Contact {
  Jid: string;
  Found?: boolean;
  FirstName?: string;
  FullName?: string;
  PushName?: string;
  BusinessName?: string;
}

export interface AvatarInfo {
  url: string;
  id: string;
  type: string;
}

/**
 * Resolve a chat's profile picture URL. WhatsApp serves the image from its own
 * CDN, so the manager can render it directly without the instance token.
 * POST /user/avatar
 */
export const getAvatar = async (
  instanceToken: string,
  number: string,
  preview = true
): Promise<string> => {
  const response = await apiClient.post<{ message: string; data: AvatarInfo | null }>(
    '/user/avatar',
    { number, preview },
    asInstance(instanceToken)
  );
  return response.data.data?.url ?? '';
};

export interface AvatarBatchResult {
  jid: string;
  url?: string;
  id?: string;
  type?: string;
  // Present when the entry was not fetched (rate_limited, timeout,
  // invalid_jid, error): must not be cached as "no picture".
  error?: string;
}

/**
 * Batch profile-picture resolution: one POST for many chats. Results align
 * with the input by `jid`. POST /user/avatars
 */
export const getAvatars = async (
  instanceToken: string,
  numbers: string[],
  preview = true
): Promise<AvatarBatchResult[]> => {
  const response = await apiClient.post<{ message: string; data: AvatarBatchResult[] }>(
    '/user/avatars',
    { number: numbers, preview },
    asInstance(instanceToken)
  );
  return response.data.data ?? [];
};

/**
 * List the instance's known contacts (from the WhatsApp store).
 * GET /user/contacts
 */
export const listContacts = async (instanceToken: string): Promise<Contact[]> => {
  const response = await apiClient.get<{ message: string; data: Contact[] }>(
    '/user/contacts',
    asInstance(instanceToken)
  );
  return response.data.data ?? [];
};

/**
 * Record how far a chat was read here. Nothing is sent to WhatsApp.
 * POST /chat/read
 */
export const markChatRead = async (
  instanceToken: string,
  chat: string,
  timestamp: string
): Promise<void> => {
  await apiClient.post('/chat/read', { chat, timestamp }, asInstance(instanceToken));
};

/**
 * Ask the phone for historical messages/chats (on-demand backfill).
 *
 * The API needs an anchor message: `messageInfo` identifies the newest message
 * we already know for the chat. `count` is how many older ones to request.
 * POST /chat/history-sync
 */
export const requestHistorySync = async (
  instanceToken: string,
  messageInfo: {
    Chat: string;
    IsFromMe: boolean;
    IsGroup: boolean;
    ID: string;
    Timestamp: string;
  },
  count = 50
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/chat/history-sync',
    { messageInfo, count },
    asInstance(instanceToken)
  );
  return response.data.data;
};
