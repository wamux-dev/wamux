import { useEffect, useMemo, useRef, useState } from 'react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { AlertTriangle, AudioLines, Ban, Download, FileText, Film, Loader2, Play, RefreshCw } from 'lucide-react';
import { toast } from 'sonner';

import { Button, Dialog, DialogContent, DialogTitle, Input } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import { useInView } from '@/hooks/useInView';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import * as messagesApi from '@/services/api/messages';
import type { HistoryMessage } from '@/types/messages';
import '@/i18n/namespaces/messages';

type GalleryStateFilter = 'all' | 'stored' | 'missing' | 'recoverable' | 'needs_history_sync' | 'unavailable';
type GalleryTypeFilter = 'all' | 'image' | 'video' | 'audio' | 'document' | 'sticker';
const STATE_FILTERS: readonly GalleryStateFilter[] = [
  'all',
  'stored',
  'missing',
  'recoverable',
  'needs_history_sync',
  'unavailable',
];
const TYPE_FILTERS: readonly GalleryTypeFilter[] = [
  'all',
  'image',
  'video',
  'audio',
  'document',
  'sticker',
];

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
 * Filtered, keyset-paginated gallery of a conversation's stored and missing
 * attachments. Filters are applied server-side (state, type, sender, date
 * range) and older pages load as the grid scrolls, without a fixed cap.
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
  const [stateFilter, setStateFilter] = useState<GalleryStateFilter>('all');
  const [typeFilter, setTypeFilter] = useState<GalleryTypeFilter>('all');
  const [senderInput, setSenderInput] = useState('');
  const [senderFilter, setSenderFilter] = useState('');
  const [fromDate, setFromDate] = useState('');
  const [untilDate, setUntilDate] = useState('');
  const [archiving, setArchiving] = useState(false);
  const gridRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => setSenderFilter(senderInput.trim()), 250);
    return () => window.clearTimeout(timer);
  }, [senderInput]);

  const hasActiveFilters =
    stateFilter !== 'all' ||
    typeFilter !== 'all' ||
    Boolean(senderFilter) ||
    Boolean(fromDate) ||
    Boolean(untilDate);

  const gallery = useInfiniteQuery({
    queryKey: [
      'messages',
      'gallery',
      token,
      chat,
      stateFilter,
      typeFilter,
      senderFilter,
      fromDate,
      untilDate,
    ],
    queryFn: ({ pageParam }) =>
      messagesApi.getMediaGallery(token, chat, {
        limit: 60,
        cursor: pageParam as messagesApi.HistoryCursor | undefined,
        state: stateFilter === 'all' ? undefined : stateFilter,
        type: typeFilter === 'all' ? undefined : typeFilter,
        sender: senderFilter || undefined,
        from: fromDate || undefined,
        until: untilDate || undefined,
      }),
    initialPageParam: undefined as messagesApi.HistoryCursor | undefined,
    getNextPageParam: (lastPage) => lastPage.nextCursor,
    enabled: open && Boolean(token && chat),
    staleTime: 30_000,
  });

  useEffect(() => {
    if (gridRef.current) gridRef.current.scrollTop = 0;
  }, [stateFilter, typeFilter, senderFilter, fromDate, untilDate]);

  const items = useMemo(() => {
    const byId = new Map<string, HistoryMessage>();
    for (const page of gallery.data?.pages ?? []) {
      for (const message of page.messages) {
        if (!byId.has(message.message_id)) byId.set(message.message_id, message);
      }
    }
    return [...byId.values()];
  }, [gallery.data]);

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

  const loadMore = () => {
    if (gallery.hasNextPage && !gallery.isFetchingNextPage) {
      void gallery.fetchNextPage();
    }
  };

  const clearFilters = () => {
    setStateFilter('all');
    setTypeFilter('all');
    setSenderInput('');
    setSenderFilter('');
    setFromDate('');
    setUntilDate('');
  };

  const selectClass =
    'h-8 w-full rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring';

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

        <div className="space-y-2 rounded-md border border-border/70 bg-muted/20 p-2">
          <div className="grid gap-2 sm:grid-cols-2">
            <select
              aria-label={t('messages.mediaFilterStateLabel')}
              value={stateFilter}
              onChange={(event) => setStateFilter(event.target.value as GalleryStateFilter)}
              className={selectClass}
            >
              {STATE_FILTERS.map((state) => (
                <option key={state} value={state}>
                  {t(`messages.mediaFilter.${state}`)}
                </option>
              ))}
            </select>
            <select
              aria-label={t('messages.mediaFilterTypeLabel')}
              value={typeFilter}
              onChange={(event) => setTypeFilter(event.target.value as GalleryTypeFilter)}
              className={selectClass}
            >
              {TYPE_FILTERS.map((type) => (
                <option key={type} value={type}>
                  {t(`messages.mediaFilter.${type}`)}
                </option>
              ))}
            </select>
            <Input
              value={senderInput}
              onChange={(event) => setSenderInput(event.target.value)}
              placeholder={t('messages.mediaFilterSender')}
              aria-label={t('messages.mediaFilterSender')}
              className="h-8 text-xs"
            />
            <div className="flex items-center gap-2">
              <input
                type="date"
                value={fromDate}
                max={untilDate || undefined}
                onChange={(event) => setFromDate(event.target.value)}
                aria-label={t('messages.mediaFilterFrom')}
                title={t('messages.mediaFilterFrom')}
                className={selectClass}
              />
              <input
                type="date"
                value={untilDate}
                min={fromDate || undefined}
                onChange={(event) => setUntilDate(event.target.value)}
                aria-label={t('messages.mediaFilterTo')}
                title={t('messages.mediaFilterTo')}
                className={selectClass}
              />
            </div>
          </div>
          {hasActiveFilters && (
            <div className="flex items-center justify-between gap-2 text-[11px] text-muted-foreground">
              <span>{t('messages.mediaGalleryFiltersActive')}</span>
              <Button type="button" variant="ghost" size="sm" onClick={clearFilters}>
                {t('messages.mediaFilterClear')}
              </Button>
            </div>
          )}
        </div>

        {gallery.isLoading ? (
          <p className="py-8 text-center text-sm text-muted-foreground">{t('common.loading')}</p>
        ) : gallery.isError ? (
          <p className="py-8 text-center text-sm text-destructive">{t('messages.mediaUnavailable')}</p>
        ) : items.length === 0 ? (
          <p className="py-8 text-center text-sm text-muted-foreground">
            {hasActiveFilters ? t('messages.mediaGalleryNoMatches') : t('messages.mediaGalleryEmpty')}
          </p>
        ) : (
          <>
            <div
              ref={gridRef}
              data-testid="media-gallery-grid"
              onScroll={(event) => {
                const el = event.currentTarget;
                if (el.scrollHeight - el.scrollTop - el.clientHeight < 180) loadMore();
              }}
              className="grid max-h-[58vh] grid-cols-3 gap-2 overflow-y-auto p-1 sm:grid-cols-4"
            >
              {items.map((message) => (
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
            {gallery.hasNextPage && (
              <div className="flex justify-center">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={loadMore}
                  disabled={gallery.isFetchingNextPage}
                >
                  {gallery.isFetchingNextPage && <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />}
                  {t('messages.mediaGalleryLoadMore')}
                </Button>
              </div>
            )}
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
