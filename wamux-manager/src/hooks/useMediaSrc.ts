import { useEffect, useState } from 'react';
import * as messagesApi from '@/services/api/messages';

// Resolved blob URLs are cached so re-renders and re-mounts do not refetch.
// The cache is bounded and active entries are reference-counted: an entry is
// only evicted (and its blob URL revoked) once no mounted hook is using it.
type MediaCacheEntry = {
  url: string;
  refs: number;
  lastUsed: number;
};

const MAX_MEDIA_CACHE_ENTRIES = 128;
const mediaObjectUrlCache = new Map<string, MediaCacheEntry>();
let accessClock = 0;

function touch(key: string, entry: MediaCacheEntry) {
  entry.lastUsed = ++accessClock;
  mediaObjectUrlCache.delete(key);
  mediaObjectUrlCache.set(key, entry);
}

function trimMediaCache() {
  while (mediaObjectUrlCache.size > MAX_MEDIA_CACHE_ENTRIES) {
    let victimKey = '';
    let victim: MediaCacheEntry | undefined;
    for (const [key, entry] of mediaObjectUrlCache) {
      if (entry.refs > 0) continue;
      if (!victim || entry.lastUsed < victim.lastUsed) {
        victimKey = key;
        victim = entry;
      }
    }
    if (!victim) return;
    mediaObjectUrlCache.delete(victimKey);
    URL.revokeObjectURL(victim.url);
  }
}

function acquireCached(key: string): MediaCacheEntry | undefined {
  const entry = mediaObjectUrlCache.get(key);
  if (!entry) return undefined;
  entry.refs += 1;
  touch(key, entry);
  return entry;
}

function releaseCached(key: string) {
  const entry = mediaObjectUrlCache.get(key);
  if (!entry) return;
  entry.refs = Math.max(0, entry.refs - 1);
  trimMediaCache();
}

function storeCached(key: string, url: string): MediaCacheEntry {
  const entry: MediaCacheEntry = { url, refs: 1, lastUsed: ++accessClock };
  mediaObjectUrlCache.set(key, entry);
  trimMediaCache();
  return entry;
}

/** Test-only helper: clears all cached blob URLs and revokes them. */
export function clearMediaObjectUrlCache() {
  for (const entry of mediaObjectUrlCache.values()) {
    URL.revokeObjectURL(entry.url);
  }
  mediaObjectUrlCache.clear();
}

function isAbsoluteUrl(url: string): boolean {
  return url.startsWith('http://') || url.startsWith('https://');
}

export interface MediaSrcState {
  src: string;
  loading: boolean;
  failed: boolean;
}

function initialState(mediaUrl: string, token: string): MediaSrcState {
  if (!mediaUrl) return { src: '', loading: false, failed: false };
  if (isAbsoluteUrl(mediaUrl)) return { src: mediaUrl, loading: false, failed: false };
  if (!token) return { src: '', loading: false, failed: true };

  const cached = mediaObjectUrlCache.get(`${token}|${mediaUrl}`);
  if (cached !== undefined) return { src: cached.url, loading: false, failed: false };
  return { src: '', loading: true, failed: false };
}

/**
 * Resolve a message's `media_url` into something an <img>/<video>/<a> can use.
 * Absolute object-store URLs are used as-is; API paths (`/chat/media/<id>`) are
 * fetched with the instance token and turned into a blob URL.
 */
export function useMediaSrc(mediaUrl: string, token: string): MediaSrcState {
  const cacheKey = `${token}|${mediaUrl}`;
  const absolute = isAbsoluteUrl(mediaUrl);
  const [state, setState] = useState<MediaSrcState>(() =>
    initialState(mediaUrl, token)
  );
  const [lastKey, setLastKey] = useState(cacheKey);

  // Re-resolve during render when the target changes, so a cached image paints
  // immediately instead of waiting for an effect round-trip.
  if (cacheKey !== lastKey) {
    setLastKey(cacheKey);
    setState(initialState(mediaUrl, token));
  }

  useEffect(() => {
    if (!mediaUrl || absolute || !token) return;
    if (acquireCached(cacheKey)) {
      return () => releaseCached(cacheKey);
    }

    let active = true;
    let held = false;
    messagesApi
      .fetchMediaObjectUrl(token, mediaUrl)
      .then((url) => {
        if (!active) {
          URL.revokeObjectURL(url);
          return;
        }
        const existing = mediaObjectUrlCache.get(cacheKey);
        if (existing) {
          // Another hook filled the cache while this request was in flight.
          URL.revokeObjectURL(url);
          existing.refs += 1;
          touch(cacheKey, existing);
          held = true;
          setState({ src: existing.url, loading: false, failed: false });
          return;
        }
        const entry = storeCached(cacheKey, url);
        held = true;
        setState({ src: entry.url, loading: false, failed: false });
      })
      .catch(() => {
        if (active) setState({ src: '', loading: false, failed: true });
      });

    return () => {
      active = false;
      if (held) releaseCached(cacheKey);
    };
  }, [cacheKey, mediaUrl, token, absolute]);

  return state;
}
