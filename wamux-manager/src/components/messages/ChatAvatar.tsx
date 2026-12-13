import { useEffect, useState } from 'react';
import { Users } from 'lucide-react';

import { useInView } from '@/hooks/useInView';
import { ApiError } from '@/services/api/client';
import * as messagesApi from '@/services/api/messages';
import { chatKind, jidUser } from '@/utils/chatTitle';

// Profile-picture URLs are cached. The empty string is a cached "no picture",
// so a contact without one is not re-requested every render.
const avatarCache = new Map<string, string>();

function useChatAvatar(
  instanceToken: string,
  jid: string,
  enabled: boolean
): string {
  const user = jidUser(jid);
  const key = `${instanceToken}|${user}`;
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
    messagesApi
      .getAvatar(instanceToken, user)
      .then((url) => {
        avatarCache.set(key, url);
        if (active) setSrc(url);
      })
      .catch((err) => {
        // A rate-limit rejection is transient: retry a few times instead of
        // caching the failure as "no picture" for the whole session (a chat
        // list load can burst past the per-minute avatar budget).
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
        avatarCache.set(key, '');
      });
    return () => {
      active = false;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [key, instanceToken, user, enabled, retry]);

  return src;
}

/**
 * A WhatsApp-like round avatar: the profile picture when there is one, the
 * group/initial glyph otherwise. Groups resolve through the same
 * user-avatar endpoint as contacts (verified live); channels keep the
 * glyph because that endpoint cannot resolve newsletter pictures (it
 * times out), so fetching one only wastes a request per row.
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
  const src = useChatAvatar(token, jid, kind !== 'channel' && inView);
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
      ) : kind !== 'contact' ? (
        <Users className="h-5 w-5" />
      ) : (
        <span>{initial}</span>
      )}
    </span>
  );
}

