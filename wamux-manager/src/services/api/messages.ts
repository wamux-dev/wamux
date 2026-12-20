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

/** One page of messages centered around a search hit (GET /chat/history/context). */
export interface HistoryContextResult {
  messages: HistoryMessage[];
  hasOlder: boolean;
  hasNewer: boolean;
  targetMessageId: string;
}

export interface MediaRecoveryJob {
  job_id: string;
  chat_jid: string;
  status: 'pending' | 'recovered' | 'partial' | 'failed' | string;
  total: number;
  recovered: number;
  pending: number;
  unavailable: number;
  errors: number;
  error?: string;
  started_at: string;
  updated_at: string;
  finished_at?: string;
}

export interface MediaAuditChatState {
  chat_jid: string;
  total: number;
  recoverable: number;
  needs_history_sync: number;
  unavailable: number;
  processed: number;
  recovered: number;
  pending: number;
  unavailable_result: number;
  errors: number;
  job_id?: string;
  status: string;
  error?: string;
}

export interface MediaAuditState {
  job_id?: string;
  status: 'idle' | 'running' | 'completed' | 'cancelled' | 'failed' | string;
  started_at?: string;
  finished_at?: string;
  updated_at: string;
  totals: {
    chats: number;
    total: number;
    recoverable: number;
    needs_history_sync: number;
    unavailable: number;
  };
  chats: MediaAuditChatState[];
  recover: boolean;
  limit: number;
  current_chat?: string;
  processed: number;
  recovered: number;
  pending: number;
  unavailable: number;
  errors: number;
  error?: string;
  truncated?: boolean;
}

export interface ContactInfoResult {
  jid: string;
  chat_jid: string;
  name: string;
  phone?: string;
  number: string;
}

export interface HistorySyncJob {
  job_id: string;
  instance_id: string;
  chat: string;
  status: 'queued' | 'running' | 'waiting' | 'completed' | 'timeout' | 'failed' | 'cancelled' | string;
  count: number;
  messages?: number;
  attempts: number;
  error?: string;
  created_at: string;
  started_at?: string;
  sent_at?: string;
  completed_at?: string;
  updated_at: string;
  next_attempt_at?: string;
}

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

/** One history page centered around a search hit. GET /chat/history/context */
export const getHistoryContext = async (
  instanceToken: string,
  chat: string,
  messageId: string,
  limit = 50,
  direction?: 'older' | 'newer'
): Promise<HistoryContextResult> => {
  const response = await apiClient.get<{
    message: string;
    data: {
      messages?: HistoryMessage[];
      has_older?: boolean;
      has_newer?: boolean;
      target_message_id?: string;
    };
  }>('/chat/history/context', {
    ...asInstance(instanceToken),
    params: { chat, message_id: messageId, limit, ...(direction ? { direction } : {}) },
  });
  const data = response.data.data ?? {};
  return {
    messages: data.messages ?? [],
    hasOlder: Boolean(data.has_older),
    hasNewer: Boolean(data.has_newer),
    targetMessageId: data.target_message_id || messageId,
  };
};

export interface MediaGalleryParams {
  limit?: number;
  cursor?: HistoryCursor;
  type?: string;
  sender?: string;
  state?: string;
  from?: string;
  until?: string;
}

