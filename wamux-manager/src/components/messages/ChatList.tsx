import { useDeferredValue, useEffect, useMemo, useRef, useState } from 'react';
import { Archive, BellOff, Pin, Search, X } from 'lucide-react';

import ChatAvatar from '@/components/messages/ChatAvatar';
import { Input, Skeleton } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/messages';
import { useVirtualRows } from '@/hooks/useVirtualRows';
import type { ChatSummary } from '@/types/messages';
import {
  chatHeading,
  chatKind,
  jidUser,
  type ChatKind,
} from '@/utils/chatTitle';
import { formatShort } from '@/utils/chatThread';
import { unreadLabel } from '@/utils/unread';
import { cn } from '@/utils/cn';

type TabId = 'all' | ChatKind;

// Below this many rows the DOM cost is negligible and keeping the native list
// avoids measure/scroll overhead; above it only the visible window is mounted.
const CHAT_VIRTUAL_THRESHOLD = 40;
const CHAT_ESTIMATE_HEIGHT = 78;

export interface ChatListProps {
  chats: ChatSummary[];
  loading: boolean;
  token: string;
  selectedChat: string;
  statusNames: Record<string, string>;
  mobileThread: boolean;
  onSelectChat: (chatJid: string) => void;
}

function ChatList({
  chats,
  loading,
  token,
  selectedChat,
  statusNames,
  mobileThread,
  onSelectChat,
}: ChatListProps) {
  const { t, locale } = useI18n();
  const [chatQuery, setChatQuery] = useState('');
  const [tab, setTab] = useState<TabId>('all');
  // Keep keystrokes immediate while the filtered list/counts settle in a
  // transition, so typing stays smooth on busy accounts.
  const deferredQuery = useDeferredValue(chatQuery);
  const listRef = useRef<HTMLDivElement>(null);

  // Chats matching the text filter, then the active tab.
  const filteredChats = useMemo(() => {
    const q = deferredQuery.trim().toLowerCase();
    if (!q) return chats;
    return chats.filter(
      (c) =>
        c.chat_jid.toLowerCase().includes(q) ||
        (c.name ?? '').toLowerCase().includes(q)
    );
  }, [chats, deferredQuery]);

  // Tab counts reflect the text filter, so a badge always matches what the tab
  // would show.
  const counts = useMemo(() => {
    const c = { all: filteredChats.length, contact: 0, group: 0, channel: 0, status: 0 };
    for (const chat of filteredChats) c[chatKind(chat.chat_jid)] += 1;
    return c;
  }, [filteredChats]);

  const tabs = useMemo(
    () =>
      [
        { id: 'all' as TabId, label: t('messages.tabAll'), count: counts.all },
        {
          id: 'status' as TabId,
          label: t('messages.sectionStatus'),
          count: counts.status,
        },
        {
          id: 'contact' as TabId,
          label: t('messages.sectionContacts'),
          count: counts.contact,
        },
        {
          id: 'group' as TabId,
          label: t('messages.sectionGroups'),
          count: counts.group,
        },
        {
          id: 'channel' as TabId,
          label: t('messages.sectionChannels'),
          count: counts.channel,
        },
      ].filter((tabDef) => tabDef.id === 'all' || tabDef.count > 0),
    [counts, t]
  );

  const activeTab: TabId = tabs.some((tabDef) => tabDef.id === tab)
    ? tab
    : 'all';

  const visibleChats = useMemo(() => {
    if (activeTab === 'all') return filteredChats;
    return filteredChats.filter((c) => chatKind(c.chat_jid) === activeTab);
  }, [filteredChats, activeTab]);

  const keys = useMemo(
    () => visibleChats.map((c) => c.chat_jid),
    [visibleChats]
  );

  const virtual = useVirtualRows({
    keys,
    scrollRef: listRef,
    focusKey: selectedChat,
    estimateHeight: CHAT_ESTIMATE_HEIGHT,
    overscan: 6,
    enabled: visibleChats.length > CHAT_VIRTUAL_THRESHOLD,
  });

  const renderedChats = virtual.active
    ? visibleChats.slice(virtual.range.start, virtual.range.end)
    : visibleChats;

  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = 0;
  }, [deferredQuery, activeTab]);

  return (
    <aside
      className={`min-h-0 flex-col border-r border-border ${
        mobileThread ? 'hidden lg:flex' : 'flex'
      }`}
    >
      <div className="space-y-2 border-b border-border p-3">
        <div className="relative">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            className="pl-8 pr-8"
            placeholder={t('messages.filterPlaceholder')}
            value={chatQuery}
            onChange={(e) => setChatQuery(e.target.value)}
          />
          {chatQuery && (
            <button
              type="button"
              onClick={() => setChatQuery('')}
              aria-label={t('messages.clearFilter')}
              title={t('messages.clearFilter')}
              className="absolute right-2 top-1/2 -translate-y-1/2 rounded-sm p-0.5 text-muted-foreground transition-colors hover:text-foreground"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      </div>

      {/* Category tabs (contacts / groups / channels) with counts, like the
          WhatsApp chat list. */}
      <div className="flex flex-wrap gap-1 border-b border-border p-2">
        {tabs.map((tabDef) => (
          <button
            key={tabDef.id}
            type="button"
            onClick={() => setTab(tabDef.id)}
            className={cn(
              'inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium transition-colors',
              activeTab === tabDef.id
                ? 'bg-primary text-primary-foreground'
                : 'text-muted-foreground hover:bg-muted'
            )}
          >
            {tabDef.label}
            <span
              className={cn(
                'rounded-full px-1.5 text-[10px] leading-4',
                activeTab === tabDef.id
                  ? 'bg-primary-foreground/20'
                  : 'bg-foreground/10'
              )}
            >
              {tabDef.count}
            </span>
          </button>
        ))}
      </div>

      <div
        ref={listRef}
        data-testid="chat-list-scroll"
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain"
      >
        {loading && chats.length === 0 ? (
          <div className="space-y-2 p-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-14 w-full" />
            ))}
          </div>
        ) : chats.length === 0 ? (
          <p className="p-4 text-sm text-muted-foreground">
            {t('messages.noChats')}
          </p>
        ) : visibleChats.length === 0 ? (
          <p className="p-4 text-sm text-muted-foreground">
            {t('messages.noMessagesFiltered')}
          </p>
        ) : (
          <>
            {virtual.active && virtual.topPad > 0 && (
              <div
                aria-hidden
                data-testid="chat-virtual-top-pad"
                style={{ height: virtual.topPad }}
              />
            )}
            {renderedChats.map((c) => {
              const { title, detail } = chatHeading(c.chat_jid, c.name, t);
              const isStatusChat = chatKind(c.chat_jid) === 'status';
              const statusAuthor = isStatusChat
                ? c.last_from_me
                  ? t('messages.you')
                  : statusNames[jidUser(c.last_sender_jid)] ||
                    jidUser(c.last_sender_jid) ||
                    t('messages.unknownSender')
                : '';
              const preview = ['delete', 'deleted'].includes(c.last_message_type)
                ? t('messages.deleted')
                : c.last_text_content ||
                  (c.last_message_type
                    ? `[${c.last_message_type}]`
                    : '');
              // The server clears this on unmute; a stale timestamp only keeps
              // the icon until the next chat-state refresh, so avoid reading
              // the clock during render.
              const muted =
                c.muted_until === -1 ||
                (typeof c.muted_until === 'number' && c.muted_until > 0);
              const state = [
                c.pinned ? 'pinned' : '',
                c.archived ? 'archived' : '',
                muted ? 'muted' : '',
              ]
                .filter(Boolean)
                .join(' ');
              const selected = selectedChat === c.chat_jid;
              return (
                <button
                  key={c.chat_jid}
                  data-message-row={c.chat_jid}
                  aria-current={selected ? 'true' : undefined}
                  onClick={() => onSelectChat(c.chat_jid)}
                  className={`flex w-full items-center gap-3 border-b border-border px-3 py-2 text-left transition-colors hover:bg-accent ${
                    selected ? 'bg-accent' : ''
                  }`}
                >
                  <ChatAvatar jid={c.chat_jid} token={token} label={title} />
                  <div className="min-w-0 flex-1">
                    <span className="flex items-center justify-between gap-2">
                      <span className="flex min-w-0 items-center gap-1">
                        <span className="truncate text-sm font-medium">
                          {title}
                        </span>
                        {state && (
                          <span
                            data-chat-state={state}
                            className="flex shrink-0 items-center gap-0.5 text-muted-foreground"
                          >
                            {c.pinned && <Pin className="h-3 w-3" aria-label="pinned" />}
                            {c.archived && <Archive className="h-3 w-3" aria-label="archived" />}
                            {muted && <BellOff className="h-3 w-3" aria-label="muted" />}
                          </span>
                        )}
                      </span>
                      <span
                        className={`shrink-0 text-[11px] ${
                          c.unread_count ? 'font-medium text-primary' : 'text-muted-foreground'
                        }`}
                      >
                        {formatShort(c.last_timestamp, locale)}
                      </span>
                    </span>
                    {detail && (
                      <span className="block truncate text-[10px] text-muted-foreground">
                        {detail}
                      </span>
                    )}
                    <span className="flex items-center justify-between gap-2">
                      <span className="truncate text-xs text-muted-foreground">
                        {isStatusChat
                          ? `${statusAuthor}${preview ? `: ${preview}` : ''}`
                          : `${c.last_from_me ? t('messages.youPrefix') : ''}${preview}`}
                      </span>
                      {c.unread_count ? (
                        <span
                          className="flex h-5 min-w-5 shrink-0 animate-in items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-semibold text-primary-foreground zoom-in-95 fade-in-0 duration-150"
                          aria-label={t('messages.unreadCount', { count: c.unread_count })}
                        >
                          {unreadLabel(c.unread_count)}
                        </span>
                      ) : (
                        <span className="shrink-0 text-[10px] text-muted-foreground">
                          {t('messages.messageCount', {
                            count: c.message_count,
                          })}
                        </span>
                      )}
                    </span>
                  </div>
                </button>
              );
            })}
            {virtual.active && virtual.bottomPad > 0 && (
              <div
                aria-hidden
                data-testid="chat-virtual-bottom-pad"
                style={{ height: virtual.bottomPad }}
              />
            )}
          </>
        )}
      </div>
    </aside>
  );
}

export default ChatList;
