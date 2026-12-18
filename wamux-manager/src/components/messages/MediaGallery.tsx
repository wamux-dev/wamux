import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { AlertTriangle, AudioLines, Ban, Download, FileText, Film, Loader2, Play, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';

import { Button, Dialog, DialogContent, DialogTitle } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import { useInView } from '@/hooks/useInView';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import * as messagesApi from '@/services/api/messages';
import type { HistoryMessage } from '@/types/messages';
import '@/i18n/namespaces/messages';

const TYPES = ['image', 'video', 'audio', 'document', 'sticker'] as const;
const PER_TYPE_LIMIT = 150;
const MAX_ITEMS = 500;
const FILTERS = ['all', 'stored', 'missing', 'unavailable', 'image', 'video', 'audio', 'document', 'sticker'] as const;
type GalleryFilter = (typeof FILTERS)[number];

function matchesFilter(message: HistoryMessage, filter: GalleryFilter): boolean {
  switch (filter) {
    case 'all':
      return true;
    case 'stored':
      return Boolean(message.media_url);
    case 'missing':
      return !message.media_url;
    case 'unavailable':
      return message.media_state === 'unavailable';
    default:
      return message.message_type === filter;
  }
}

function GalleryThumb({
  message,
  token,
  onOpen,
  onRecover,
}: {
  message: HistoryMessage;
  token: string;
  onOpen: (message: HistoryMessage) => void;
  onRecover?: (message: HistoryMessage) => Promise<void>;
}) {
  const { t } = useI18n();
  const [ref, inView] = useInView<HTMLDivElement>();
  const [recovering, setRecovering] = useState(false);
  const missing = !message.media_url;
  const type = message.message_type;
  const isImage = type === 'image' || type === 'sticker';
  const isVideo = type === 'video';
  const isPdf =
    type === 'document' &&
    message.media_mimetype === 'application/pdf' &&
    message.media_url.startsWith('/');
  const previewPath = missing
    ? ''
    : isPdf
      ? `/chat/media/${encodeURIComponent(message.message_id)}/preview`
      : message.media_url;
  const { src } = useMediaSrc(inView ? previewPath : '', token);
  const unavailable = message.media_state === 'unavailable';

  const recover = async () => {
    if (!onRecover || recovering) return;
    setRecovering(true);
    try {
      await onRecover(message);
    } finally {
      setRecovering(false);
    }
  };

  return (
    <div ref={ref} className="relative aspect-square overflow-hidden rounded-lg border border-border bg-muted/60">
      <button
        type="button"
        onClick={() => (missing ? void recover() : onOpen(message))}
        title={
          missing
            ? unavailable
              ? t('messages.mediaUnavailable')
              : t('messages.getFile')
            : message.timestamp
        }
        aria-label={
          missing
            ? unavailable
              ? t('messages.mediaUnavailable')
              : t('messages.getFile')
            : message.file_name || message.message_type
        }
        disabled={missing && recovering}
        className="group h-full w-full text-left transition-opacity hover:opacity-90 disabled:opacity-80"
      >
        {src && (isImage || isPdf) ? (
          <img src={src} alt="" loading="lazy" className="h-full w-full object-cover" />
        ) : src && isVideo ? (
          <>
            <video src={src} muted preload="metadata" className="h-full w-full object-cover" />
            <span className="absolute inset-0 flex items-center justify-center bg-black/15 text-white">
              <Play className="h-7 w-7 drop-shadow" />
            </span>
          </>
        ) : (
          <span className="absolute inset-0 flex flex-col items-center justify-center gap-1 text-muted-foreground">
            {recovering ? (
              <Loader2 className="h-6 w-6 animate-spin" />
            ) : missing ? (
              unavailable ? (
                <Ban className="h-6 w-6" />
              ) : (
                <AlertTriangle className="h-6 w-6 text-amber-500" />
              )
            ) : type === 'video' ? (
              <Film className="h-6 w-6" />
            ) : type === 'audio' ? (
              <AudioLines className="h-6 w-6" />
            ) : (
              <FileText className="h-6 w-6" />
            )}
            {missing && !recovering && (
              <span className="px-1 text-center text-[10px] leading-tight">
                {unavailable ? t('messages.mediaUnavailable') : t('messages.getFile')}
              </span>
            )}
          </span>
        )}
        <span className="absolute bottom-1 left-1 rounded-sm bg-black/45 px-1 text-[10px] leading-4 text-white">
          {message.timestamp.slice(11, 16)}
        </span>
        {missing && (
          <span className="absolute right-1 top-1 rounded-full bg-background/85 p-1 text-muted-foreground shadow-sm">
            {recovering ? <Loader2 className="h-3 w-3 animate-spin" /> : <RefreshCw className="h-3 w-3" />}
          </span>
        )}
      </button>
    </div>
  );
}

/**
 * Filterable gallery of a conversation's stored and missing attachments.
 * Missing items can be retried in place; the stored files can be downloaded
 * as a ZIP archive (with a manifest describing unavailable/missing media).
 */
export default function MediaGallery({
  open,
  onOpenChange,
  token,
  chat,
  onOpen,
  onRecover,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  token: string;
  chat: string;
  onOpen: (message: HistoryMessage) => void;
  onRecover?: (message: HistoryMessage) => Promise<void>;
}) {
  const { t } = useI18n();
  const [filter, setFilter] = useState<GalleryFilter>('all');
  const [archiving, setArchiving] = useState(false);

  const gallery = useQuery({
    queryKey: ['messages', 'gallery', token, chat],
    queryFn: async () => {
      const pages = await Promise.all(
        TYPES.map((type) => messagesApi.getHistory(token, chat, PER_TYPE_LIMIT, undefined, type))
      );
      const byId = new Map<string, HistoryMessage>();
      for (const page of pages) {
        for (const message of page) byId.set(message.message_id, message);
      }
      return [...byId.values()]
        .sort((a, b) => (a.timestamp < b.timestamp ? 1 : -1))
        .slice(0, MAX_ITEMS);
    },
    enabled: open && Boolean(token && chat),
    staleTime: 30_000,
  });

  const items = useMemo(() => gallery.data ?? [], [gallery.data]);
  const filtered = useMemo(
    () => items.filter((message) => matchesFilter(message, filter)),
    [items, filter]
  );
  const counts = useMemo(() => {
    const result: Record<string, number> = {};
    for (const name of FILTERS) {
      result[name] = items.filter((message) => matchesFilter(message, name)).length;
    }
    return result;
  }, [items]);

  const recover = async (message: HistoryMessage) => {
    if (!onRecover) return;
    await onRecover(message);
    await gallery.refetch();
  };

  const downloadArchive = async () => {
    if (!token || !chat || archiving) return;
    setArchiving(true);
    try {
      const blob = await messagesApi.downloadChatMediaArchive(token, chat);
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download =
        chat === 'status@broadcast' ? 'wamux-status-media.zip' : `wamux-media-${chat.split('@')[0]}.zip`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
      toast.success(t('messages.mediaArchiveDownloaded'));
    } catch {
      toast.error(t('messages.mediaArchiveError'));
    } finally {
      setArchiving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl">
        <div className="flex flex-wrap items-center justify-between gap-2 pr-8">
          <DialogTitle>{t('messages.mediaGallery')}</DialogTitle>
          <div className="flex items-center gap-2">
            {gallery.isFetching && <Loader2 className="h-3.5 w-3.5 animate-spin text-muted-foreground" />}
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void downloadArchive()}
              disabled={archiving || !chat || !token}
              className="gap-1.5"
            >
              {archiving ? <Loader2 className="h-4 w-4 animate-spin" /> : <Download className="h-4 w-4" />}
              <span className="hidden sm:inline">{t('messages.downloadMediaArchive')}</span>
            </Button>
          </div>
        </div>

        <div className="flex flex-wrap gap-1.5" role="tablist" aria-label={t('messages.mediaFilters')}>
          {FILTERS.map((name) => (
            <button
              key={name}
              type="button"
              role="tab"
              aria-selected={filter === name}
              onClick={() => setFilter(name)}
              className={`rounded-full border px-2.5 py-1 text-xs transition-colors ${
                filter === name
                  ? 'border-primary bg-primary text-primary-foreground'
                  : 'border-border bg-background text-muted-foreground hover:text-foreground'
              }`}
            >
              {t(`messages.mediaFilter.${name}`)} ({counts[name] ?? 0})
            </button>
          ))}
        </div>

        {gallery.isLoading ? (
          <p className="py-8 text-center text-sm text-muted-foreground">{t('common.loading')}</p>
        ) : gallery.isError ? (
          <p className="py-8 text-center text-sm text-destructive">{t('messages.mediaUnavailable')}</p>
        ) : filtered.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            {t('messages.mediaGalleryEmpty')}
          </p>
        ) : (
          <div className="grid max-h-[65vh] grid-cols-3 gap-2 overflow-y-auto p-1 sm:grid-cols-4">
            {filtered.map((message) => (
              <GalleryThumb
                key={message.message_id}
                message={message}
                token={token}
                onRecover={onRecover ? recover : undefined}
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
