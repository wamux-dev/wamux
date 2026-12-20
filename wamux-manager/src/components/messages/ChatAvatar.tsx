import { useEffect, useState } from 'react';
import { CircleDot, Users } from 'lucide-react';

import { useInView } from '@/hooks/useInView';
import { ApiError } from '@/services/api/client';
import * as messagesApi from '@/services/api/messages';
import { chatKind, jidUser } from '@/utils/chatTitle';

// Profile-picture URLs are cached. The empty string is a cached "no picture",
// so a contact without one is not re-requested every render.
const avatarCache = new Map<string, string>();
const MAX_AVATAR_CACHE_ENTRIES = 500;

function cacheAvatar(key: string, url: string) {
  avatarCache.delete(key);
  avatarCache.set(key, url);
  if (avatarCache.size > MAX_AVATAR_CACHE_ENTRIES) {
    const oldest = avatarCache.keys().next().value;
    if (oldest !== undefined) avatarCache.delete(oldest);
  }
}

// Batched fetching: a chat list mounts many rows at once, and one request
// per row bursts past the avatar limiter. Requests made within a short
// window coalesce into a single POST /user/avatars per instance token.
// Only definitive answers (a URL, or an empty URL with no error) enter the
// cache; per-item errors reject so callers can retry instead of caching a
// failure as "no picture".
const AVATAR_FLUSH_DELAY_MS = 50;

type AvatarWaiter = {
  resolve: (url: string) => void;
  reject: (err: unknown) => void;
};

const avatarWaiters = new Map<string, AvatarWaiter[]>();
const avatarQueuedByToken = new Map<string, Set<string>>();
let avatarFlushTimer: number | undefined;

function settleAvatarWaiters(token: string, jid: string, settle: (w: AvatarWaiter) => void) {
  const key = `${token}|${jid}`;
  const waiters = avatarWaiters.get(key);
  if (!waiters) return;
  avatarWaiters.delete(key);
  avatarQueuedByToken.get(token)?.delete(jid);
  for (const w of waiters) settle(w);
}

async function flushAvatarQueue() {
  avatarFlushTimer = undefined;
  for (const token of [...avatarQueuedByToken.keys()]) {
    const queued = avatarQueuedByToken.get(token);
    if (!queued || queued.size === 0) continue;
    const jids = [...queued];
    avatarQueuedByToken.set(token, new Set());
    try {
      const results = await messagesApi.getAvatars(token, jids, true);
      const byJid = new Map(results.map((r) => [r.jid, r]));
      // The backend answers in input order; pair by position when counts
      // match because the echoed jid can be normalized by validation
      // middleware (bare digits come back +-prefixed).
      const byPosition = results.length === jids.length;
      for (let i = 0; i < jids.length; i++) {
        const jid = jids[i];
        const result = byPosition ? results[i] : byJid.get(jid);
        if (!result) {
          settleAvatarWaiters(token, jid, (w) => w.reject(new ApiError('avatar result missing')));
        } else if (result.error) {
          settleAvatarWaiters(token, jid, (w) =>
            w.reject(
              new ApiError(`avatar fetch failed: ${result.error}`, {
                code: result.error === 'rate_limited' ? 'AVATAR_RATE_LIMITED' : undefined,
              })
            )
          );
        } else {
          const url = result.url ?? '';
          cacheAvatar(`${token}|${jid}`, url);
          settleAvatarWaiters(token, jid, (w) => w.resolve(url));
        }
      }
    } catch (err) {
      // Whole-batch failure (429 with AVATAR_RATE_LIMITED, 5xx, network):
      // reject this flight; the hook decides retry vs glyph.
      for (const jid of jids) {
        settleAvatarWaiters(token, jid, (w) => w.reject(err));
      }
    }
  }
}

