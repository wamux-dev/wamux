import { Fragment } from 'react';
import { AlertCircle, Check, CheckCheck, Forward, Maximize2 } from 'lucide-react';

import FileCard from '@/components/messages/FileCard';
import { useI18n } from '@/i18n/I18nContext';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import type { HistoryMessage } from '@/types/messages';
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
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  mine: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
}) {
  const { t } = useI18n();
  const inline = showsInline(message);
  const { src, loading, failed } = useMediaSrc(inline ? message.media_url : '', token);
  // A sticker-with-sound carries its clip beside the image; fetch it the
  // same authenticated way and offer playback under the sticker.
  const audio = useMediaSrc(message.audio_media_url || '', token);

  if (!inline && (message.media_url || message.file_name)) {
    return <FileCard message={message} token={token} mine={mine} />;
  }

  if (!message.media_url) {
    const label = message.message_type || t('messages.mediaFallback');
    return (
      <p className="italic opacity-80">
        [{label}]
        {!mediaLocal && (
          <span
            className="ml-1 not-italic opacity-70"
            title="MEDIA_LOCAL_STORE=false"
          >
            {t('messages.mediaNotStored')}
          </span>
        )}
      </p>
    );
  }
  if (loading) {
    return (
      <div className="mb-1 h-40 w-56 max-w-full animate-pulse rounded-md bg-black/10" />
    );
  }
  if (failed || !src) {
    return (
      <p className="mb-1 flex items-center gap-1.5 italic opacity-80">
        <AlertCircle className="h-4 w-4" />
        {t('messages.mediaUnavailable')}
      </p>
    );
  }

  const mime = message.media_mimetype || '';
  if (mime.startsWith('image/')) {
    return (
      <>
        <button
          type="button"
          onClick={() => onOpenMedia?.(message)}
          className="mb-1 block max-w-full overflow-hidden rounded-md"
          title={t('messages.mediaViewerTitle')}
        >
          <img
            src={src}
            alt={message.message_type}
            className="max-h-72 w-auto max-w-full object-cover transition-opacity hover:opacity-90"
            loading="lazy"
          />
        </button>
        {audio.src && (
          <audio src={audio.src} controls className="mb-1 w-64 max-w-full" />
        )}
      </>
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

export default function Bubble({
  message,
  token,
  mediaLocal,
  senderName,
  showSender,
  quotedMessage,
  highlighted = false,
  onOpenMedia,
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  senderName?: string;
  showSender: boolean;
  quotedMessage?: HistoryMessage;
  highlighted?: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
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
  const hasBody = Boolean(caption) || isMedia;

  return (
    <div
      data-message-id={message.message_id}
      className={`density-gap mb-3 flex last:mb-0 ${mine ? 'justify-end' : 'justify-start'}`}
    >
      <div
        className={`density-pad max-w-[85%] rounded-lg px-3 py-2 text-sm shadow-xs sm:max-w-[75%] ${
          mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground'
        } ${highlighted ? 'ring-2 ring-amber-400' : ''}`}
      >
        {showSender && !mine && (
          <p className={`mb-0.5 text-[11px] font-semibold ${senderColor(label)}`}>
            {label}
          </p>
        )}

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
              <>
                <p className="truncate font-medium opacity-90">
                  {quotedMessage.is_from_me
                    ? t('messages.you')
                    : jidUser(quotedMessage.sender_jid) ||
                      t('messages.unknownSender')}
                </p>
                <p className="truncate opacity-70">
                  {quotedMessage.text_content ||
                    `[${quotedMessage.message_type}]`}
                </p>
              </>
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

        <span
          className={`mt-1 flex items-center justify-end gap-1 text-[10px] ${
            mine ? 'text-primary-foreground/70' : 'text-muted-foreground'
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

