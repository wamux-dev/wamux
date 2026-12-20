import type { RefObject } from 'react';
import { ArrowDown, Loader2 } from 'lucide-react';

import ThreadBubble from '@/components/messages/ThreadBubble';
import { Button, Skeleton } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/messages';
import type { VirtualRows } from '@/hooks/useVirtualRows';
import type { MessageGroup } from '@/hooks/useThreadView';
import type { HistoryMessage } from '@/types/messages';
import type { TargetReactions } from '@/utils/chatThread';
import { jidUser, type ChatKind } from '@/utils/chatTitle';
import { formatDay } from '@/utils/chatThread';
import { unreadLabel } from '@/utils/unread';
import type { JumpContext } from '@/constants/messages';

export interface MessageListProps {
  threadRef: RefObject<HTMLDivElement | null>;
  onScroll: () => void;
  activeJumpContext: JumpContext | null;
  jumpContextLoading: '' | 'older' | 'newer';
  onLoadJumpContext: (direction: 'older' | 'newer') => void;
  onBackToLatest: () => void;
  virtual: VirtualRows;
  virtualActive: boolean;
  hiddenLoadedCount: number;
  focusMessageId: string;
  hasMore: boolean;
  messagesLength: number;
  onShowEarlierLoaded: () => void;
  onLoadOlder: () => void;
  olderLoading: boolean;
  messagesLoading: boolean;
  orderedLength: number;
  renderedGroups: MessageGroup[];
  allGroups: MessageGroup[];
  showSenderNames: boolean;
  activeKind: ChatKind;
  selectedChat: string;
  activeChatName?: string;
  token: string;
  mediaLocal: boolean;
  namesForChat: Record<string, string>;
  messagesById: Map<string, HistoryMessage>;
  recoverMedia: (message: HistoryMessage) => Promise<void>;
  resolveSenderName: (jid: string) => string | undefined;
  openContact: (jid: string, fallbackName?: string) => void;
  jumpTarget: string;
  openMedia: (message: HistoryMessage) => void;
  reactionsByTarget: Map<string, TargetReactions>;
  onReact?: (message: HistoryMessage, emoji: string) => void;
  onReply?: (message: HistoryMessage) => void;
  onEdit?: (message: HistoryMessage) => void;
  onDeleteRequest?: (message: HistoryMessage) => void;
  firstUnreadId: string;
  unreadInThread: HistoryMessage[];
  atBottom: boolean;
  onScrollToBottom: () => void;
  unreadCount: number;
}

