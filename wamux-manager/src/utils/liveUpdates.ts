import type { ChatSummary, HistoryMessage, InstanceEvent } from '@/types/messages';
import type { HistoryPageArray } from '@/services/api/messages';
import type { ThreadData } from '@/utils/chatThread';

type Obj = Record<string, unknown>;

const asObj = (value: unknown): Obj =>
  value && typeof value === 'object' && !Array.isArray(value) ? (value as Obj) : {};

const asText = (value: unknown): string =>
  typeof value === 'string' ? value : typeof value === 'number' ? String(value) : '';

const asNumber = (value: unknown): number | undefined => {
  const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
  return Number.isFinite(n) ? n : undefined;
};

const asBool = (value: unknown): boolean | undefined => {
  if (typeof value === 'boolean') return value;
  if (typeof value === 'string') {
    if (value === 'true') return true;
    if (value === 'false') return false;
  }
  return undefined;
};

const firstBool = (...values: unknown[]): boolean => {
  for (const value of values) {
    const b = asBool(value);
    if (b !== undefined) return b;
  }
  return false;
};

const firstName = (...values: unknown[]): string => {
  for (const value of values) {
    const text = asText(value);
    if (text) return text;
  }
  return '';
};

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

/** Normalizes an event timestamp to the history's "YYYY-MM-DD HH:MM:SS" form. */
export function eventDbTimestamp(value: unknown): string {
  let date: Date | null = null;
  if (typeof value === 'number' && Number.isFinite(value)) {
    date = new Date(value > 1e12 ? value : value * 1000);
  } else if (typeof value === 'string' && value.trim()) {
    const trimmed = value.trim();
    if (/^\d+$/.test(trimmed)) {
      const n = Number(trimmed);
      date = new Date(n > 1e12 ? n : n * 1000);
    } else {
      // The server stores the wall-clock part of the event time (for example
      // 10:00:00Z or 07:00:00-03:00 both keep their own local digits); mirror
      // that instead of shifting the event into UTC.
      const wallClock = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2}:\d{2})/.exec(trimmed);
      if (wallClock) return `${wallClock[1]} ${wallClock[2]}`;
      date = new Date(trimmed);
    }
  }
  if (!date || Number.isNaN(date.getTime())) {
    const now = new Date();
    return `${now.getUTCFullYear()}-${pad2(now.getUTCMonth() + 1)}-${pad2(now.getUTCDate())} ${pad2(now.getUTCHours())}:${pad2(now.getUTCMinutes())}:${pad2(now.getUTCSeconds())}`;
  }
  return `${date.getUTCFullYear()}-${pad2(date.getUTCMonth() + 1)}-${pad2(date.getUTCDate())} ${pad2(date.getUTCHours())}:${pad2(date.getUTCMinutes())}:${pad2(date.getUTCSeconds())}`;
}

const STATUS_RANK: Record<string, number> = {
  Delivered: 1,
  Read: 2,
  Played: 3,
};

export function forwardStatus(current: string, next: string): string {
  if (!next) return current;
  if (!current) return next;
  return (STATUS_RANK[next] ?? 0) > (STATUS_RANK[current] ?? 0) ? next : current;
}

interface ParsedContent {
  type: string;
  text: string;
  quotedId: string;
  mediaUrl: string;
  mimetype: string;
  fileName: string;
  fileSize?: number;
  forwarded: boolean;
}

function contextOf(body: Obj): Obj {
  return asObj(body.contextInfo);
}

const MEDIA_KEYS: Array<[string, string]> = [
  ['imageMessage', 'image'],
  ['videoMessage', 'video'],
  ['ptvMessage', 'video'],
  ['documentMessage', 'document'],
  ['audioMessage', 'audio'],
  ['stickerMessage', 'sticker'],
];

