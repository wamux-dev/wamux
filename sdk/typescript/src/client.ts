import { WaMuxError } from './errors.js';
import type {
  AvatarBatchResult,
  AvatarInfo,
  ConnectConfig,
  CreateInstancePayload,
  HistoryOptions,
  InstanceSummary,
  SendContactPayload,
  SendLinkPayload,
  SendLocationPayload,
  SendMediaPayload,
  SendPollPayload,
  SendTextPayload,
} from './types.js';

export interface WaMuxOptions {
  baseUrl: string;
  /** Global admin key (instance CRUD, /server/stats). */
  apiKey?: string;
  /** Per-instance token (send/chat/message/user routes). */
  instanceToken?: string;
  /** Injectable fetch for tests or custom agents. Defaults to global fetch. */
  fetch?: typeof fetch;
}

interface Envelope<T> {
  message?: string;
  data: T;
  has_more?: boolean;
}

type Query = Record<string, string | number | boolean | undefined>;

const isEnvelope = (body: unknown): body is Envelope<unknown> =>
  typeof body === 'object' &&
  body !== null &&
  'data' in body &&
  'message' in body;

/**
 * WaMux API client. One `apikey` header authenticates everything; the
 * route group decides whether the global key or an instance token is
 * accepted, so construct either an admin client (`apiKey`) or an
 * instance client (`instanceToken`) — or derive scoped clients with
 * `withInstanceToken`.
 *
 * Responses are unwrapped from the `{message, data}` envelope when the
 * endpoint uses one; bare payloads pass through as-is. Non-2xx answers
 * throw {@link WaMuxError} with the API's stable `code` when present.
 */
export class WaMux {
  readonly baseUrl: string;
  private readonly defaultToken: string;
  private readonly fetchImpl: typeof fetch;

  constructor(options: WaMuxOptions) {
    const token = options.instanceToken ?? options.apiKey;
    if (!token) {
      throw new Error('WaMux: pass apiKey (admin) or instanceToken (per-instance)');
    }
    let baseUrl = options.baseUrl;
    while (baseUrl.endsWith('/')) {
      baseUrl = baseUrl.slice(0, -1);
    }
    this.baseUrl = baseUrl;
    this.defaultToken = token;
    this.fetchImpl = options.fetch ?? fetch;
  }

  /**
   * Escape hatch for endpoints without a dedicated method (groups,
   * newsletters, Cloud API, integrations): raw<T> is typed by the
   * generated ApiTypes (src/generated/types.ts, from the OpenAPI spec).
   * Envelope unwrapping and WaMuxError mapping apply as usual.
   */
  raw<T>(method: string, path: string, body?: unknown): Promise<T> {
    return this.request<T>(method, path, body !== undefined ? { json: body } : {});
  }

  /** A client scoped to one instance token (same base URL and fetch). */
  withInstanceToken(instanceToken: string): WaMux {
    return new WaMux({ baseUrl: this.baseUrl, instanceToken, fetch: this.fetchImpl });
  }

  private async requestRaw(
    method: string,
    path: string,
    opts: { json?: unknown; form?: FormData; query?: Query; token?: string } = {}
  ): Promise<unknown> {
    const url = new URL(this.baseUrl + path);
    if (opts.query) {
      for (const [key, value] of Object.entries(opts.query)) {
        if (value !== undefined) url.searchParams.set(key, String(value));
      }
    }
    const headers: Record<string, string> = {
      apikey: opts.token ?? this.defaultToken,
      accept: 'application/json',
    };
    const init: RequestInit = { method, headers };
    if (opts.form) {
      init.body = opts.form;
    } else if (opts.json !== undefined) {
      headers['content-type'] = 'application/json';
      init.body = JSON.stringify(opts.json);
    }

    const response = await this.fetchImpl(url.toString(), init);
    const text = await response.text();
    let parsed: unknown;
    try {
      parsed = text ? JSON.parse(text) : undefined;
    } catch {
      parsed = undefined;
    }
    if (!response.ok) {
      const body = parsed as { error?: string; message?: string; code?: string } | undefined;
      throw new WaMuxError(
        response.status,
        body?.error ?? body?.message ?? `WaMux request failed (${response.status})`,
        { code: body?.code, body: parsed }
      );
    }
    return parsed;
  }