function queueAvatar(token: string, jid: string): Promise<string> {
  const key = `${token}|${jid}`;
  const cached = avatarCache.get(key);
  if (cached !== undefined) return Promise.resolve(cached);
  return new Promise<string>((resolve, reject) => {
    const waiters = avatarWaiters.get(key);
    if (waiters) {
      waiters.push({ resolve, reject });
    } else {
      avatarWaiters.set(key, [{ resolve, reject }]);
      let queued = avatarQueuedByToken.get(token);
      if (!queued) {
        queued = new Set();
        avatarQueuedByToken.set(token, queued);
      }
      queued.add(jid);
    }
    if (avatarFlushTimer === undefined) {
      avatarFlushTimer = window.setTimeout(() => {
        void flushAvatarQueue();
      }, AVATAR_FLUSH_DELAY_MS);
    }
  });
}

function useChatAvatar(instanceToken: string, jid: string, enabled: boolean): string {
  const user = jidUser(jid);
  const key = `${instanceToken}|${jid}`;
  // Resolve the cached value during render so a known avatar paints on the
  // first pass, without an effect-driven extra render.
  const [src, setSrc] = useState(() => avatarCache.get(key) ?? '');
  const [lastKey, setLastKey] = useState(key);
  if (key !== lastKey) {
    setLastKey(key);
    setSrc(avatarCache.get(key) ?? '');
  }

  const [retry, setRetry] = useState(0);

  useEffect(() => {
    if (!enabled || !instanceToken || !user || user === '—') return;
    if (avatarCache.has(key)) return;
    let active = true;
    let timer: number | undefined;
    queueAvatar(instanceToken, jid)
      .then((url) => {
        if (active) setSrc(url);
      })
      .catch((err) => {
        // A rate-limit rejection is transient: retry a few times instead of
        // caching the failure as "no picture" for the whole session.
        if (err instanceof ApiError && err.code === 'AVATAR_RATE_LIMITED' && retry < 8) {
          // Jittered backoff: a whole chat list retries together, and a
          // lockstep retry just re-exhausts the per-minute budget.
          timer = window.setTimeout(
            () => {
              if (active) setRetry((r) => r + 1);
            },
            10000 + Math.random() * 8000
          );
          return;
        }
        // Not fetched (timeout or other transient): show the glyph now but
        // do not cache the failure — the next mount re-queues this chat.
        if (active) setSrc('');
      });
    return () => {
      active = false;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [key, instanceToken, jid, user, enabled, retry]);

  return src;
}

/**
 * A WhatsApp-like round avatar: the profile picture when there is one, the
 * group/initial glyph otherwise. Groups resolve through the same avatar
 * endpoint as contacts (verified live), fetched in batches with the rest
 * of the visible rows; channels keep the glyph because that endpoint
 * cannot resolve newsletter pictures, so fetching one only wastes work.
 */
export default function ChatAvatar({
  jid,
  token,
  label,
  size = 40,
}: {
  jid: string;
  token: string;
  label?: string;
  size?: number;
}) {
  const kind = chatKind(jid);
  const [ref, inView] = useInView<HTMLSpanElement>();
  const src = useChatAvatar(token, jid, kind !== 'channel' && kind !== 'status' && inView);
  const [failedSrc, setFailedSrc] = useState('');

  const initial = (label?.trim() || jidUser(jid)).charAt(0).toUpperCase() || '?';

  return (
    <span
      ref={ref}
      className="inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-xs font-semibold text-muted-foreground"
      style={{ width: size, height: size }}
      aria-hidden="true"
    >
      {src && failedSrc !== src ? (
        <img
          src={src}
          alt=""
          className="h-full w-full object-cover"
          loading="lazy"
          onError={() => setFailedSrc(src)}
        />
      ) : kind === 'status' ? (
        <CircleDot className="h-5 w-5" />
      ) : kind !== 'contact' ? (
        <Users className="h-5 w-5" />
      ) : (
        <span>{initial}</span>
      )}
    </span>
  );
}