/** One filtered, keyset-paginated media gallery page. GET /chat/media-gallery */
export const getMediaGallery = async (
  instanceToken: string,
  chat: string,
  params: MediaGalleryParams = {}
): Promise<{ messages: HistoryMessage[]; hasMore: boolean; nextCursor?: HistoryCursor }> => {
  const response = await apiClient.get<{
    message: string;
    data: {
      messages?: HistoryMessage[];
      has_more?: boolean;
      next_cursor?: { before?: string; before_id?: string } | null;
    };
  }>('/chat/media-gallery', {
    ...asInstance(instanceToken),
    params: {
      chat,
      keyset: true,
      limit: params.limit ?? 60,
      ...(params.cursor
        ? { before: params.cursor.before, before_id: params.cursor.beforeId }
        : {}),
      ...(params.type ? { type: params.type } : {}),
      ...(params.sender ? { sender: params.sender } : {}),
      ...(params.state ? { state: params.state } : {}),
      ...(params.from ? { from: params.from } : {}),
      ...(params.until ? { until: params.until } : {}),
    },
  });
  const data = response.data.data ?? {};
  const cursor = data.next_cursor;
  return {
    messages: data.messages ?? [],
    hasMore: Boolean(data.has_more),
    nextCursor:
      cursor?.before && cursor.before_id
        ? { before: cursor.before, beforeId: cursor.before_id }
        : undefined,
  };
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
/** Resolve a message author / quoted sender to name, number and direct chat. */
export const getContactInfo = async (
  instanceToken: string,
  jid: string
): Promise<ContactInfoResult> => {
  const response = await apiClient.get<{ message: string; data: ContactInfoResult }>(
    '/chat/contact-info',
    { ...asInstance(instanceToken), params: { jid } }
  );
  return response.data.data;
};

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
  job_id?: string;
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

export const createHistorySyncJob = async (
  instanceToken: string,
  payload: {
    chat?: string;
    count?: number;
    messageInfo?: Record<string, unknown>;
    timestamp?: number;
  }
): Promise<HistorySyncJob> => {
  const response = await apiClient.post<{ message: string; data: HistorySyncJob }>(
    '/chat/history-sync/jobs',
    payload,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const listHistorySyncJobs = async (
  instanceToken: string
): Promise<HistorySyncJob[]> => {
  const response = await apiClient.get<{ message: string; data: HistorySyncJob[] }>(
    '/chat/history-sync/jobs',
    asInstance(instanceToken)
  );
  return response.data.data ?? [];
};

export const cancelHistorySyncJob = async (
  instanceToken: string,
  jobId: string
): Promise<HistorySyncJob> => {
  const response = await apiClient.delete<{ message: string; data: HistorySyncJob }>(
    `/chat/history-sync/jobs/${encodeURIComponent(jobId)}`,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const resumeHistorySyncJob = async (
  instanceToken: string,
  jobId: string
): Promise<HistorySyncJob> => {
  const response = await apiClient.post<{ message: string; data: HistorySyncJob }>(
    `/chat/history-sync/jobs/${encodeURIComponent(jobId)}/resume`,
    null,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const sendStatusText = async (
  instanceToken: string,
  text: string
): Promise<unknown> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/status/text',
    { text },
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const sendStatusMedia = async (
  instanceToken: string,
  payload: { file: File; type: 'image' | 'video'; caption?: string },
  onProgress?: (percent: number) => void
): Promise<unknown> => {
  const form = new FormData();
  form.append('type', payload.type);
  if (payload.caption) form.append('caption', payload.caption);
  form.append('file', payload.file, payload.file.name);
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/status/media',
    form,
    {
      headers: { apikey: instanceToken, 'Content-Type': null },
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

export const listMediaRecoveryJobs = async (
  instanceToken: string
): Promise<MediaRecoveryJob[]> => {
  const response = await apiClient.get<{ message: string; data: MediaRecoveryJob[] }>(
    '/chat/media-recovery/jobs',
    asInstance(instanceToken)
  );
  return response.data.data ?? [];
};

export const startMediaAudit = async (
  instanceToken: string,
  options: { chat?: string; limit?: number; recover?: boolean } = {}
): Promise<MediaAuditState> => {
  const response = await apiClient.post<{ message: string; data: MediaAuditState }>(
    '/chat/media-recovery/audit',
    options,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const getMediaAudit = async (
  instanceToken: string
): Promise<MediaAuditState> => {
  const response = await apiClient.get<{ message: string; data: MediaAuditState }>(
    '/chat/media-recovery/audit',
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const cancelMediaAudit = async (
  instanceToken: string
): Promise<MediaAuditState> => {
  const response = await apiClient.post<{ message: string; data: MediaAuditState }>(
    '/chat/media-recovery/audit/cancel',
    null,
    asInstance(instanceToken)
  );
  return response.data.data;
};

export const downloadChatMediaArchive = async (
  instanceToken: string,
  chat: string
): Promise<Blob> => {
  const response = await apiClient.get<Blob>('/chat/media-recovery/archive', {
    ...asInstance(instanceToken),
    params: { chat },
    responseType: 'blob',
    timeout: 0,
  });
  return response.data;
};