  private async request<T>(
    method: string,
    path: string,
    opts?: Parameters<WaMux['requestRaw']>[2]
  ): Promise<T> {
    const body = await this.requestRaw(method, path, opts);
    return (isEnvelope(body) ? body.data : body) as T;
  }

  readonly server = {
    /** GET /server/ok — liveness. */
    ok: (): Promise<unknown> => this.request('GET', '/server/ok'),
    /** GET /server/health — compact readiness probe. */
    health: (): Promise<unknown> => this.request('GET', '/server/health'),
    /** GET /server/stats — admin key required. */
    stats: (): Promise<unknown> => this.request('GET', '/server/stats'),
  };

  readonly instances = {
    /** GET /instance/all — admin key required. */
    list: (): Promise<InstanceSummary[]> => this.request('GET', '/instance/all'),

    /** GET /instance/info/:id — admin key required. */
    get: (id: string): Promise<InstanceSummary> =>
      this.request('GET', `/instance/info/${encodeURIComponent(id)}`),

    /** POST /instance/create — admin key required. */
    create: (payload: CreateInstancePayload): Promise<unknown> =>
      this.request('POST', '/instance/create', { json: payload }),

    /** DELETE /instance/delete/:id — admin key required. */
    remove: (id: string): Promise<unknown> =>
      this.request('DELETE', `/instance/delete/${encodeURIComponent(id)}`),

    /** POST /instance/connect — instance token. Only set fields are sent;
     * an explicit empty webhookUrl clears the stored webhook. */
    connect: (config: ConnectConfig = {}): Promise<unknown> =>
      this.request('POST', '/instance/connect', { json: config }),

    /** GET /instance/qr — instance token. Returns the QR image (base64)
     * and/or the pairing code used to link by phone number. */
    qrcode: async (): Promise<{
      qrcode: string;
      code: string;
      paired?: boolean;
      connected?: boolean;
    }> => {
      const data = await this.request<Record<string, unknown>>('GET', '/instance/qr');
      return {
        qrcode: String(data.qrcode ?? data.Qrcode ?? ''),
        code: String(data.code ?? data.Code ?? ''),
        paired: data.paired as boolean | undefined,
        connected: data.connected as boolean | undefined,
      };
    },

    /** POST /instance/pair — instance token; returns the pairing code. */
    pair: async (config: { phone: string; subscribe?: string[] }): Promise<string> => {
      const data = await this.request<Record<string, unknown>>('POST', '/instance/pair', {
        json: { phone: config.phone, subscribe: config.subscribe ?? [] },
      });
      return String(data.PairingCode ?? data.pairingCode ?? '');
    },

    /** DELETE /instance/logout — instance token. */
    logout: (): Promise<unknown> => this.request('DELETE', '/instance/logout'),
  };

  readonly send = {
    /** POST /send/text — instance token. */
    text: (payload: SendTextPayload): Promise<unknown> =>
      this.request('POST', '/send/text', { json: payload }),

    /** POST /send/link — instance token. */
    link: (payload: SendLinkPayload): Promise<unknown> =>
      this.request('POST', '/send/link', { json: payload }),

    /**
     * POST /send/media — instance token. With `file`, the upload goes as
     * multipart/form-data (the large-file path); with `url` (remote URL
     * or base64 data) as JSON.
     */
    media: (payload: SendMediaPayload): Promise<unknown> => {
      if (payload.file !== undefined) {
        const form = new FormData();
        form.append('number', payload.number);
        form.append('type', payload.type);
        if (payload.caption) form.append('caption', payload.caption);
        const filename = payload.filename ?? 'file';
        if (payload.filename) form.append('filename', payload.filename);
        if (payload.id) form.append('id', payload.id);
        if (payload.quoted?.messageId) {
          form.append('quoted.messageId', payload.quoted.messageId);
          if (payload.quoted.participant)
            form.append('quoted.participant', payload.quoted.participant);
        }
        const blob =
          payload.file instanceof Uint8Array
            ? new Blob([new Uint8Array(payload.file)])
            : payload.file;
        form.append('file', blob, filename);
        return this.request('POST', '/send/media', { form });
      }
      const { file: _file, ...json } = payload;
      return this.request('POST', '/send/media', { json });
    },

    /** POST /send/contact — instance token. `contacts` with 2+ entries
     * sends one multi-contact message; `vcard` is the legacy single card. */
    contact: (payload: SendContactPayload): Promise<unknown> =>
      this.request('POST', '/send/contact', { json: payload }),

    /** POST /send/poll — instance token. */
    poll: (payload: SendPollPayload): Promise<unknown> =>
      this.request('POST', '/send/poll', { json: payload }),

    /** POST /send/location — instance token. */
    location: (payload: SendLocationPayload): Promise<unknown> =>
      this.request('POST', '/send/location', { json: payload }),
  };

