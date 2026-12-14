/** Wire types for the SDK's core surface. Payloads stay permissive:
 * unknown fields pass through untouched (the server ignores or echoes
 * them per-endpoint), so interfaces model the common fields and allow
 * extras via index signatures where the Go structs have many optional
 * knobs (delay, mentions, quoted, ...). */

export interface Quoted {
  messageId: string;
  participant?: string;
  message?: string;
}

export interface VCard {
  fullName: string;
  phone: string;
  organization?: string;
}

/** Loose instance record as returned by /instance/all and friends. */
export interface InstanceSummary {
  id?: string;
  name?: string;
  token?: string;
  connected?: boolean;
  connectionStatus?: string;
  jid?: string;
  [key: string]: unknown;
}

export interface CreateInstancePayload {
  instanceName: string;
  [key: string]: unknown;
}

/** Only fields actually set should be sent: on /instance/connect an
 * explicit empty webhookUrl clears the stored webhook (see the manager
 * client for the same rule). */
export interface ConnectConfig {
  webhookUrl?: string;
  subscribe?: string[];
  phone?: string;
  rabbitmqEnable?: string;
  websocketEnable?: string;
  natsEnable?: string;
  kafkaEnable?: string;
  sqsEnable?: string;
  sendDelayMs?: number;
  sendJitterMs?: number;
  alwaysOnline?: boolean;
  rejectCall?: boolean;
  readMessages?: boolean;
  ignoreGroups?: boolean;
  ignoreStatus?: boolean;
  [key: string]: unknown;
}

export interface SendTextPayload {
  number: string;
  text: string;
  quoted?: Quoted;
  [key: string]: unknown;
}

export interface SendLinkPayload {
  number: string;
  text?: string;
  title?: string;
  url: string;
  description?: string;
  imgUrl?: string;
  [key: string]: unknown;
}

export interface SendMediaPayload {
  number: string;
  /** image | video | gif | audio | document | ptv */
  type: string;
  caption?: string;
  filename?: string;
  id?: string;
  quoted?: Quoted;
  /** File bytes or Blob: sent as multipart/form-data (the large-file path). */
  file?: Blob | Uint8Array;
  /** Remote URL or base64 data: sent as JSON when no file is given. */
  url?: string;
  [key: string]: unknown;
}

export interface SendContactPayload {
  number: string;
  /** Single card (legacy shape). Mutually exclusive with `contacts`. */
  vcard?: VCard;
  /** 2+ entries send one multi-contact message; 1 keeps the single shape. */
  contacts?: VCard[];
  displayName?: string;
  [key: string]: unknown;
}

export interface SendPollPayload {
  number: string;
  question: string;
  options: string[];
  maxAnswer?: number;
  [key: string]: unknown;
}

export interface SendLocationPayload {
  number: string;
  latitude: number;
  longitude: number;
  name?: string;
  address?: string;
  [key: string]: unknown;
}

export interface HistoryOptions {
  limit?: number;
  /** Cursor timestamp (legacy) / ISO timestamp. */
  before?: string | number;
  beforeId?: string;
  after?: string | number;
  type?: string;
}

export interface AvatarInfo {
  url: string;
  id?: string;
  type?: string;
}

export interface AvatarBatchResult {
  jid: string;
  url?: string;
  id?: string;
  type?: string;
  /** rate_limited | timeout | error — entry was not fetched. */
  error?: string;
}