function parseContent(body: Obj): ParsedContent | null {
  const base = (type: string, text = '', nested?: Obj): ParsedContent => {
    const context = asObj(nested?.contextInfo);
    return {
      type,
      text,
      quotedId: firstName(context.stanzaID, context.stanzaId),
      mediaUrl: '',
      mimetype: '',
      fileName: '',
      fileSize: undefined,
      forwarded: firstBool(context.isForwarded, context.IsForwarded),
    };
  };

  if (body.protocolMessage || body.reactionMessage || body.albumMessage || body.pollUpdateMessage) {
    return null;
  }

  const conversation = asText(body.conversation);
  if (conversation) return base('text', conversation);

  const extended = asObj(body.extendedTextMessage);
  if (Object.keys(extended).length > 0) {
    return base('text', asText(extended.text));
  }

  for (const [key, type] of MEDIA_KEYS) {
    const nested = asObj(body[key]);
    if (Object.keys(nested).length === 0) continue;
    const mediaUrl = firstName(body.mediaUrl, body.media_url);
    // Without a stored URL the history row is not complete yet; let the caller
    // fall back to refreshing the newest page for this media event.
    if (!mediaUrl) return null;
    const parsed = base(type, firstName(nested.caption), nested);
    parsed.mediaUrl = mediaUrl;
    parsed.mimetype = firstName(body.mimetype, nested.mimetype, nested.Mimetype);
    parsed.fileName = firstName(nested.fileName, nested.file_name);
    parsed.fileSize = asNumber(
      nested.fileLength ?? nested.fileSize ?? nested.file_length ?? nested.file_size
    );
    return parsed;
  }

  const location = asObj(body.locationMessage);
  if (Object.keys(location).length > 0) {
    const parsed = base('location', firstName(location.name, location.address), location);
    parsed.quotedId = firstName(parsed.quotedId, contextOf(location).stanzaID);
    return parsed;
  }

  const contact = asObj(body.contactMessage);
  if (Object.keys(contact).length > 0) {
    return base('contact', firstName(contact.displayName), contact);
  }

  const contacts = asObj(body.contactsArrayMessage);
  if (Object.keys(contacts).length > 0) {
    const first = asObj(Array.isArray(contacts.contacts) ? contacts.contacts[0] : undefined);
    return base(
      'contact',
      firstName(contacts.displayName, first.displayName),
      contacts
    );
  }

  for (const [key, type, field] of [
    ['pollCreationMessage', 'poll', 'name'],
    ['pollCreationMessageV2', 'poll', 'name'],
    ['pollCreationMessageV3', 'poll', 'name'],
    ['eventMessage', 'event', 'name'],
  ]) {
    const nested = asObj(body[key]);
    if (Object.keys(nested).length > 0) return base(type, asText(nested[field]), nested);
  }

  const product = asObj(body.productMessage);
  if (Object.keys(product).length > 0) {
    const inner = asObj(product.product);
    return base('product', firstName(inner.title), product);
  }

  for (const [key, type, field] of [
    ['buttonsResponseMessage', 'buttons_response', 'selectedDisplayText'],
    ['templateButtonReplyMessage', 'buttons_response', 'selectedDisplayText'],
    ['listResponseMessage', 'list_response', 'title'],
    ['buttonsMessage', 'buttons', 'contentText'],
    ['listMessage', 'list', 'description'],
  ]) {
    const nested = asObj(body[key]);
    if (Object.keys(nested).length > 0) return base(type, asText(nested[field]), nested);
  }

  const interactive = asObj(body.interactiveMessage);
  if (Object.keys(interactive).length > 0) {
    const inner = asObj(interactive.body);
    return base('interactive', firstName(inner.text), interactive);
  }

  return null;
}

/** Chat JID carried by a Message/SendMessage event, if it can be read. */
export function eventChatJid(event: InstanceEvent): string {
  if (event.event !== 'Message' && event.event !== 'SendMessage') return '';
  const data = asObj(event.data);
  const info = asObj(data.Info);
  const key = asObj(data.key);
  const isFromMe = firstBool(info.IsFromMe, info.isFromMe, data.IsFromMe, key.fromMe);
  const ownChat = firstName(data.Chat, data.chat, data.Recipient, data.recipient);
  const infoChat = firstName(info.Chat, info.chat, key.remoteJid, data.remoteJid, data.from);
  return isFromMe ? ownChat || infoChat : infoChat || ownChat;
}

/**
 * Converts a live Message/SendMessage event into a history row for optimistic
 * insertion. Returns null for events whose stored form is not known from the
 * payload (media without its stored URL, edits, revokes, reactions, polls...),
 * so the caller can fall back to fetching the newest page.
 */
