import { useCallback, useEffect, useMemo, useRef } from 'react';
import {
  focusManager,
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';

import useInstanceEvents from '@/hooks/useInstanceEvents';
import { usePolling } from '@/hooks/usePolling';
import * as messagesApi from '@/services/api/messages';
import type { HistoryCursor, HistoryPageArray } from '@/services/api/messages';
import { fetchServerStats } from '@/services/api/server';
import type { ChatSummary } from '@/types/messages';
import { chatKind } from '@/utils/chatTitle';
import { cachedThreadData } from '@/utils/threadCache';
import { mergeNewestPage } from '@/utils/threadMerge';
import {
  applyLiveMessageToChats,
  applyReceiptToChats,
  eventChatJid,
  eventToHistoryMessage,
  mergeLiveMessageThread,
  patchThreadStatuses,
  receiptUpdate,
} from '@/utils/liveUpdates';
import { toFeedEvent } from '@/utils/instanceEvents';
import {
  PAGE_SIZE,
  messageKeys,
  type FeatureFlags,
} from '@/constants/messages';
import type { ThreadData } from '@/utils/chatThread';

const EMPTY_NAMES: Record<string, string> = {};

export interface MessageThreadDataOptions {
  instanceId: string;
  token: string;
  selectedChat: string;
  wsEnabled: boolean;
  /** Whether the open thread is showing a search-jump context window. */
  jumpOpen: boolean;
  onAnnounce: (text: string) => void;
}

export function useMessageThreadData({
  instanceId,
  token,
  selectedChat,
  wsEnabled,
  jumpOpen,
  onAnnounce,
}: MessageThreadDataOptions) {
  const queryClient = useQueryClient();
  const refreshTimer = useRef<number | undefined>(undefined);
  const chatsRefreshTimer = useRef<number | undefined>(undefined);

  // Fetch only the newest page and fold it into the loaded thread. Invalidating
  // would refetch every loaded page in turn: one request per page for each
  // message, receipt and poll. See utils/threadMerge.ts.
  const refreshNewestPage = useCallback(
    async (instId: string, chat: string, instanceToken: string) => {
      const key = messageKeys.thread(instId, chat);
      if (!queryClient.getQueryData(key)) {
        await queryClient.invalidateQueries({ queryKey: key });
        return;
      }
      try {
        const fresh = await messagesApi.getHistory(instanceToken, chat, PAGE_SIZE);
        queryClient.setQueryData<ThreadData>(key, (old) =>
          mergeNewestPage(old, fresh, PAGE_SIZE, undefined)
        );
      } catch {
        // A failed refresh keeps what is on screen; the next event or poll retries.
      }
    },
    [queryClient]
  );

  const refreshThreadAndChats = useCallback(
    (withChats: boolean) => {
      if (!instanceId) return;
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current);
      refreshTimer.current = window.setTimeout(() => {
        if (selectedChat && token) {
          void refreshNewestPage(instanceId, selectedChat, token);
        }
        if (withChats) {
          void queryClient.invalidateQueries({
            queryKey: messageKeys.chats(instanceId),
          });
        }
      }, 400);
    },
    [instanceId, queryClient, selectedChat, token, refreshNewestPage]
  );

  // Coalesce conversation-list refreshes for new/unknown chats instead of
  // invalidating the list on every live event.
  const invalidateChatsSoon = useCallback(() => {
    if (!instanceId) return;
    if (chatsRefreshTimer.current) window.clearTimeout(chatsRefreshTimer.current);
    chatsRefreshTimer.current = window.setTimeout(() => {
      chatsRefreshTimer.current = undefined;
      void queryClient.invalidateQueries({
        queryKey: messageKeys.chats(instanceId),
      });
    }, 400);
  }, [instanceId, queryClient]);

  useEffect(
    () => () => {
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current);
      if (chatsRefreshTimer.current) window.clearTimeout(chatsRefreshTimer.current);
    },
    []
  );

  const wsStatus = useInstanceEvents(instanceId || undefined, (event) => {
    if (event.event === 'Message' || event.event === 'SendMessage') {
      const liveMessage = eventToHistoryMessage(event, instanceId);
      if (liveMessage) {
        const msgChat = liveMessage.chat_jid;
        let chatsPatched = false;
        if (instanceId) {
          const chatsKey = messageKeys.chats(instanceId);
          const existingChats = queryClient.getQueryData<ChatSummary[]>(chatsKey);
          if (existingChats) {
            const nextChats = applyLiveMessageToChats(
              existingChats,
              liveMessage,
              selectedChat
            );
            if (nextChats) {
              if (nextChats !== existingChats) {
                queryClient.setQueryData(chatsKey, nextChats);
              }
              chatsPatched = true;
            }
          }
        }
        if (!chatsPatched) {
          invalidateChatsSoon();
          // Unknown chat (for example an alternate LID spelling of the open
          // conversation): refresh the open thread as the safe fallback.
          if (selectedChat && msgChat !== selectedChat && instanceId && token) {
            void refreshNewestPage(instanceId, selectedChat, token);
          }
        }

        if (selectedChat && msgChat === selectedChat) {
          if (jumpOpen) {
            // The context window streams unseen newest-page rows via the
            // existing newest-page refresh.
            refreshThreadAndChats(false);
          } else if (instanceId) {
            const threadKey = messageKeys.thread(instanceId, selectedChat);
            if (queryClient.getQueryData<ThreadData>(threadKey)) {
              queryClient.setQueryData<ThreadData>(threadKey, (old) =>
                mergeLiveMessageThread(old, liveMessage)
              );
            } else if (token) {
              void refreshNewestPage(instanceId, selectedChat, token);
            }
          }
        }
      } else {
        // Events whose stored form is not derivable from the payload (edits,
        // revokes, reactions, media still downloading) fall back to the
        // newest-page refresh. Unrelated chats only need their list refreshed.
        const msgChat = eventChatJid(event);
        if (!msgChat || msgChat === selectedChat) {
          refreshThreadAndChats(true);
        } else {
          const knownChat = Boolean(
            instanceId &&
              queryClient
                .getQueryData<ChatSummary[]>(messageKeys.chats(instanceId))
                ?.some((c) => c.chat_jid === msgChat)
          );
          if (!knownChat && selectedChat && instanceId && token) {
            void refreshNewestPage(instanceId, selectedChat, token);
          }
          invalidateChatsSoon();
        }
      }

      // Screen-reader announcement for messages arriving outside the open
      // conversation (thread updates above are silent to AT users).
      if (event.event === 'Message') {
        const info = (event.data as { Info?: { Chat?: unknown } } | undefined)?.Info;
        const chat =
          typeof info?.Chat === 'string' ? info.Chat : eventChatJid(event);
        if (chat && chat !== selectedChat) {
          const feed = toFeedEvent(event, Date.now(), Date.now());
          onAnnounce(`${chat.split('@')[0]}: ${feed.summary}`);
        }
      }
    } else if (event.event === 'Receipt') {
      const update = receiptUpdate(event);
      if (update) {
        if (instanceId && selectedChat) {
          const threadKey = messageKeys.thread(instanceId, selectedChat);
          if (queryClient.getQueryData<ThreadData>(threadKey)) {
            queryClient.setQueryData<ThreadData>(threadKey, (old) =>
              patchThreadStatuses(old, update.ids, update.status)
            );
          }
        }
        if (instanceId) {
          const chatsKey = messageKeys.chats(instanceId);
          const existingChats = queryClient.getQueryData<ChatSummary[]>(chatsKey);
          if (existingChats) {
            const nextChats = applyReceiptToChats(existingChats, update.ids, update.status);
            if (nextChats !== existingChats) {
              queryClient.setQueryData(chatsKey, nextChats);
            }
          }
        }
      } else {
        refreshThreadAndChats(false);
      }
    }
  });
  // An open socket proves nothing when the instance publishes no events to it.
  const liveUpdates = wsEnabled && wsStatus === 'open';

  const chatsQuery = useQuery<ChatSummary[]>({
    queryKey: messageKeys.chats(instanceId),
    queryFn: () => messagesApi.listChats(token),
    enabled: Boolean(token),
    staleTime: 15_000,
    refetchInterval: liveUpdates ? false : 15_000,
  });
  const chats = useMemo(() => chatsQuery.data ?? [], [chatsQuery.data]);
  const chatsLoading = chatsQuery.isLoading;
  const statusChatJid = useMemo(
    () => chats.find((c) => chatKind(c.chat_jid) === 'status')?.chat_jid ?? '',
    [chats]
  );

  // Group subjects are resolved asynchronously after the fast list response.
  // If the first page contained an unnamed group, follow up once shortly so
  // its name appears without waiting for the regular poll/event refresh.
  const nameRefreshRef = useRef<{ key: string; attempts: number }>({
    key: '',
    attempts: 0,
  });
  useEffect(() => {
    const data = chatsQuery.data;
    if (!data || !instanceId) return;
    if (nameRefreshRef.current.key !== instanceId) {
      nameRefreshRef.current = { key: instanceId, attempts: 0 };
    }
    const state = nameRefreshRef.current;
    if (state.attempts >= 1) return;
    if (!data.some((c) => c.chat_jid.endsWith('@g.us') && !c.name)) return;
    const timer = window.setTimeout(() => {
      state.attempts += 1;
      void queryClient.refetchQueries({ queryKey: messageKeys.chats(instanceId) });
    }, 1500);
    return () => window.clearTimeout(timer);
  }, [chatsQuery.data, instanceId, queryClient]);

  const threadQuery = useInfiniteQuery({
    queryKey: messageKeys.thread(instanceId, selectedChat),
    queryFn: ({ pageParam }) =>
      messagesApi.getHistory(
        token,
        selectedChat,
        PAGE_SIZE,
        pageParam as HistoryCursor | undefined
      ),
    initialPageParam: undefined as HistoryCursor | undefined,
    getNextPageParam: (lastPage) => {
      const page = lastPage as HistoryPageArray;
      if (page.hasMore === false) return undefined;
      if (page.length < PAGE_SIZE) return undefined;
      const last = page[page.length - 1];
      return last ? { before: last.timestamp, beforeId: last.id } : undefined;
    },
    enabled: Boolean(token && selectedChat),
    staleTime: 10_000,
    // A normalized in-memory thread snapshot makes switching back to a chat
    // paint immediately while its newest page revalidates in the background.
    placeholderData: () => cachedThreadData(instanceId, selectedChat),
    // Refreshes go through refreshNewestPage (events, the poll below), never a
    // refetch of every loaded page.
    refetchOnWindowFocus: false,
  });

  // Without live events, poll the newest page while the tab is in front.
  usePolling(
    () => {
      if (focusManager.isFocused()) void refreshNewestPage(instanceId, selectedChat, token);
    },
    10_000,
    Boolean(selectedChat && token && instanceId && !liveUpdates)
  );

  const sendersQuery = useQuery<Record<string, string>>({
    queryKey: messageKeys.senders(instanceId, selectedChat),
    queryFn: () => messagesApi.getSenderNames(token, selectedChat),
    enabled:
      Boolean(token && selectedChat) &&
      chatKind(selectedChat) !== 'contact',
    staleTime: 60_000,
  });
  // Resolve the latest status author for the conversation-list preview even
  // while another chat is open. The selected status chat reuses sendersQuery.
  const statusNamesQuery = useQuery<Record<string, string>>({
    queryKey: messageKeys.senders(instanceId, statusChatJid),
    queryFn: () => messagesApi.getSenderNames(token, statusChatJid),
    enabled: Boolean(token && statusChatJid) && statusChatJid !== selectedChat,
    staleTime: 60_000,
  });

  const flagsQuery = useQuery({
    queryKey: messageKeys.flags,
    queryFn: fetchServerStats,
    staleTime: 60_000,
  });

  const flags = useMemo<FeatureFlags>(() => {
    const s = flagsQuery.data?.storage;
    return {
      historyEnabled: s?.historyEnabled ?? true,
      mediaLocal: s?.mediaLocal ?? true,
      webhookFiles: s?.webhookFiles ?? true,
      maxUploadBytes: s?.maxUploadBytes,
      loaded: flagsQuery.isFetched,
    };
  }, [flagsQuery.data, flagsQuery.isFetched]);

  return {
    wsStatus,
    liveUpdates,
    chatsQuery,
    chats,
    chatsLoading,
    statusChatJid,
    threadQuery,
    senders: sendersQuery.data ?? EMPTY_NAMES,
    statusSenders: statusNamesQuery.data ?? EMPTY_NAMES,
    flags,
    refreshNewestPage,
    refreshThreadAndChats,
  };
}