  readonly chat = {
    /** GET /chat/chats — instance token. */
    list: (opts: { limit?: number } = {}): Promise<unknown[]> =>
      this.request('GET', '/chat/chats', { query: { limit: opts.limit ?? 50 } }),

    /**
     * GET /chat/history — instance token. Newest first; the page carries
     * a `hasMore` flag (from the envelope's has_more / page-full rule).
     */
    history: async (
      chatJid: string,
      opts: HistoryOptions = {}
    ): Promise<unknown[] & { hasMore: boolean }> => {
      const body = await this.requestRaw('GET', '/chat/history', {
        query: {
          chat: chatJid,
          limit: opts.limit ?? 50,
          before: opts.before,
          beforeId: opts.beforeId,
          after: opts.after,
          type: opts.type,
        },
      });
      const envelope = isEnvelope(body) ? (body as Envelope<unknown[]>) : undefined;
      const messages = (envelope ? envelope.data : (body as unknown[])) ?? [];
      const limit = opts.limit ?? 50;
      const hasMore = envelope?.has_more ?? messages.length >= limit;
      return Object.assign(messages, { hasMore });
    },

    /** GET /chat/contacts — instance token. */
    contacts: (): Promise<unknown[]> => this.request('GET', '/chat/contacts'),

    /** POST /chat/read — instance token; advances the chat read position. */
    markRead: (chatJid: string, timestamp?: string | number): Promise<unknown> =>
      this.request('POST', '/chat/read', { json: { chat: chatJid, timestamp } }),
  };

  readonly message = {
    /** POST /message/react — instance token. Empty reaction removes it. */
    react: (payload: {
      number: string;
      id: string;
      reaction: string;
      fromMe?: boolean;
      participant?: string;
    }): Promise<unknown> => this.request('POST', '/message/react', { json: payload }),

    /** POST /message/edit — instance token. Edits own text/media-caption
     * messages within WhatsApp's window. */
    edit: (payload: { chat: string; message: string; messageId: string }): Promise<unknown> =>
      this.request('POST', '/message/edit', { json: payload }),

    /** POST /message/delete — instance token. Delete-for-everyone. */
    remove: (payload: { chat: string; messageId: string }): Promise<unknown> =>
      this.request('POST', '/message/delete', { json: payload }),

    /** POST /message/downloadmedia — instance token; returns the media
     * payload (data URL) for a stored message id. */
    downloadMedia: (id: string): Promise<unknown> =>
      this.request('POST', '/message/downloadmedia', { json: { id } }),
  };

  readonly user = {
    /** POST /user/info — instance token; number or list of numbers. */
    info: (numbers: string | string[]): Promise<unknown> =>
      this.request('POST', '/user/info', { json: { number: numbers } }),

    /** POST /user/check — instance token; number or list of numbers. */
    check: (numbers: string | string[]): Promise<unknown> =>
      this.request('POST', '/user/check', { json: { number: numbers } }),

    /** POST /user/avatar — instance token. Null when no picture is set. */
    avatar: (number: string, preview = true): Promise<AvatarInfo | null> =>
      this.request('POST', '/user/avatar', { json: { number, preview } }),

    /** POST /user/avatars — instance token; up to 100 numbers, results in
     * input order. Empty url with no error means no picture. */
    avatars: (numbers: string[], preview = true): Promise<AvatarBatchResult[]> =>
      this.request('POST', '/user/avatars', { json: { number: numbers, preview } }),

    /** POST /user/block — instance token. */
    block: (number: string): Promise<unknown> =>
      this.request('POST', '/user/block', { json: { number } }),

    /** POST /user/unblock — instance token. */
    unblock: (number: string): Promise<unknown> =>
      this.request('POST', '/user/unblock', { json: { number } }),
  };
}
