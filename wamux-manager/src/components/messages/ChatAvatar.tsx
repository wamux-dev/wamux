import { useEffect, useState } from 'react';
import { Users } from 'lucide-react';

import { useInView } from '@/hooks/useInView';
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

  useEffect(() => {
    if (!enabled || !instanceToken || !user || user === '—') return;
    if (avatarCache.has(key)) return;
    let active = true;
    messagesApi
      .getAvatar(instanceToken, user)
      .then((url) => {
        avatarCache.set(key, url);
        if (active) setSrc(url);
      })
      .catch(() => {
        avatarCache.set(key, '');
      });
    return () => {
      active = false;
    };
  }, [key, instanceToken, user, enabled]);

  return src;
}

/**
 * A WhatsApp-like round avatar: the profile picture when there is one, the
 * group/initial glyph otherwise. Groups and channels always show the glyph
 * (their picture is not resolvable through the user-avatar endpoint).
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
  const isGroupLike = kind !== 'contact';
  const [ref, inView] = useInView<HTMLSpanElement>();
  const src = useChatAvatar(token, jid, !isGroupLike && inView);
  const [failed, setFailed] = useState(false);

  const initial = (label?.trim() || jidUser(jid)).charAt(0).toUpperCase() || '?';

  return (
    <span
      ref={ref}
      className="inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-xs font-semibold text-muted-foreground"
      style={{ width: size, height: size }}
      aria-hidden="true"
    >
      {isGroupLike ? (
        <Users className="h-5 w-5" />
      ) : src && !failed ? (
        <img
          src={src}
          alt=""
          className="h-full w-full object-cover"
          loading="lazy"
          onError={() => setFailed(true)}
        />
      ) : (
        <span>{initial}</span>
      )}
    </span>
  );
}

