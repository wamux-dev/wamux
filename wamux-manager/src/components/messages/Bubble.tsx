import { Fragment, useRef, useState } from 'react';
import { AlertCircle, Check, CheckCheck, Copy, Download, Eye, Forward, Loader2, Maximize2, MoreVertical, Pencil, Reply, Share2, Smile, Trash2, Volume2, VolumeX } from 'lucide-react';
import { toast } from 'sonner';

import ChatAvatar from '@/components/messages/ChatAvatar';
import FileCard from '@/components/messages/FileCard';
import { useI18n } from '@/i18n/I18nContext';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import * as messagesApi from '@/services/api/messages';
import type { HistoryMessage, ReactionSummary } from '@/types/messages';
import { jidUser } from '@/utils/chatTitle';
import { captionOf, showsInline } from '@/utils/fileInfo';
import { formatTime, senderColor } from '@/utils/chatThread';
import '@/i18n/namespaces/messages';

function StatusTick({ status }: { status: string }) {
  if (status === 'Played')
    return <CheckCheck className="h-3.5 w-3.5 text-emerald-400" />;
  if (status === 'Read')
    return <CheckCheck className="h-3.5 w-3.5 text-sky-400" />;
  if (status === 'Delivered')
    return <CheckCheck className="h-3.5 w-3.5 opacity-70" />;
  return <Check className="h-3.5 w-3.5 opacity-70" />;
}

function MessageText({ text }: { text: string }) {
  const parts = text.split(/(https?:\/\/[^\s]+)/g);
  return (
    <>
      {parts.map((part, index) =>
        /^https?:\/\//.test(part) ? (
          <a
            key={`${part}-${index}`}
            href={part}
            target="_blank"
            rel="noreferrer noopener"
            className="break-all underline opacity-90 hover:opacity-100"
          >
            {part}
          </a>
        ) : (
          <Fragment key={index}>{part}</Fragment>
        )
      )}
    </>
  );
}

