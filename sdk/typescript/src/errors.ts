/**
 * Error thrown for non-2xx WaMux responses. `code` carries the stable
 * machine-readable tag the API returns (e.g. "AVATAR_RATE_LIMITED",
 * "CHATWOOT_CONFIG_EXISTS") when present; `body` is the parsed payload.
 */
export class WaMuxError extends Error {
  readonly status: number;
  readonly code?: string;
  readonly body?: unknown;

  constructor(status: number, message: string, options?: { code?: string; body?: unknown }) {
    super(message);
    this.name = 'WaMuxError';
    this.status = status;
    this.code = options?.code;
    this.body = options?.body;
  }
}