export function eventToHistoryMessage(
  event: InstanceEvent,
  instanceId: string
): HistoryMessage | null {
  if (event.event !== 'Message' && event.event !== 'SendMessage') return null;
  const data = asObj(event.data);
  const info = asObj(data.Info);
  const key = asObj(data.key);
  const hint = firstName(data.messageType, data.MessageType).toLowerCase();
  if (
    hint === 'edit' ||
    hint === 'revoke' ||
    hint === 'delete' ||
    hint === 'reaction' ||
    hint === 'album' ||
    hint === 'poll_update' ||
    hint === 'view_once_unavailable' ||
    hint === 'unknown'
  ) {
    return null;
  }
  if (firstBool(data.IsEdit, data.isEdit, data.IsRevoke, data.isRevoke)) {
    return null;
  }

  const messageId = firstName(info.ID, info.id, data.id, key.id);
  const chat = eventChatJid(event);
  if (!messageId || !chat) return null;

  const messageBody = asObj(data.Message);
  const body = Object.keys(messageBody).length > 0 ? messageBody : asObj(data.message);
  if (Object.keys(body).length === 0) return null;
  const content = parseContent(body);
  if (!content) return null;

  const isFromMe = firstBool(info.IsFromMe, info.isFromMe, data.IsFromMe, key.fromMe);
  const sender = firstName(
    info.Sender,
    info.sender,
    info.Participant,
    info.participant,
    key.participant,
    chat
  );
  const quotedId =
    content.quotedId ||
    firstName(asObj(data.quoted).stanzaID, asObj(data.quoted).stanzaId);
  const timestamp = eventDbTimestamp(
    info.Timestamp ??
      info.timestamp ??
      data.messageTimestamp ??
      data.message_timestamp ??
      key.timestamp ??
      event.raw?.timestamp
  );

  return {
    id: messageId,
    message_id: messageId,
    instance_id: instanceId,
    timestamp,
    status: isFromMe ? 'Sent' : 'Received',
    source: chat.split(/[@:]/)[0] ?? '',
    chat_jid: chat,
    sender_jid: sender,
    message_type: content.type,
    text_content: content.text,
    media_url: content.mediaUrl,
    media_mimetype: content.mimetype,
    quoted_message_id: quotedId,
    is_from_me: isFromMe,
    ...(content.fileName ? { file_name: content.fileName } : {}),
    ...(content.fileSize !== undefined ? { file_size: content.fileSize } : {}),
    ...(content.forwarded ? { is_forwarded: true } : {}),
  };
}

/** Reads the message IDs and forward status from a Receipt event. */
export function receiptUpdate(event: InstanceEvent): { ids: string[]; status: string } | null {
  if (event.event !== 'Receipt') return null;
  const data = asObj(event.data);
  const raw = asObj(event.raw);
  const rawData = asObj(raw.data);
  const rawIds = data.MessageIDs ?? data.messageIds ?? rawData.MessageIDs ?? rawData.messageIds;
  if (!Array.isArray(rawIds)) return null;
  const ids = rawIds.filter((id): id is string => typeof id === 'string' && id.length > 0);
  if (ids.length === 0) return null;
  const state = firstName(raw.state, data.state, rawData.state, data.Type, rawData.Type, data.type)
    .toLowerCase();
  const status = state.includes('played')
    ? 'Played'
    : state.includes('read')
      ? 'Read'
      : state.includes('delivered')
        ? 'Delivered'
        : '';
  return status ? { ids, status } : null;
}

function isOlder(a: HistoryMessage, b: HistoryMessage): boolean {
  if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp;
  return a.id < b.id;
}

function keepPageMeta(from: HistoryMessage[], to: HistoryMessage[]): HistoryPageArray {
  const hasMore = (from as HistoryPageArray).hasMore;
  const out = to as HistoryPageArray;
  return hasMore === undefined ? out : Object.assign(out, { hasMore });
}

function mergeMessage(existing: HistoryMessage, incoming: HistoryMessage): HistoryMessage {
  const merged: HistoryMessage = {
    ...existing,
    ...incoming,
    id: existing.id,
    status: forwardStatus(existing.status, incoming.status),
    media_url: incoming.media_url || existing.media_url,
    media_mimetype: incoming.media_mimetype || existing.media_mimetype,
    file_name: incoming.file_name || existing.file_name,
    file_size: incoming.file_size ?? existing.file_size,
    file_thumbnail: incoming.file_thumbnail ?? existing.file_thumbnail,
    quoted_message_id: incoming.quoted_message_id || existing.quoted_message_id,
    sender_jid: incoming.sender_jid || existing.sender_jid,
  };
  const keys = Object.keys(merged) as Array<keyof HistoryMessage>;
  if (keys.every((key) => merged[key] === existing[key])) return existing;
  return merged;
}