function MediaContent({
  message,
  token,
  mediaLocal,
  mine,
  onOpenMedia,
  onRecoverMedia,
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  mine: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
  onRecoverMedia?: (message: HistoryMessage) => Promise<void>;
}) {
  const { t } = useI18n();
  const [recovering, setRecovering] = useState(false);
  const [reload, setReload] = useState(0);
  const inline = showsInline(message);
  // A failed inline fetch is not cached, but its key does not change when the
  // retry stores the same `/chat/media/<id>` path again; bump a query param so
  // useMediaSrc retries the request after recovery.
  const mediaPath =
    inline && message.media_url
      ? reload > 0 && message.media_url.startsWith('/')
        ? `${message.media_url}${message.media_url.includes('?') ? '&' : '?'}retry=${reload}`
        : message.media_url
      : '';
  const { src, loading, failed } = useMediaSrc(mediaPath, token);
  // A sticker-with-sound carries its clip beside the image; fetch it the
  // same authenticated way. Stickers play it from the corner badge
  // (WhatsApp-style); other media keep the plain controls below.
  const audio = useMediaSrc(message.audio_media_url || '', token);
  const isSticker = message.message_type === 'sticker';
  const soundRef = useRef<HTMLAudioElement | null>(null);
  const [soundPlaying, setSoundPlaying] = useState(false);
  const toggleSound = () => {
    const el = soundRef.current;
    if (!el) return;
    if (soundPlaying) el.pause();
    else void el.play()?.catch(() => undefined);
  };

  const recover = async () => {
    if (!onRecoverMedia || recovering) return;
    setRecovering(true);
    try {
      await onRecoverMedia(message);
      setReload((n) => n + 1);
    } finally {
      setRecovering(false);
    }
  };
  const recoverButton = onRecoverMedia ? (
    <button
      type="button"
      onClick={() => void recover()}
      disabled={recovering}
      title={t('messages.getFile')}
      className="inline-flex items-center gap-1 rounded-md border border-current/30 px-2 py-0.5 text-xs font-medium not-italic transition-colors hover:bg-black/10 disabled:opacity-60"
    >
      {recovering ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
      {recovering ? t('messages.mediaRecovering') : t('messages.getFile')}
    </button>
  ) : null;

  if (!inline && (message.media_url || message.file_name)) {
    return (
      <FileCard
        message={message}
        token={token}
        mine={mine}
        onRecoverMedia={onRecoverMedia}
      />
    );
  }

  if (!message.media_url) {
    const label = message.message_type || t('messages.mediaFallback');
    return (
      <div className="mb-1 flex flex-wrap items-center gap-2">
        <span className="italic opacity-80">[{label}]</span>
        {!mediaLocal && (
          <span
            className="text-[11px] not-italic opacity-70"
            title="MEDIA_LOCAL_STORE=false"
          >
            {t('messages.mediaNotStored')}
          </span>
        )}
        {recoverButton}
      </div>
    );
  }
  if (loading) {
    return (
      <div className="mb-1 h-40 w-56 max-w-full animate-pulse rounded-md bg-black/10" />
    );
  }
  if (failed || !src) {
    return (
      <div className="mb-1 flex flex-wrap items-center gap-2 italic opacity-80">
        <span className="flex items-center gap-1.5">
          <AlertCircle className="h-4 w-4" />
          {t('messages.mediaUnavailable')}
        </span>
        {recoverButton}
      </div>
    );
  }

  const mime = message.media_mimetype || '';
  if (mime.startsWith('image/')) {
    const imageButton = (
      <button
        type="button"
        onClick={() => onOpenMedia?.(message)}
        className="block max-w-full overflow-hidden rounded-md"
        title={t('messages.mediaViewerTitle')}
      >
        <img
          src={src}
          alt={message.message_type}
          className={`w-auto max-w-full object-cover transition-opacity hover:opacity-90 ${isSticker ? 'max-h-64' : 'max-h-72'}`}
          loading="lazy"
        />
      </button>
    );
    if (!isSticker) {
      return (
        <>
          <span className="mb-1 block">{imageButton}</span>
          {audio.src && (
            <audio src={audio.src} controls className="mb-1 w-64 max-w-full" />
          )}
        </>
      );
    }
    // Stickers render borderless like WhatsApp; a sound sticker carries a
    // speaker badge that toggles its clip instead of a separate player.
    return (
      <div className="relative inline-block max-w-full">
        {imageButton}
        {audio.src && (
          <>
            <button
              type="button"
              data-testid="sticker-sound-toggle"
              onClick={toggleSound}
              title={soundPlaying ? t('messages.voicePausePreview') : t('messages.voicePlayPreview')}
              aria-label={soundPlaying ? t('messages.voicePausePreview') : t('messages.voicePlayPreview')}
              className="absolute right-1.5 top-1.5 z-10 flex h-6 w-6 items-center justify-center rounded-full bg-black/45 text-white shadow-sm transition-colors hover:bg-black/60"
            >
              {soundPlaying ? <Volume2 className="h-3.5 w-3.5" /> : <VolumeX className="h-3.5 w-3.5" />}
            </button>
            <audio
              ref={soundRef}
              src={audio.src}
              preload="metadata"
              className="hidden"
              onPlay={() => setSoundPlaying(true)}
              onPause={() => setSoundPlaying(false)}
              onEnded={() => setSoundPlaying(false)}
            />
          </>
        )}
      </div>
    );
  }
  if (mime.startsWith('video/')) {
    return (
      <div className="relative mb-1">
        <video src={src} controls className="max-h-72 max-w-full rounded-md" />
        <button
          type="button"
          onClick={() => onOpenMedia?.(message)}
          className="absolute right-2 top-2 rounded-full bg-background/80 p-1.5 text-foreground shadow-sm"
          title={t('messages.mediaViewerTitle')}
          aria-label={t('messages.mediaViewerTitle')}
        >
          <Maximize2 className="h-4 w-4" />
        </button>
      </div>
    );
  }
  if (mime.startsWith('audio/')) {
    return <audio src={src} controls className="mb-1 w-64 max-w-full" />;
  }
  return null;
}

const REACTION_CHOICES = ['👍', '❤️', '😂', '😮', '😢', '🙏'];

export default function Bubble({
  message,
  token,
  mediaLocal,
  senderName,
  showSender,
  quotedMessage,
  quotedSenderName,
  highlighted = false,
  onOpenMedia,
  onRecoverMedia,
  onOpenContact,
  reactions,
  myReaction,
  onReact,
  onReply,
  onEdit,
  onDeleteRequest,
  isStatus = false,
  showStatusAuthor = true,
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  senderName?: string;
  showSender: boolean;
  quotedMessage?: HistoryMessage;
  quotedSenderName?: string;
  highlighted?: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
  onRecoverMedia?: (message: HistoryMessage) => Promise<void>;
  onOpenContact?: (jid: string, fallbackName?: string) => void;
  /** Whether this is a WhatsApp Status story shown in the aggregated feed. */
  isStatus?: boolean;
  /** Whether to draw the poster header; false keeps a grouped author run compact. */
  showStatusAuthor?: boolean;
  /** Message actions, wired by the thread page when available. */
  /** Active reactions on this message with sender counts (from reaction rows). */
  onReply?: () => void;
  onEdit?: () => void;
  onDeleteRequest?: () => void;
  reactions?: ReactionSummary[];
  /** My own active reaction, if any — picking it again removes it. */
  myReaction?: string;
  onReact?: (emoji: string) => void;
}) {
  const { t, locale } = useI18n();
  const mine = message.is_from_me;
  const isMedia =
    !!message.media_url ||
    ['image', 'video', 'audio', 'document', 'sticker'].includes(
      message.message_type
    );
  // Prefer the resolved name; fall back to the sender number, then a generic
  // label so a group message always shows who wrote it.
  const label =
    senderName?.trim() ||
    jidUser(message.sender_jid) ||
    t('messages.unknownSender');
  const caption = captionOf(message);
  const canShare = Boolean(caption || message.media_url || message.text_content);
  const hasActions = Boolean(onReply || onEdit || onDeleteRequest || canShare);
  const hasBody = Boolean(caption) || isMedia;
  const isSticker = message.message_type === 'sticker';
  const [pickerOpen, setPickerOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const pickReaction = (emoji: string) => {
    setPickerOpen(false);
    onReact?.(emoji === myReaction ? '' : emoji);
  };
  const shareMessage = async () => {
    const text = caption || message.text_content || '';
    let sharedUrl = '';
    if (message.media_url) {
      try {
        sharedUrl = await messagesApi.getMediaDownloadUrl(token, message);
      } catch {
        sharedUrl = '';
      }
    }
    const title = t('messages.shareTitle');
    if (typeof navigator.share === 'function') {
      try {
        await navigator.share({
          title,
          ...(text ? { text } : {}),
          ...(sharedUrl ? { url: sharedUrl } : {}),
        });
        return;
      } catch (error) {
        if ((error as { name?: string })?.name === 'AbortError') return;
      }
    }
    const payload = [text, sharedUrl].filter(Boolean).join('\n');
    if (payload && navigator.clipboard) {
      try {
        await navigator.clipboard.writeText(payload);
        toast.success(t('messages.sharedCopied'));
        return;
      } catch {
        // Fall through to the error toast.
      }
    }
    toast.error(t('messages.shareError'));
  };

  return (
    <div
      data-message-id={message.message_id}
      className={`density-gap group mb-3 flex ${reactions && reactions.length > 0 ? 'pb-2' : ''} ${mine ? 'justify-end' : 'justify-start'}`}
    >
      <div
        className={`relative max-w-[85%] sm:max-w-[75%] ${
          isSticker
            ? 'w-fit bg-transparent shadow-none'
            : `density-pad rounded-lg px-3 py-2 text-sm shadow-xs ${
                mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground'
              }`
        } ${highlighted ? 'ring-2 ring-amber-400' : ''}`}
      >
        {(onReact || hasActions) && (
          <>
            {onReact && pickerOpen && (
              <button
                type="button"
                aria-label={t('messages.react')}
                className="fixed inset-0 z-20 cursor-default"
                onClick={() => setPickerOpen(false)}
              />
            )}
            <div
              className={`absolute -top-2.5 z-30 flex items-center gap-1 ${mine ? 'right-1' : 'left-1'}`}
            >
              {onReact && (
                <button
                  type="button"
                  data-testid="reaction-toggle"
                  onClick={() => setPickerOpen((open) => !open)}
                  title={t('messages.react')}
                  aria-label={t('messages.react')}
                  aria-expanded={pickerOpen}
                  className={`flex h-6 w-6 items-center justify-center rounded-full border border-border bg-background text-muted-foreground shadow-sm transition-opacity hover:text-foreground focus-visible:opacity-100 ${pickerOpen ? 'opacity-100' : 'opacity-70 sm:opacity-0 sm:group-hover:opacity-100'}`}
                >
                  <Smile className="h-3.5 w-3.5" />
                </button>
              )}
              {hasActions && (
                <>
                  {menuOpen && (
                    <button
                      type="button"
                      aria-label={t('messages.messageActions')}
                      className="fixed inset-0 z-20 cursor-default"
                      onClick={() => setMenuOpen(false)}
                    />
                  )}
                  <button
                    type="button"
                    data-testid="message-actions-toggle"
                    onClick={() => setMenuOpen((open) => !open)}
                    title={t('messages.messageActions')}
                    aria-label={t('messages.messageActions')}
                    aria-expanded={menuOpen}
                    className={`flex h-6 w-6 items-center justify-center rounded-full border border-border bg-background text-muted-foreground shadow-sm transition-opacity hover:text-foreground focus-visible:opacity-100 ${menuOpen ? 'opacity-100' : 'opacity-70 sm:opacity-0 sm:group-hover:opacity-100'}`}
                  >
                    <MoreVertical className="h-3.5 w-3.5" />
                  </button>
                  {menuOpen && (
                    <div
                      role="menu"
                      className={`absolute top-8 z-40 w-48 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md ${mine ? 'right-0' : 'left-0'}`}
                    >
                      {onReply && (
                        <button
                          type="button"
                          role="menuitem"
                          className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
                          onClick={() => {
                            setMenuOpen(false);
                            onReply();
                          }}
                        >
                          <Reply className="mr-2 h-4 w-4" />
                          {t('messages.reply')}
                        </button>
                      )}
                      {onEdit && (
                        <button
                          type="button"
                          role="menuitem"
                          className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
                          onClick={() => {
                            setMenuOpen(false);
                            onEdit();
                          }}
                        >
                          <Pencil className="mr-2 h-4 w-4" />
                          {t('messages.editMessage')}
                        </button>
                      )}
                      {canShare && (
                        <button
                          type="button"
                          role="menuitem"
                          className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
                          onClick={() => {
                            setMenuOpen(false);
                            void shareMessage();
                          }}
                        >
                          <Share2 className="mr-2 h-4 w-4" />
                          {t('messages.shareMessage')}
                        </button>
                      )}
                      {caption && (
                        <button
                          type="button"
                          role="menuitem"
                          className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
                          onClick={() => {
                            setMenuOpen(false);
                            void navigator.clipboard
                              ?.writeText(caption)
                              .then(() => toast.success(t('common.copied')))
                              .catch(() => undefined);
                          }}
                        >
                          <Copy className="mr-2 h-4 w-4" />
                          {t('messages.copyText')}
                        </button>
                      )}
                      {isStatus && (
                        <>
                          <div
                            role="menuitem"
                            aria-disabled="true"
                            title={t('messages.statusInsightsUnavailable')}
                            className="flex cursor-not-allowed items-center rounded-md px-2 py-1.5 text-left text-sm text-muted-foreground opacity-60"
                          >
                            <Eye className="mr-2 h-4 w-4" />
                            {t('messages.statusInsightsUnavailable')}
                          </div>
                          <p
                            role="note"
                            className="border-t border-border px-2 py-1.5 text-[11px] leading-snug text-muted-foreground"
                          >
                            {mine
                              ? t('messages.statusOwnActionsUnsupported')
                              : t('messages.statusActionsUnsupported')}
                          </p>
                        </>
                      )}
                      {onDeleteRequest && (
                        <>
                          <div className="my-1 h-px bg-border" />
                          <button
                            type="button"
                            role="menuitem"
                            className="flex w-full items-center rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent text-destructive hover:bg-destructive/10"
                            onClick={() => {
                              setMenuOpen(false);
                              onDeleteRequest();
                            }}
                          >
                            <Trash2 className="mr-2 h-4 w-4" />
                            {t('messages.deleteForEveryone')}
                          </button>
                        </>
                      )}
                    </div>
                  )}
                </>
              )}
            </div>
            {onReact && pickerOpen && (
              <div
                className={`absolute -top-10 z-30 flex items-center gap-0.5 rounded-full border border-border bg-popover px-1.5 py-1 text-popover-foreground shadow-md ${mine ? 'right-0' : 'left-0'}`}
              >
                {REACTION_CHOICES.map((emoji) => (
                  <button
                    key={emoji}
                    type="button"
                    onClick={() => pickReaction(emoji)}
                    title={emoji === myReaction ? t('messages.removeReaction') : t('messages.react')}
                    aria-label={emoji}
                    className={`rounded-full px-1.5 py-0.5 text-base leading-none transition-transform hover:scale-125 ${emoji === myReaction ? 'bg-primary/20 ring-1 ring-primary' : ''}`}
                  >
                    {emoji}
                  </button>
                ))}
              </div>
            )}
          </>
        )}

        {isStatus ? (
          showStatusAuthor ? (
            <div className="mb-1.5 flex items-center gap-2">
              <ChatAvatar
                jid={message.sender_jid || message.chat_jid}
                token={token}
                label={mine ? t('messages.you') : label}
                size={22}
              />
              {!mine && message.sender_jid && onOpenContact ? (
                <button
                  type="button"
                  onClick={() => onOpenContact(message.sender_jid, label)}
                  title={t('messages.openContactInfo')}
                  className={`text-[11px] font-semibold underline-offset-2 hover:underline ${senderColor(label)}`}
                >
                  {label}
                </button>
              ) : (
                <span
                  className={`text-[11px] font-semibold ${mine ? 'text-primary-foreground' : senderColor(label)}`}
                >
                  {mine ? t('messages.you') : label}
                </span>
              )}
            </div>
          ) : null
        ) : showSender && !mine ? (
          <p className={`mb-0.5 text-[11px] font-semibold ${senderColor(label)}`}>
            {message.sender_jid && onOpenContact ? (
              <button
                type="button"
                onClick={() => onOpenContact(message.sender_jid, label)}
                title={t('messages.openContactInfo')}
                className="underline-offset-2 hover:underline"
              >
                {label}
              </button>
            ) : (
              label
            )}
          </p>
        ) : null}

        {message.is_forwarded && (
          <p className="mb-0.5 flex items-center gap-1 text-[11px] italic opacity-70">
            <Forward className="h-3 w-3" />
            {t('messages.forwarded')}
          </p>
        )}

        {message.quoted_message_id && (
          <div
            className={`mb-1 rounded border-l-2 px-2 py-1 text-xs ${
              mine
                ? 'border-primary-foreground/40 bg-primary-foreground/10'
                : 'border-primary bg-primary/5'
            }`}
          >
            {quotedMessage ? (
              (() => {
                const quotedLabel = quotedMessage.is_from_me
                  ? t('messages.you')
                  : quotedSenderName?.trim() ||
                    jidUser(quotedMessage.sender_jid) ||
                    t('messages.unknownSender');
                return (
                  <>
                    <p className="truncate font-medium opacity-90">
                      {quotedMessage.is_from_me ||
                      !onOpenContact ||
                      !quotedMessage.sender_jid ? (
                        quotedLabel
                      ) : (
                        <button
                          type="button"
                          onClick={() =>
                            onOpenContact?.(
                              quotedMessage.sender_jid,
                              quotedLabel
                            )
                          }
                          title={t('messages.openContactInfo')}
                          className="max-w-full truncate underline-offset-2 hover:underline"
                        >
                          {quotedLabel}
                        </button>
                      )}
                    </p>
                    <p className="truncate opacity-70">
                      {quotedMessage.text_content ||
                        `[${quotedMessage.message_type}]`}
                    </p>
                  </>
                );
              })()
            ) : (
              <p className="italic opacity-70">
                {t('messages.quotedUnavailable')}
              </p>
            )}
          </div>
        )}

        {isMedia && (
          <MediaContent
            message={message}
            token={token}
            mediaLocal={mediaLocal}
            mine={mine}
            onOpenMedia={onOpenMedia}
            onRecoverMedia={onRecoverMedia}
          />
        )}
        {caption ? (
          <p className="break-words whitespace-pre-wrap">
            <MessageText text={caption} />
          </p>
        ) : !hasBody ? (
          <p className="italic opacity-80">
            {message.message_type === 'deleted'
              ? t('messages.deleted')
              : `[${message.message_type || t('messages.unsupportedMessage')}]`}
          </p>
        ) : null}

        {reactions && reactions.length > 0 && (
          <div
            className={`absolute -bottom-2.5 z-10 flex gap-1 ${mine ? 'right-1' : 'left-1'}`}
            data-testid="reaction-chips"
          >
            {reactions.map(({ emoji, count }) => (
              <span
                key={emoji}
                className="flex items-center gap-0.5 rounded-full border border-border bg-background px-1.5 py-0.5 text-xs leading-none shadow-sm"
              >
                {emoji}
                {count > 1 && <span className="text-[10px] font-semibold">{count}</span>}
              </span>
            ))}
          </div>
        )}

        <span
          className={`mt-1 flex items-center justify-end gap-1 text-[10px] ${
            isSticker ? 'text-muted-foreground' : mine ? 'text-primary-foreground/70' : 'text-muted-foreground'
          }`}
          title={message.timestamp}
        >
          {message.edited && <span>{t('messages.edited')}</span>}
          {formatTime(message.timestamp, locale)}
          {mine && <StatusTick status={message.status} />}
        </span>
      </div>
    </div>
  );
}

