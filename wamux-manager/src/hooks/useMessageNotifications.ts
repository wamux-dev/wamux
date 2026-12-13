import { useCallback, useEffect, useRef, useState } from 'react';

import useInstanceEvents, { ALL_INSTANCES } from '@/hooks/useInstanceEvents';
import { notificationForEvent } from '@/utils/notifications';

const STORAGE_KEY = 'wamux-notifications';

function notificationsSupported(): boolean {
  return typeof window !== 'undefined' && 'Notification' in window;
}

export interface MessageNotifications {
  supported: boolean;
  enabled: boolean;
  toggle: () => void;
}

/**
 * Opt-in browser notifications for inbound messages while the manager tab
 * is hidden. Subscribes to every instance's live events only while enabled;
 * the permission prompt happens on the toggle, never on page load.
 */
export function useMessageNotifications(
  onOpen?: (instanceId: string, chat: string) => void
): MessageNotifications {
  const [supported] = useState(notificationsSupported);
  const [enabled, setEnabled] = useState(
    () =>
      notificationsSupported() &&
      localStorage.getItem(STORAGE_KEY) === 'on' &&
      Notification.permission === 'granted'
  );
  const counterRef = useRef(0);
  const openRef = useRef(onOpen);
  useEffect(() => {
    openRef.current = onOpen;
  });

  const toggle = useCallback(() => {
    if (!supported) return;
    if (enabled) {
      setEnabled(false);
      localStorage.removeItem(STORAGE_KEY);
      return;
    }
    void Notification.requestPermission().then((permission) => {
      if (permission === 'granted') {
        setEnabled(true);
        localStorage.setItem(STORAGE_KEY, 'on');
      }
    });
  }, [enabled, supported]);

  useInstanceEvents(enabled ? ALL_INSTANCES : undefined, (event) => {
    if (!document.hidden) return;
    counterRef.current += 1;
    const note = notificationForEvent(event, counterRef.current);
    if (!note) return;
    const notification = new Notification(note.title, { body: note.body });
    notification.onclick = () => {
      window.focus();
      openRef.current?.(note.instanceId, note.chat);
      notification.close();
    };
  });

  return { supported, enabled, toggle };
}
