export interface CurlRequest {
  method: string;
  url: string;
  headers?: Record<string, string>;
  body?: unknown;
}

/** POSIX single-quote escaping for shell commands. */
function shellQuote(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`;
}

/**
 * Renders a request as a copy-pasteable curl command (POSIX shell). Bodies are
 * sent as JSON with --data-raw unless already a string.
 */
export function toCurl(req: CurlRequest): string {
  const parts = ['curl', '-X', req.method.toUpperCase(), shellQuote(req.url)];
  for (const [key, value] of Object.entries(req.headers ?? {})) {
    parts.push('-H', shellQuote(`${key}: ${value}`));
  }
  if (req.body !== undefined && req.body !== null) {
    const body =
      typeof req.body === 'string' ? req.body : JSON.stringify(req.body);
    parts.push('--data-raw', shellQuote(body));
  }
  return parts.join(' ');
}
