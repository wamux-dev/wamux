import { ArrowLeft, Download, History, Images, Loader2, Search } from 'lucide-react';

import ChatAvatar from '@/components/messages/ChatAvatar';
import { Button } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/messages';

export interface ThreadHeaderProps {
  selectedChat: string;
  token: string;
  title: string;
  detail: string;
  searchOpen: boolean;
  onToggleSearch: () => void;
  missingMediaCount: number;
  recoveringMissing: boolean;
  onRecoverMissingMedia: () => void;
  syncing: boolean;
  onRecoverHistory: () => void;
  onOpenGallery: () => void;
  onBack: () => void;
}

function ThreadHeader({
  selectedChat,
  token,
  title,
  detail,
  searchOpen,
  onToggleSearch,
  missingMediaCount,
  recoveringMissing,
  onRecoverMissingMedia,
  syncing,
  onRecoverHistory,
  onOpenGallery,
  onBack,
}: ThreadHeaderProps) {
  const { t } = useI18n();

  return (
    <div className="flex shrink-0 items-center gap-3 border-b border-border bg-background p-3">
      <Button
        variant="ghost"
        size="icon"
        className="lg:hidden"
        onClick={onBack}
      >
        <ArrowLeft />
      </Button>
      <ChatAvatar
        jid={selectedChat}
        token={token}
        label={title}
        size={36}
      />
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-medium">{title}</p>
        <p className="truncate text-xs text-muted-foreground">{detail}</p>
      </div>
      <Button
        variant="outline"
        size="icon"
        onClick={onOpenGallery}
        title={t('messages.mediaGallery')}
        aria-label={t('messages.mediaGallery')}
      >
        <Images />
      </Button>
      <Button
        variant="outline"
        size="icon"
        onClick={onToggleSearch}
        aria-pressed={searchOpen}
        title={t('messages.searchInChat')}
        aria-label={t('messages.searchInChat')}
      >
        <Search />
      </Button>
      {missingMediaCount > 0 && (
        <Button
          variant="outline"
          size="sm"
          onClick={onRecoverMissingMedia}
          disabled={recoveringMissing}
          title={t('messages.recoverMissingMedia')}
          aria-label={t('messages.recoverMissingMedia')}
          className="gap-1.5"
        >
          {recoveringMissing ? <Loader2 className="animate-spin" /> : <Download />}
          <span className="hidden sm:inline">
            {recoveringMissing
              ? t('messages.recoveringMissingMedia')
              : t('messages.recoverMissingMedia')}
          </span>
        </Button>
      )}
      <Button
        variant="outline"
        size="icon"
        onClick={onRecoverHistory}
        disabled={syncing}
        title={t('messages.recoverTitle')}
        aria-label={t('messages.recoverTitle')}
      >
        <History className={syncing ? 'animate-spin' : ''} />
      </Button>
    </div>
  );
}

export default ThreadHeader;