/**
 * Folds one live message into a loaded thread. New rows join the newest page
 * in sorted order; an existing message_id is merged in place across pages,
 * keeping the server row's id and only moving its status forward.
 */
export function mergeLiveMessageThread(
  data: ThreadData | undefined,
  incoming: HistoryMessage
): ThreadData | undefined {
  if (!data || data.pages.length === 0) return data;

  let found = false;
  let changed = false;
  const pages = data.pages.map((page) => {
    const index = page.findIndex((m) => m.message_id === incoming.message_id);
    if (index < 0) return page;
    found = true;
    const merged = mergeMessage(page[index], incoming);
    if (merged === page[index]) return page;
    changed = true;
    const copy = page.slice();
    copy[index] = merged;
    return keepPageMeta(page, copy);
  });
  if (found) {
    return changed ? { ...data, pages } : data;
  }

  const first = data.pages[0];
  const nextFirst = [...first];
  let index = nextFirst.findIndex((m) => isOlder(m, incoming));
  if (index < 0) index = nextFirst.length;
  nextFirst.splice(index, 0, incoming);
  return {
    ...data,
    pages: [keepPageMeta(first, nextFirst), ...data.pages.slice(1)],
  };
}

/** Applies a forward-only status update to matching messages across loaded pages. */
export function patchThreadStatuses(
  data: ThreadData | undefined,
  ids: readonly string[],
  status: string
): ThreadData | undefined {
  if (!data || data.pages.length === 0 || ids.length === 0) return data;
  const idSet = new Set(ids);
  let changed = false;
  const pages = data.pages.map((page) => {
    let pageChanged = false;
    const next = page.map((m) => {
      if (!idSet.has(m.message_id)) return m;
      const nextStatus = forwardStatus(m.status, status);
      if (nextStatus === m.status) return m;
      pageChanged = true;
      changed = true;
      return { ...m, status: nextStatus };
    });
    return pageChanged ? keepPageMeta(page, next) : page;
  });
  return changed ? { ...data, pages } : data;
}

/**
 * Patches the conversation-list summary for a live message. Returns null when
 * the chat is not in the loaded list, so the caller can refresh the list once.
 */
export function applyLiveMessageToChats(
  chats: ChatSummary[],
  message: HistoryMessage,
  activeChat = ''
): ChatSummary[] | null {
  const index = chats.findIndex((c) => c.chat_jid === message.chat_jid);
  if (index < 0) return null;
  const existing = chats[index];
  const duplicate = existing.last_message_id === message.message_id;
  // A late/out-of-order event for an older message must not replace the
  // conversation's current preview or send it to the top of the list.
  if (!duplicate && existing.last_timestamp && message.timestamp < existing.last_timestamp) {
    return chats;
  }
  const patch: Partial<ChatSummary> = {
    last_message_id: message.message_id,
    last_timestamp: message.timestamp,
    last_message_type: message.message_type,
    last_text_content: message.text_content,
    last_status: duplicate
      ? forwardStatus(existing.last_status, message.status)
      : message.status,
    last_media_url: message.media_url,
    last_sender_jid: message.sender_jid,
    last_from_me: message.is_from_me,
    message_count: duplicate ? existing.message_count : existing.message_count + 1,
  };
  if (!message.is_from_me && message.chat_jid !== activeChat) {
    patch.unread_count = duplicate ? existing.unread_count ?? 0 : (existing.unread_count ?? 0) + 1;
  }
  const updated: ChatSummary = { ...existing, ...patch };
  const same = (Object.keys(patch) as Array<keyof ChatSummary>).every(
    (key) => updated[key] === existing[key]
  );
  if (same) return chats;
  const rest = chats.filter((_, i) => i !== index);
  return [updated, ...rest];
}

/** Applies a receipt's forward status to matching chat-list previews. */
export function applyReceiptToChats(
  chats: ChatSummary[],
  ids: readonly string[],
  status: string
): ChatSummary[] {
  const idSet = new Set(ids);
  let changed = false;
  const next = chats.map((chat) => {
    if (!idSet.has(chat.last_message_id)) return chat;
    const nextStatus = forwardStatus(chat.last_status, status);
    if (nextStatus === chat.last_status) return chat;
    changed = true;
    return { ...chat, last_status: nextStatus };
  });
  return changed ? next : chats;
}
