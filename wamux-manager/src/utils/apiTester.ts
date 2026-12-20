const PATH_PARAMETER = /\{([^{}]+)\}/g;

/** Names used by `{placeholder}` segments in an OpenAPI path template. */
export function pathParamNames(template: string): string[] {
  const names: string[] = [];
  for (const match of template.matchAll(PATH_PARAMETER)) {
    if (!names.includes(match[1])) names.push(match[1]);
  }
  return names;
}

/**
 * Fill an OpenAPI path template and append query parameters.
 *
 * Missing path values are reported instead of being replaced with an empty
 * string: `/ai/{id}` must never turn into `/ai/`, which the server cannot route
 * to the intended endpoint. Placeholders stay in `path` so callers can show or
 * log what still needs a value.
 */
export function buildRequestPath(
  template: string,
  pathParams: Record<string, string>,
  queryParams: Record<string, string>,
): { path: string; missing: string[] } {
  const missing: string[] = [];
  const path = template.replace(PATH_PARAMETER, (placeholder, name: string) => {
    const value = pathParams[name];
    if (value === undefined || value.trim() === '') {
      if (!missing.includes(name)) missing.push(name);
      return placeholder;
    }
    return encodeURIComponent(value);
  });

  const search = new URLSearchParams();
  for (const [name, value] of Object.entries(queryParams)) {
    if (value !== '') search.append(name, value);
  }
  const query = search.toString();
  return { path: query ? `${path}?${query}` : path, missing };
}

/**
 * Convert Axios response headers to a plain record for display.
 *
 * AxiosHeaders has `toJSON()` but intentionally has no `forEach()`; calling
 * the latter used to turn every response (including a normal 404) into a
 * client-side "forEach is not a function" error. Accept plain objects too.
 */
export function headersToRecord(rawHeaders: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  if (!rawHeaders || typeof rawHeaders !== 'object') return out;

  try {
    const toJSON = (rawHeaders as { toJSON?: () => unknown }).toJSON;
    const source =
      typeof toJSON === 'function' ? toJSON.call(rawHeaders) : rawHeaders;
    if (!source || typeof source !== 'object') return out;

    for (const [name, value] of Object.entries(source)) {
      if (value === undefined || value === null) continue;
      out[name] = Array.isArray(value) ? value.map(String).join(', ') : String(value);
    }
  } catch {
    // Response headers are diagnostic only; never hide the response body just
    // because a custom transport returned an unusual headers object.
  }
  return out;
}
