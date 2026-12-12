import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { AudioLines, FileText, Film } from 'lucide-react';

import { Dialog, DialogContent, DialogTitle } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import * as messagesApi from '@/services/api/messages';
import type { HistoryMessage } from '@/types/messages';
import '@/i18n/namespaces/messages';

const TYPES = ['image', 'video', 'audio', 'document', 'sticker'] as const;
const PER_TYPE_LIMIT = 24;
const MAX_ITEMS = 60;

function GalleryThumb({
  message,
  token,
  onOpen,
}: {
  message: HistoryMessage;
  token: string;
  onOpen: (message: HistoryMessage) => void;
}) {
  const { src } = useMediaSrc(message.media_url || '', token);
  const type = message.message_type;
  const isImage = type === 'image' || type === 'sticker';

  return (
    <button
      type="button"
      onClick={() => onOpen(message)}
      title={message.timestamp}
      className="relative aspect-square overflow-hidden rounded-lg border border-border bg-muted transition-opacity hover:opacity-90"
    >
      {src && isImage ? (
        <img src={src} alt="" loading="lazy" className="h-full w-full object-cover" />
      ) : src && type === 'video' ? (
        <video src={src} muted preload="metadata" className="h-full w-full object-cover" />
      ) : (
        <span className="absolute inset-0 flex items-center justify-center text-muted-foreground">
          {type === 'video' ? (
            <Film className="h-6 w-6" />
          ) : type === 'audio' ? (
            <AudioLines className="h-6 w-6" />
          ) : (
            <FileText className="h-6 w-6" />
          )}
        </span>
      )}
      <span className="absolute bottom-1 left-1 rounded-sm bg-black/45 px-1 text-[10px] leading-4 text-white">
        {message.timestamp.slice(11, 16)}
      </span>
    </button>
  );
}

/**
 * Grid of a conversation's stored media (fetched per type from history).
 * Clicking an item opens it in the existing media viewer.
 */
export default function MediaGallery({
  open,
  onOpenChange,
  token,
  chat,
  onOpen,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  token: string;
  chat: string;
  onOpen: (message: HistoryMessage) => void;
}) {
  const { t } = useI18n();

  const gallery = useQuery({
    queryKey: ['messages', 'gallery', token, chat],
    queryFn: async () => {
      const pages = await Promise.all(
        TYPES.map((type) => messagesApi.getHistory(token, chat, PER_TYPE_LIMIT, undefined, type))
      );
      const byId = new Map<string, HistoryMessage>();
      for (const page of pages) {
        for (const message of page) {
          if (message.media_url || message.audio_media_url) byId.set(message.message_id, message);
        }
      }
      return [...byId.values()]
        .sort((a, b) => (a.timestamp < b.timestamp ? 1 : -1))
        .slice(0, MAX_ITEMS);
    },
    enabled: open && Boolean(token && chat),
    staleTime: 30_000,
  });

  const items = useMemo(() => gallery.data ?? [], [gallery.data]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        <DialogTitle>{t('messages.mediaGallery')}</DialogTitle>
        {gallery.isLoading ? (
          <p className="py-8 text-center text-sm text-muted-foreground">{t('common.loading')}</p>
        ) : gallery.isError ? (
          <p className="py-8 text-center text-sm text-destructive">{t('messages.mediaUnavailable')}</p>
        ) : items.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            {t('messages.mediaGalleryEmpty')}
          </p>
        ) : (
          <div className="grid max-h-[70vh] grid-cols-3 gap-2 overflow-y-auto p-1 sm:grid-cols-4">
            {items.map((message) => (
              <GalleryThumb
                key={message.message_id}
                message={message}
                token={token}
                onOpen={(m) => {
                  onOpenChange(false);
                  onOpen(m);
                }}
              />
            ))}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
