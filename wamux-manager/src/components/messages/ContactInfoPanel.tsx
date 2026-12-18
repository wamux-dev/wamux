import { useQuery } from '@tanstack/react-query';
import { Copy, Loader2, MessageSquare, Phone, X } from 'lucide-react';
import { toast } from 'sonner';

import ChatAvatar from '@/components/messages/ChatAvatar';
import { Button } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import * as messagesApi from '@/services/api/messages';
import { jidUser } from '@/utils/chatTitle';
import '@/i18n/namespaces/messages';

export interface ContactTarget {
  jid: string;
  fallbackName?: string;
}

/**
 * Small left sidebar with a message author's contact information, opened by
 * clicking a sender or quoted-reply name. Resolves the canonical name/number
 * from WhatsApp stores and offers buttons to copy the number or open a direct
 * conversation with the person.
 */
export default function ContactInfoPanel({
  contact,
  token,
  onClose,
  onOpenChat,
}: {
  contact: ContactTarget | null;
  token: string;
  onClose: () => void;
  onOpenChat: (chatJid: string, name?: string) => void;
}) {
  const { t } = useI18n();
  const infoQuery = useQuery({
    queryKey: ['messages', 'contact-info', token, contact?.jid ?? ''],
    queryFn: () => messagesApi.getContactInfo(token, contact?.jid ?? ''),
    enabled: Boolean(contact?.jid && token),
    staleTime: 60_000,
  });
  if (!contact) return null;

  const info = infoQuery.data;
  const displayName =
    info?.name?.trim() ||
    contact.fallbackName?.trim() ||
    info?.number ||
    jidUser(contact.jid) ||
    t('messages.unknownSender');
  const displayNumber = info?.number || info?.phone || jidUser(contact.jid);
  const chatJid = info?.chat_jid || contact.jid;
  const copyValue = info?.number || displayNumber;

  const copyNumber = async () => {
    try {
      await navigator.clipboard.writeText(copyValue);
      toast.success(t('messages.contactInfoCopied'));
    } catch {
      toast.error(t('messages.contactInfoCopyError'));
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex" data-testid="contact-info-overlay">
      <button
        type="button"
        aria-label={t('common.close')}
        className="fixed inset-0 cursor-default bg-black/30"
        onClick={onClose}
      />
      <aside
        role="dialog"
        data-testid="contact-info-sidebar"
        aria-label={t('messages.contactInfoTitle')}
        className="relative z-10 flex h-full w-80 max-w-[85vw] flex-col border-r border-border bg-background shadow-xl"
      >
        <div className="flex items-center justify-between border-b border-border px-4 py-3">
          <h2 className="text-sm font-semibold text-foreground">
            {t('messages.contactInfoTitle')}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label={t('common.close')}
            title={t('common.close')}
            className="rounded-md p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="flex flex-col items-center gap-3 border-b border-border px-4 py-6 text-center">
          <ChatAvatar jid={chatJid} token={token} label={displayName} size={72} />
          <div className="min-w-0">
            <h3 className="break-words text-base font-semibold text-foreground">
              {displayName}
            </h3>
            <p className="mt-0.5 flex items-center justify-center gap-1.5 text-sm text-muted-foreground">
              <Phone className="h-3.5 w-3.5" />
              <span className="font-mono tabular-nums">{displayNumber}</span>
            </p>
            {infoQuery.isLoading && (
              <Loader2 className="mx-auto mt-2 h-4 w-4 animate-spin text-muted-foreground" />
            )}
            {infoQuery.isError && (
              <p className="mt-1 text-[11px] text-muted-foreground">
                {t('messages.contactInfoFallback')}
              </p>
            )}
          </div>
        </div>

        <div className="flex flex-col gap-2 p-4">
          <Button
            type="button"
            onClick={() => {
              onOpenChat(chatJid, displayName);
              onClose();
            }}
            className="justify-start gap-2"
          >
            <MessageSquare className="h-4 w-4" />
            {t('messages.contactInfoOpenChat')}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={() => void copyNumber()}
            className="justify-start gap-2"
          >
            <Copy className="h-4 w-4" />
            {t('messages.contactInfoCopyNumber')}
          </Button>
        </div>

        <dl className="space-y-2 border-t border-border px-4 py-3 text-xs">
          <div className="flex items-center justify-between gap-2">
            <dt className="text-muted-foreground">{t('messages.contactInfoName')}</dt>
            <dd className="truncate text-right text-foreground">{displayName}</dd>
          </div>
          <div className="flex items-center justify-between gap-2">
            <dt className="text-muted-foreground">{t('messages.contactInfoNumber')}</dt>
            <dd className="font-mono tabular-nums text-foreground">{displayNumber}</dd>
          </div>
        </dl>
      </aside>
    </div>
  );
}