function MessageList({
  threadRef,
  onScroll,
  activeJumpContext,
  jumpContextLoading,
  onLoadJumpContext,
  onBackToLatest,
  virtual,
  virtualActive,
  hiddenLoadedCount,
  focusMessageId,
  hasMore,
  messagesLength,
  onShowEarlierLoaded,
  onLoadOlder,
  olderLoading,
  messagesLoading,
  orderedLength,
  renderedGroups,
  allGroups,
  showSenderNames,
  activeKind,
  selectedChat,
  activeChatName,
  token,
  mediaLocal,
  namesForChat,
  messagesById,
  recoverMedia,
  resolveSenderName,
  openContact,
  jumpTarget,
  openMedia,
  reactionsByTarget,
  onReact,
  onReply,
  onEdit,
  onDeleteRequest,
  firstUnreadId,
  unreadInThread,
  atBottom,
  onScrollToBottom,
  unreadCount,
}: MessageListProps) {
  const { t, locale } = useI18n();

  return (
    <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={threadRef}
        onScroll={onScroll}
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-3 sm:p-4"
      >
        {activeJumpContext && (
          <div
            data-testid="jump-context-banner"
            className="sticky top-0 z-10 mb-3 flex items-center justify-between gap-2 rounded-md border border-border bg-background/95 px-3 py-2 text-xs shadow-sm backdrop-blur"
          >
            <span>{t('messages.jumpContextBanner')}</span>
            <div className="flex flex-wrap items-center justify-end gap-1.5">
              {activeJumpContext.hasOlder && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => onLoadJumpContext('older')}
                  disabled={Boolean(jumpContextLoading)}
                >
                  {jumpContextLoading === 'older' && (
                    <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                  )}
                  {t('messages.loadOlder')}
                </Button>
              )}
              {activeJumpContext.hasNewer && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => onLoadJumpContext('newer')}
                  disabled={Boolean(jumpContextLoading)}
                >
                  {jumpContextLoading === 'newer' && (
                    <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                  )}
                  {t('messages.loadNewer')}
                </Button>
              )}
              <Button type="button" variant="outline" size="sm" onClick={onBackToLatest}>
                {t('messages.backToLatest')}
              </Button>
            </div>
          </div>
        )}
        {!virtualActive && !activeJumpContext && hiddenLoadedCount > 0 && !focusMessageId && (
          <div className="mb-3 flex justify-center">
            <Button variant="outline" size="sm" onClick={onShowEarlierLoaded}>
              {t('messages.showEarlierLoaded', { count: hiddenLoadedCount })}
            </Button>
          </div>
        )}
        {!virtualActive && !activeJumpContext && hasMore && messagesLength > 0 && (
          <div className="mb-3 flex justify-center">
            <Button
              variant="outline"
              size="sm"
              onClick={onLoadOlder}
              disabled={olderLoading}
            >
              {olderLoading ? t('common.loading') : t('messages.loadOlder')}
            </Button>
          </div>
        )}
        {messagesLoading ? (
          <div className="space-y-2">
            {Array.from({ length: 8 }).map((_, i) => (
              <Skeleton key={i} className="h-10 w-2/3" />
            ))}
          </div>
        ) : orderedLength === 0 ? (
          <p className="py-10 text-center text-sm text-muted-foreground">
            {t('messages.noMessages')}
          </p>
        ) : (
          <>
            {virtualActive && virtual.topPad > 0 && (
              <div
                aria-hidden
                data-testid="virtual-top-pad"
                style={{ height: virtual.topPad }}
              />
            )}
            {renderedGroups.map((group, groupIndex) => {
              const m = group.items[0];
              const albumKey = group.albumId;
              const albumItems = group.items;
              const prevGroup = virtualActive
                ? allGroups[virtual.range.start + groupIndex - 1]
                : renderedGroups[groupIndex - 1];
              const prev = prevGroup
                ? prevGroup.items[prevGroup.items.length - 1]
                : undefined;
              const newDay =
                !prev ||
                formatDay(prev.timestamp, locale) !==
                  formatDay(m.timestamp, locale);
              const showSender =
                showSenderNames &&
                !m.is_from_me &&
                (newDay ||
                  !prev ||
                  prev.is_from_me ||
                  prev.sender_jid !== m.sender_jid);
              const unreadInGroup = albumItems.some(
                (item) => item.message_id === firstUnreadId
              );
              return (
                <div key={group.key} data-message-row={group.key}>
                  {newDay && (
                    <div className="my-3 flex justify-center">
                      <span className="rounded-full bg-muted px-3 py-1 text-[11px] text-muted-foreground">
                        {formatDay(m.timestamp, locale)}
                      </span>
                    </div>
                  )}
                  {unreadInGroup && (
                    <div data-unread-divider className="my-3 flex justify-center">
                      <span className="rounded-full bg-primary/15 px-3 py-1 text-[11px] font-medium text-primary">
                        {t('messages.unreadCount', { count: unreadInThread.length })}
                      </span>
                    </div>
                  )}
                  <div
                    data-album-id={albumKey || undefined}
                    className={
                      albumKey && albumItems.length > 1
                        ? 'density-gap mb-3 rounded-xl border border-border/60 bg-background/50 p-1'
                        : undefined
                    }
                  >
                    {albumItems.map((item) => {
                      const quoted = item.quoted_message_id
                        ? messagesById.get(item.quoted_message_id)
                        : undefined;
                      return (
                        <ThreadBubble
                          key={item.message_id}
                          message={item}
                          token={token}
                          mediaLocal={mediaLocal}
                          senderName={
                            namesForChat[jidUser(item.sender_jid)] ||
                            (activeKind === 'contact' &&
                            item.sender_jid === selectedChat
                              ? activeChatName
                              : undefined)
                          }
                          showSender={
                            activeKind === 'status'
                              ? true
                              : albumItems.length === 1
                                ? showSender
                                : false
                          }
                          isStatus={activeKind === 'status'}
                          showStatusAuthor={activeKind === 'status'}
                          onRecoverMedia={recoverMedia}
                          quotedMessage={quoted}
                          quotedSenderName={
                            quoted && !quoted.is_from_me
                              ? resolveSenderName(quoted.sender_jid)
                              : undefined
                          }
                          onOpenContact={openContact}
                          highlighted={item.message_id === jumpTarget}
                          onOpenMedia={openMedia}
                          reactions={reactionsByTarget.get(item.message_id)?.reactions}
                          myReaction={reactionsByTarget.get(item.message_id)?.mine}
                          onReact={
                            activeKind === 'status' ? undefined : onReact
                          }
                          onReply={
                            activeKind === 'status' ? undefined : onReply
                          }
                          onEdit={
                            activeKind !== 'status' &&
                            item.is_from_me &&
                            item.message_type === 'text'
                              ? onEdit
                              : undefined
                          }
                          onDeleteRequest={
                            activeKind !== 'status' && item.is_from_me
                              ? onDeleteRequest
                              : undefined
                          }
                        />
                      );
                    })}
                  </div>
                </div>
              );
            })}
            {virtualActive && virtual.bottomPad > 0 && (
              <div
                aria-hidden
                data-testid="virtual-bottom-pad"
                style={{ height: virtual.bottomPad }}
              />
            )}
          </>
        )}
      </div>

      {!atBottom && orderedLength > 0 && (
        <Button
          type="button"
          size="icon"
          variant="outline"
          onClick={onScrollToBottom}
          className="absolute bottom-4 right-4 z-10 rounded-full shadow-md"
          title={t('messages.jumpToLatest')}
          aria-label={t('messages.jumpToLatest')}
        >
          <ArrowDown className="h-4 w-4" />
          {unreadCount > 0 && (
            <span className="absolute -right-1.5 -top-1.5 flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1 text-[11px] font-semibold text-primary-foreground">
              {unreadLabel(unreadCount)}
            </span>
          )}
        </Button>
      )}
    </div>
  );
}

export default MessageList;
