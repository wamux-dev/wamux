import { useCallback, useEffect, useRef, useState } from 'react';

import * as messagesApi from '@/services/api/messages';
import { fileKind } from '@/utils/chatThread';
import {
  deleteQueuedBlob,
  isOnline,
  listQueuedSends,
  loadQueuedBlob,
  removeQueuedSend,
  subscribeSendQueue,
  updateQueuedSend,
  type QueuedSend,
} from '@/utils/sendQueue';

export function useSendQueue({
  instanceId,
  token,
  onDelivered,
}: {
  instanceId: string;
  token: string;
  onDelivered?: (item: QueuedSend) => void;
}) {
  const [queue, setQueue] = useState<QueuedSend[]>(() => listQueuedSends(instanceId));
  const [lastInstanceId, setLastInstanceId] = useState(instanceId);
  const [processing, setProcessing] = useState(false);
  const processingRef = useRef(false);
  const deliveredRef = useRef(onDelivered);
  if (lastInstanceId !== instanceId) {
    setLastInstanceId(instanceId);
    setQueue(listQueuedSends(instanceId));
  }

  useEffect(() => {
    deliveredRef.current = onDelivered;
  }, [onDelivered]);

  const refresh = useCallback(() => {
    setQueue(listQueuedSends(instanceId));
  }, [instanceId]);

  const deliver = useCallback(
    async (item: QueuedSend): Promise<boolean> => {
      if (!token || !isOnline()) return false;
      updateQueuedSend(instanceId, item.id, {
        status: 'sending',
        attempts: item.attempts + 1,
        lastAttemptAt: Date.now(),
        error: undefined,
      });
      refresh();
      try {
        if (item.kind === 'media') {
          const blob = await loadQueuedBlob(item.id);
          if (!blob) throw new Error('queued attachment is no longer available');
          const file = new File([blob], item.fileName || 'attachment', {
            type: item.fileType || blob.type || 'application/octet-stream',
          });
          if (item.statusPost) {
            if (!file.type.startsWith('image/') && !file.type.startsWith('video/')) {
              throw new Error('status media must be an image or video');
            }
            await messagesApi.sendStatusMedia(token, {
              file,
              type: file.type.startsWith('video/') ? 'video' : 'image',
              caption: item.text || undefined,
            });
          } else {
            await messagesApi.sendMedia(token, {
              number: item.chat,
              type: fileKind(file),
              caption: item.text || undefined,
              filename: file.name,
              file,
              quoted: item.quoted,
            });
          }
        } else if (item.statusPost) {
          await messagesApi.sendStatusText(token, item.text);
        } else {
          await messagesApi.sendText(token, {
            number: item.chat,
            text: item.text,
            quoted: item.quoted,
          });
        }
        await deleteQueuedBlob(item.id);
        removeQueuedSend(instanceId, item.id);
        refresh();
        deliveredRef.current?.(item);
        return true;
      } catch (error) {
        updateQueuedSend(instanceId, item.id, {
          status: 'failed',
          error: (error as { message?: string })?.message || 'send failed',
        });
        refresh();
        return false;
      }
    },
    [instanceId, refresh, token]
  );

  const processQueue = useCallback(async () => {
    if (processingRef.current || !token || !isOnline()) return;
    processingRef.current = true;
    setProcessing(true);
    try {
      const pending = listQueuedSends(instanceId).filter((item) => item.status === 'queued');
      for (const item of pending) {
        if (!isOnline()) break;
        const ok = await deliver(item);
        if (!ok && !isOnline()) break;
      }
    } finally {
      processingRef.current = false;
      setProcessing(false);
      refresh();
    }
  }, [deliver, instanceId, refresh, token]);

  const retryItem = useCallback(
    async (id: string) => {
      const item = listQueuedSends(instanceId).find((entry) => entry.id === id);
      if (!item) return;
      updateQueuedSend(instanceId, id, { status: 'queued', error: undefined });
      refresh();
      await processQueue();
    },
    [instanceId, processQueue, refresh]
  );

  const retryAll = useCallback(async () => {
    for (const item of listQueuedSends(instanceId)) {
      if (item.status === 'failed') {
        updateQueuedSend(instanceId, item.id, { status: 'queued', error: undefined });
      }
    }
    refresh();
    await processQueue();
  }, [instanceId, processQueue, refresh]);

  const removeItem = useCallback(
    (id: string) => {
      removeQueuedSend(instanceId, id);
      refresh();
    },
    [instanceId, refresh]
  );

  useEffect(() => subscribeSendQueue(refresh), [refresh]);

  useEffect(() => {
    const handleOnline = () => {
      void processQueue();
    };
    window.addEventListener('online', handleOnline);
    return () => window.removeEventListener('online', handleOnline);
  }, [processQueue]);

  // Retry queued items after mount (e.g. page reopened online after an offline
  // send). Failed entries are manual retry so a validation error does not loop.
  useEffect(() => {
    const timer = window.setTimeout(() => {
      if (isOnline()) void processQueue();
    }, 1200);
    return () => window.clearTimeout(timer);
  }, [processQueue]);

  return { queue, processing, retryItem, retryAll, removeItem, processQueue };
}
