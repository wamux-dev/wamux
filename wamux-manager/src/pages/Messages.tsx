import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type CSSProperties,
  type DragEvent,
} from 'react';
import {
  focusManager,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import {
  AlertCircle,
  Archive,
  ArrowDown,
  ArrowLeft,
  BellOff,
  Download,
  FlaskConical,
  History,
  Images,
  Loader2,
  Smile,
  MessageSquare,
  MessageSquarePlus,
  Mic,
  Paperclip,
  Pause,
  Pin,
  Play,
  RefreshCw,
  Search,
  SendHorizontal,
  Settings,
  Trash2,
  Wifi,
  WifiOff,
  X,
} from 'lucide-react';
import { Link, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';

import { Button, ConfirmDialog, Input, Skeleton } from '@/components/ui';
import NewChatDialog from '@/components/messages/NewChatDialog';
import MediaViewer from '@/components/messages/MediaViewer';
import ThreadBubble from '@/components/messages/ThreadBubble';
import VoiceWaveform from '@/components/messages/VoiceWaveform';
import ChatAvatar from '@/components/messages/ChatAvatar';
import FeatureNotice from '@/components/messages/FeatureNotice';
import TestMessageModal from '@/components/instances/TestMessageModal';
import { useI18n } from '@/i18n/I18nContext';
import useInstances from '@/hooks/useInstances';
import ThreadSearch from '@/components/messages/ThreadSearch';
import MediaGallery from '@/components/messages/MediaGallery';
import ContactInfoPanel, { type ContactTarget } from '@/components/messages/ContactInfoPanel';
import EmojiPicker from '@/components/messages/EmojiPicker';
import { loadDraft, saveDraft } from '@/utils/drafts';
import { enqueueQueuedSend, isQueueableSendError, saveQueuedBlob } from '@/utils/sendQueue';
import { useSendQueue } from '@/hooks/useSendQueue';
import { useVirtualRows } from '@/hooks/useVirtualRows';
import useInstanceEvents from '@/hooks/useInstanceEvents';
import { useVoiceRecorder } from '@/hooks/useVoiceRecorder';
import { usePolling } from '@/hooks/usePolling';
import { PANE_MAX, PANE_MIN, useResizablePane } from '@/hooks/useResizablePane';
import * as messagesApi from '@/services/api/messages';
import type { HistoryCursor, HistoryPageArray } from '@/services/api/messages';
import { fetchServerStats } from '@/services/api/server';
import { toFeedEvent } from '@/utils/instanceEvents';
import type { ChatSummary, HistoryMessage } from '@/types/messages';
import { cn } from '@/utils/cn';
import { applyEdits } from '@/utils/messageEdits';
import { unreadLabel, unreadMessages } from '@/utils/unread';
import { chatHeading, chatKind, jidUser, type ChatKind } from '@/utils/chatTitle';
import { humanSize, showsInline } from '@/utils/fileInfo';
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
import { cachedThreadData, saveThreadCache } from '@/utils/threadCache';
import {
  addOptimisticMessage,
  aggregateReactions,
  fileKind,
  formatDay,
  formatShort,
  nowDbTimestamp,
  optimisticReactionMessage,
  patchThreadMessage,
  removeMessage,
  upsertChatSummary,
} from '@/utils/chatThread';
import type { ThreadData } from '@/utils/chatThread';
import '@/i18n/namespaces/messages';

const PAGE_SIZE = 50;
// Windowing bounds the DOM on long loaded threads. Older loaded messages stay
// one click away, and a deep search jump renders a window around the hit plus
// the newest tail instead of mounting every loaded page.
const MESSAGE_RENDER_CHUNK = 120;
const MESSAGE_FOCUS_RADIUS = 30;
// When to look for what a history request brought in.
const RECOVER_RELOAD_DELAYS_MS = [4000, 12000, 30000];
// A media retry asks WhatsApp (or history sync) for the file and the phone
// answers asynchronously; poll the recovery endpoint briefly before giving up.
const MEDIA_RECOVERY_RETRY_DELAYS_MS = [0, 2500, 5000, 9000, 15000];

type TabId = 'all' | ChatKind;

interface SendVars {
  instanceId: string;
  token: string;
  chat: string;
  text: string;
  file: File | null;
  quoted?: messagesApi.QuotedPayload;
}

interface SendContext {
  previousThread?: ThreadData;
  previousChats?: ChatSummary[];
  tempId?: string;
}

// Feature flags reported by GET /server/stats. When mediaLocal/history are off
// there is nothing stored to preview or read back, and the UI says so.
interface FeatureFlags {
  historyEnabled: boolean;
  mediaLocal: boolean;
  webhookFiles: boolean;
  maxUploadBytes?: number;
  loaded: boolean;
}

const JUMP_HIGHLIGHT_MS = 2500;

const messageKeys = {
  chats: (instanceId: string) => ['message-chats', instanceId] as const,
  thread: (instanceId: string, chat: string) =>
    ['message-thread', instanceId, chat] as const,
  senders: (instanceId: string, chat: string) =>
    ['message-senders', instanceId, chat] as const,
  // Share the sidebar's server-stats query rather than issuing a duplicate
  // /server/stats request under a second key.
  flags: ['server-stats'] as const,
};

// Larger files stream through the server, which only works for these two kinds.

interface MessageGroup {
  key: string;
  albumId: string;
  items: HistoryMessage[];
}

/** Group consecutive album items while preserving every other message as a single row. */
function buildMessageGroups(rows: HistoryMessage[]): MessageGroup[] {
  const groups: MessageGroup[] = [];
  for (const message of rows) {
    const albumId = message.album_id ?? '';
    const last = groups[groups.length - 1];
    if (albumId && last && last.albumId === albumId) {
      last.items.push(message);
      continue;
    }
    groups.push({
      key: albumId ? `album:${albumId}:${message.message_id}` : message.message_id,
      albumId,
      items: [message],
    });
  }
  for (const group of groups) {
    if (group.items.length > 1) {
      group.items.sort((a, b) => (a.album_index ?? 0) - (b.album_index ?? 0));
    }
  }
  return groups;
}

export default function Messages() {
  const { t, locale } = useI18n();
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const {
    instances,
    isLoading: instancesLoading,
  } = useInstances();
  const connected = useMemo(
    () => instances.filter((i) => i.connected),
    [instances]
  );

  // `?instance=` is how a card opens this inbox. The id is the URL string,
  // not a field off the instance object, so later memos can depend on it.
  // Fall back to the first connected instance when the link does not name one.
  const requestedId = searchParams.get('instance') || '';
  const chatParam = searchParams.get('chat') || '';
  const jumpParam = searchParams.get('jump') || '';
  const requested = instances.find((i) => i.id === requestedId);
  const instanceId = requested?.connected ? requestedId : connected[0]?.id || '';
  const instance = useMemo(
    () => instances.find((i) => i.id === instanceId),
    [instances, instanceId]
  );
  const token = instance?.apikey ?? '';
  // Live events are only published to /ws when the instance's WebSocket option
  // is enabled; otherwise the socket connects but stays silent.
  const wsEnabled =
    instance?.websocketEnable === 'enabled' ||
    instance?.websocketEnable === 'true';

  const [refreshing, setRefreshing] = useState(false);
  const [chatQuery, setChatQuery] = useState('');
  const [tab, setTab] = useState<TabId>('all');

  const [selectedChat, setSelectedChat] = useState('');
  const [searchOpen, setSearchOpen] = useState(false);
  const [jumpTarget, setJumpTarget] = useState('');
  const [draft, setDraft] = useState('');
  const [replyTo, setReplyTo] = useState<HistoryMessage | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<HistoryMessage | null>(null);
  const draftInputRef = useRef<HTMLInputElement | null>(null);
  const [attachFile, setAttachFile] = useState<File | null>(null);
  const [attachPreview, setAttachPreview] = useState('');
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  const [sending, setSending] = useState(false);
  const [sendingStatus, setSendingStatus] = useState(false);
  const [statusFile, setStatusFile] = useState<File | null>(null);
  const [statusError, setStatusError] = useState<string | null>(null);
  const statusFileInputRef = useRef<HTMLInputElement | null>(null);
  const [recoveryJob, setRecoveryJob] = useState<messagesApi.MediaRecoveryJob | null>(null);
  const voice = useVoiceRecorder();
  const previewAudioRef = useRef<HTMLAudioElement | null>(null);
  // The paused take's preview URL lives exactly as long as its blob.
  const previewUrl = useMemo(
    () => (voice.previewBlob ? URL.createObjectURL(voice.previewBlob) : null),
    [voice.previewBlob]
  );
  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
    };
  }, [previewUrl]);
  // Playback state resets whenever the previewed blob changes (render-phase
  // reset, like useMediaSrc's key change).
  const [previewUi, setPreviewUi] = useState<{
    blob: Blob | null;
    playing: boolean;
    progress: number;
  }>({ blob: null, playing: false, progress: 0 });
  if (previewUi.blob !== voice.previewBlob) {
    setPreviewUi({ blob: voice.previewBlob, playing: false, progress: 0 });
  }
  const previewPlaying = previewUi.playing;
  const previewProgress = previewUi.progress;

  const togglePreview = () => {
    const audio = previewAudioRef.current;
    if (!audio) return;
    if (previewPlaying) audio.pause();
    else void audio.play()?.catch(() => undefined);
  };

  const seekPreview = (fraction: number) => {
    const audio = previewAudioRef.current;
    if (audio && Number.isFinite(audio.duration) && audio.duration > 0) {
      audio.currentTime = fraction * audio.duration;
      setPreviewUi((prev) => ({ ...prev, progress: fraction }));
    }
  };

  const resumeVoiceNote = () => {
    previewAudioRef.current?.pause();
    voice.resume();
  };

  const deleteVoiceNote = () => {
    previewAudioRef.current?.pause();
    voice.cancel();
  };
  // Persist the draft text per chat as it changes (attachments stay
  // session-only; Files cannot be stored).
  useEffect(() => {
    saveDraft(instanceId, selectedChat, draft);
  }, [draft, instanceId, selectedChat]);

  const [mobileThread, setMobileThread] = useState(false);
  const [testModalOpen, setTestModalOpen] = useState(false);
  const [newChatOpen, setNewChatOpen] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [recoveringMissing, setRecoveringMissing] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [renderedCount, setRenderedCount] = useState(MESSAGE_RENDER_CHUNK);
  const [focusMessageId, setFocusMessageId] = useState('');
  const [jumpContext, setJumpContext] = useState<{
    chat: string;
    targetId: string;
    messages: HistoryMessage[];
    hasOlder: boolean;
    hasNewer: boolean;
    oldestId: string;
    newestId: string;
    baselineIds: string[];
  } | null>(null);
  const [jumpContextLoading, setJumpContextLoading] = useState<'' | 'older' | 'newer'>('');
  const [viewer, setViewer] = useState<{
    items: HistoryMessage[];
    index: number;
  } | null>(null);

  const [atBottom, setAtBottom] = useState(true);
  const atBottomRef = useRef(true);
  // Where the divider goes in the open chat. It stays until the chat is left, so the
  // reader keeps their place after the badge has cleared.
  const [unreadMark, setUnreadMark] = useState<{ chat: string; readAt: string } | null>(null);
  const justOpenedRef = useRef(false);
  const appliedChatRef = useRef('');
  const appliedJumpRef = useRef('');
  const [galleryOpen, setGalleryOpen] = useState(false);
  const [contactTarget, setContactTarget] = useState<ContactTarget | null>(null);
  const [contactChatName, setContactChatName] = useState<{ jid: string; name: string } | null>(null);
  const senderRefreshRef = useRef('');
  const statusSenderRefreshRef = useRef('');
  const [emojiOpen, setEmojiOpen] = useState(false);
  const [announce, setAnnounce] = useState('');
  const scrollToUnreadRef = useRef(false);
  const [pageVisible, setPageVisible] = useState(!document.hidden);
  const threadRef = useRef<HTMLDivElement>(null);
  const panesRef = useRef<HTMLDivElement>(null);
  const listPane = useResizablePane('wamux.messages.listWidth', panesRef);
  const prevChatRef = useRef('');
  const prevCountRef = useRef(0);
  const refreshTimer = useRef<number | undefined>(undefined);
  const chatsRefreshTimer = useRef<number | undefined>(undefined);
  const batchRefreshTimers = useRef<number[]>([]);
  const pendingPrependRef = useRef<{
    height: number;
    top: number;
    minLength: number;
  } | null>(null);
  const pendingBottomRef = useRef(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const objectUrlRef = useRef('');

  const {
    queue: queuedSends,
    processing: queueProcessing,
    retryItem: retryQueuedSend,
    retryAll: retryAllQueued,
    removeItem: removeQueuedSend,
  } = useSendQueue({
    instanceId,
    token,
    onDelivered: (item) => {
      void queryClient.invalidateQueries({
        queryKey: messageKeys.thread(instanceId, item.chat),
      });
      void queryClient.invalidateQueries({
        queryKey: messageKeys.chats(instanceId),
      });
    },
  });
  const queueForChat = useMemo(
    () => queuedSends.filter((item) => item.chat === selectedChat),
    [queuedSends, selectedChat]
  );

  // Per-chat drafts: when the (instance, chat) pair changes, swap the
  // composer text for that chat's saved draft and drop reply/edit context.
  // Render-phase adjust, like the palette's query reset.
  const draftKey = `${instanceId}|${selectedChat}`;
  const [draftKeyState, setDraftKeyState] = useState(draftKey);
  if (draftKey !== draftKeyState) {
    setDraftKeyState(draftKey);
    setDraft(loadDraft(instanceId, selectedChat));
    setReplyTo(null);
    setEditingId(null);
  }

  // setAttachment swaps the pending file, revoking the previous preview URL.
  // The preview is an opaque blob: URL from the browser, and React escapes the
  // src attribute, so it is never parsed as markup.
  const setAttachment = useCallback((file: File | null) => {
    if (objectUrlRef.current) {
      URL.revokeObjectURL(objectUrlRef.current);
      objectUrlRef.current = '';
    }
    if (
      file &&
      (file.type.startsWith('image/') || file.type.startsWith('video/'))
    ) {
      objectUrlRef.current = URL.createObjectURL(file);
    }
    setAttachFile(file);
    setAttachPreview(objectUrlRef.current);
  }, []);

  // Attachments cannot persist like drafts; drop the pending file when the
  // conversation changes instead of carrying it into the wrong chat.
  const attachChatRef = useRef(selectedChat);
  useEffect(() => {
    if (attachChatRef.current !== selectedChat) {
      attachChatRef.current = selectedChat;
      setAttachment(null);
      setStatusFile(null);
      setStatusError(null);
    }
  }, [selectedChat, setAttachment]);

  useEffect(
    () => () => {
      if (objectUrlRef.current) URL.revokeObjectURL(objectUrlRef.current);
    },
    []
  );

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

  const wsStatus = useInstanceEvents(instance?.id, (event) => {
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
          if (
            selectedChat &&
            msgChat !== selectedChat &&
            instanceId &&
            token
          ) {
            void refreshNewestPage(instanceId, selectedChat, token);
          }
        }

        if (selectedChat && msgChat === selectedChat) {
          const jumpOpen = Boolean(jumpContext && jumpContext.chat === selectedChat);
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
      // selectedChat is read from the closure; useInstanceEvents keeps the
      // latest callback, so it never goes stale.
      if (event.event === 'Message') {
        const info = (event.data as { Info?: { Chat?: unknown } } | undefined)?.Info;
        const chat =
          typeof info?.Chat === 'string' ? info.Chat : eventChatJid(event);
        if (chat && chat !== selectedChat) {
          const feed = toFeedEvent(event, Date.now(), Date.now());
          setAnnounce(`${chat.split('@')[0]}: ${feed.summary}`);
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

  useEffect(
    () => () => {
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current);
      if (chatsRefreshTimer.current) window.clearTimeout(chatsRefreshTimer.current);
      for (const timer of batchRefreshTimers.current) window.clearTimeout(timer);
      batchRefreshTimers.current = [];
    },
    []
  );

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
  const nameRefreshRef = useRef<{ key: string; attempts: number }>({ key: '', attempts: 0 });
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

  const activeJumpContext =
    jumpContext && jumpContext.chat === selectedChat ? jumpContext : null;
  const messages = useMemo(() => {
    const byId = new Map<string, HistoryMessage>();
    if (activeJumpContext) {
      for (const message of activeJumpContext.messages) byId.set(message.message_id, message);
      // Stream live/unseen newest-page messages into the jump context without
      // pulling the whole gap between the hit and the newest stored page.
      const baseline = new Set(activeJumpContext.baselineIds);
      for (const message of threadQuery.data?.pages?.[0] ?? []) {
        if (!baseline.has(message.message_id)) byId.set(message.message_id, message);
      }
    } else {
      for (const page of threadQuery.data?.pages ?? []) {
        for (const message of page) byId.set(message.message_id, message);
      }
    }
    const sorted = Array.from(byId.values()).sort((a, b) => {
      if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? 1 : -1;
      return a.id < b.id ? 1 : -1;
    });
    return applyEdits(sorted);
  }, [threadQuery.data, activeJumpContext]);

  useEffect(() => {
    if (!instanceId || !selectedChat || activeJumpContext) return;
    saveThreadCache(instanceId, selectedChat, messages);
  }, [instanceId, selectedChat, messages, activeJumpContext]);

  // Reactions render as chips on their target bubble, not as thread rows.
  const reactionsByTarget = useMemo(() => aggregateReactions(messages), [messages]);

  const ordered = useMemo(
    () => [...messages].reverse().filter((m) => m.message_type !== 'reaction'),
    [messages]
  );
  const visibleOrdered = useMemo(() => {
    if (ordered.length <= renderedCount && !focusMessageId) return ordered;
    const indices = new Set<number>();
    const tailStart = Math.max(0, ordered.length - renderedCount);
    for (let i = tailStart; i < ordered.length; i += 1) indices.add(i);
    if (focusMessageId) {
      const target = ordered.findIndex((m) => m.message_id === focusMessageId);
      if (target >= 0) {
        const start = Math.max(0, target - MESSAGE_FOCUS_RADIUS);
        const end = Math.min(ordered.length, target + MESSAGE_FOCUS_RADIUS + 1);
        for (let i = start; i < end; i += 1) indices.add(i);
      }
    }
    return [...indices].sort((a, b) => a - b).map((i) => ordered[i]);
  }, [ordered, renderedCount, focusMessageId]);
  const allGroups = useMemo(() => buildMessageGroups(ordered), [ordered]);
  const allGroupKeys = useMemo(
    () => allGroups.map((group) => group.key),
    [allGroups]
  );
  const focusGroupKey = useMemo(() => {
    const target = focusMessageId || jumpTarget;
    if (!target) return undefined;
    return allGroups.find((group) =>
      group.items.some((item) => item.message_id === target)
    )?.key;
  }, [allGroups, focusMessageId, jumpTarget]);
  const virtual = useVirtualRows({
    keys: allGroupKeys,
    scrollRef: threadRef,
    focusKey: focusGroupKey,
    enabled: ordered.length > MESSAGE_RENDER_CHUNK && !activeJumpContext,
  });
  const virtualActive = virtual.active;
  const virtualScrollToKey = virtual.scrollToKey;
  const virtualScrollTop = virtual.scrollTop;
  const fallbackGroups = useMemo(
    () => buildMessageGroups(visibleOrdered),
    [visibleOrdered]
  );
  const renderedGroups = virtualActive
    ? allGroups.slice(virtual.range.start, virtual.range.end)
    : fallbackGroups;
  const hiddenLoadedCount = ordered.length - visibleOrdered.length;
  const missingMediaCount = useMemo(
    () =>
      ordered.filter(
        (m) =>
          !m.media_url &&
          ['image', 'video', 'audio', 'document', 'sticker'].includes(
            m.message_type
          )
      ).length,
    [ordered]
  );
  const hasMore = Boolean(threadQuery.hasNextPage);
  const messagesLoading = threadQuery.isLoading;
  const olderLoading = threadQuery.isFetchingNextPage;

  const activeChat = useMemo(
    () => chats.find((c) => c.chat_jid === selectedChat),
    [chats, selectedChat]
  );
  const activeKind = selectedChat ? chatKind(selectedChat) : 'contact';
  const showSenderNames = activeKind !== 'contact';
  const namesForChat = useMemo<Record<string, string>>(
    () => sendersQuery.data ?? {},
    [sendersQuery.data]
  );
  const statusNames = useMemo<Record<string, string>>(
    () =>
      statusChatJid && statusChatJid === selectedChat
        ? namesForChat
        : statusNamesQuery.data ?? {},
    [statusChatJid, selectedChat, namesForChat, statusNamesQuery.data]
  );
  const contactChatFallback =
    contactChatName?.jid === selectedChat ? contactChatName.name : undefined;
  const activeHeading = chatHeading(
    selectedChat,
    activeChat?.name || contactChatFallback,
    t
  );
  const resolveSenderName = useCallback(
    (jid: string) => {
      if (!jid) return undefined;
      const user = jidUser(jid);
      return (
        namesForChat[user] ||
        (activeKind === 'contact' && activeChat?.name?.trim()
          ? activeChat.name.trim()
          : undefined)
      );
    },
    [namesForChat, activeKind, activeChat]
  );
  const missingSenderKey = useMemo(() => {
    const users = new Set<string>();
    for (const message of messages) {
      if (message.sender_jid) users.add(jidUser(message.sender_jid));
    }
    return [...users].filter((user) => user && !namesForChat[user]).sort().join(',');
  }, [messages, namesForChat]);
  useEffect(() => {
    if (!token || !selectedChat || !missingSenderKey) {
      senderRefreshRef.current = '';
      return;
    }
    const key = `${instanceId}|${selectedChat}|${missingSenderKey}`;
    if (senderRefreshRef.current === key) return;
    senderRefreshRef.current = key;
    const timer = window.setTimeout(() => {
      void queryClient.refetchQueries({
        queryKey: messageKeys.senders(instanceId, selectedChat),
        exact: true,
      });
    }, 50);
    return () => window.clearTimeout(timer);
  }, [instanceId, selectedChat, token, missingSenderKey, queryClient]);
  const statusLast = useMemo(
    () => chats.find((c) => c.chat_jid === statusChatJid),
    [chats, statusChatJid]
  );
  const missingStatusSender =
    statusLast && !statusLast.last_from_me
      ? jidUser(statusLast.last_sender_jid)
      : '';
  useEffect(() => {
    if (
      !token ||
      !statusChatJid ||
      statusChatJid === selectedChat ||
      !missingStatusSender ||
      statusNames[missingStatusSender]
    ) {
      statusSenderRefreshRef.current = '';
      return;
    }
    const key = `${instanceId}|${statusChatJid}|${missingStatusSender}`;
    if (statusSenderRefreshRef.current === key) return;
    statusSenderRefreshRef.current = key;
    const timer = window.setTimeout(() => {
      void queryClient.refetchQueries({
        queryKey: messageKeys.senders(instanceId, statusChatJid),
        exact: true,
      });
    }, 50);
    return () => window.clearTimeout(timer);
  }, [
    instanceId,
    statusChatJid,
    selectedChat,
    token,
    missingStatusSender,
    statusNames,
    queryClient,
  ]);
  const openContact = useCallback((jid: string, fallbackName?: string) => {
    if (!jid) return;
    setContactTarget({ jid, fallbackName });
  }, [setContactTarget]);
  const messagesById = useMemo(
    () => new Map(messages.map((m) => [m.message_id, m])),
    [messages]
  );
  const mediaMessages = useMemo(
    () =>
      ordered.filter(
        (m) => Boolean(m.media_url) && showsInline(m) && !m.media_mimetype.startsWith('audio/')
      ),
    [ordered]
  );

  // Reset the conversation view when the selected instance changes, during
  // render rather than in an effect.
  const [lastToken, setLastToken] = useState(token);
  if (token !== lastToken) {
    setLastToken(token);
    setSelectedChat('');
    setMobileThread(false);
    setNewChatOpen(false);
    setViewer(null);
    setRenderedCount(MESSAGE_RENDER_CHUNK);
    setFocusMessageId('');
    setJumpContext(null);
  }

  // Keep the thread scrolled to the newest message when the chat opens or when
  // new messages arrive while the user is already at the bottom. Loading older
  // pages must not move the viewport.
  useEffect(() => {
    const el = threadRef.current;
    if (!el) return;
    const chatChanged = prevChatRef.current !== selectedChat;
    const grew = ordered.length > prevCountRef.current;
    if (chatChanged || (atBottomRef.current && grew)) {
      el.scrollTop = el.scrollHeight;
      atBottomRef.current = true;
      setAtBottom(true);
    }
    prevChatRef.current = selectedChat;
    prevCountRef.current = ordered.length;
  }, [selectedChat, ordered.length, messagesLoading]);

  const handleScroll = () => {
    const el = threadRef.current;
    if (!el) return;
    const bottom =
      el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    atBottomRef.current = bottom;
    setAtBottom(bottom);
  };

  const scrollToBottom = () => {
    const el = threadRef.current;
    if (!el) return;
    if (activeJumpContext) {
      setJumpContext(null);
      setFocusMessageId('');
      setJumpTarget('');
      setRenderedCount(MESSAGE_RENDER_CHUNK);
    }
    if (virtualActive) {
      const lastKey = allGroupKeys[allGroupKeys.length - 1];
      if (lastKey) virtualScrollToKey(lastKey, 'end');
      else el.scrollTop = el.scrollHeight;
    } else if (!focusMessageId && ordered.length <= renderedCount) {
      el.scrollTop = el.scrollHeight;
    } else {
      pendingBottomRef.current = true;
      setFocusMessageId('');
      setRenderedCount((n) => Math.max(n, MESSAGE_RENDER_CHUNK));
    }
    atBottomRef.current = true;
    setAtBottom(true);
  };

  useLayoutEffect(() => {
    const pending = pendingPrependRef.current;
    const el = threadRef.current;
    if (!pending || !el) return;
    if (ordered.length < pending.minLength && visibleOrdered.length < pending.minLength) return;
    pendingPrependRef.current = null;
    const delta = el.scrollHeight - pending.height;
    el.scrollTop = pending.top + Math.max(0, delta);
  }, [visibleOrdered.length, ordered.length]);

  useLayoutEffect(() => {
    if (!pendingBottomRef.current) return;
    pendingBottomRef.current = false;
    const el = threadRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
  }, [visibleOrdered.length, focusMessageId, ordered.length]);

  useEffect(() => {
    if (!virtualActive || !focusGroupKey) return;
    virtualScrollToKey(focusGroupKey, 'center');
  }, [focusGroupKey, virtualActive, virtualScrollToKey]);

  const showEarlierLoaded = () => {
    const el = threadRef.current;
    if (!el) return;
    pendingPrependRef.current = {
      height: el.scrollHeight,
      top: el.scrollTop,
      minLength: visibleOrdered.length + 1,
    };
    setFocusMessageId('');
    setRenderedCount((n) => Math.min(ordered.length, n + MESSAGE_RENDER_CHUNK));
  };

  // A chat with unread messages opens at the first of them, and otherwise follows the
  // conversation. Messages arriving while scrolled up get the divider too.
  const unreadCount = activeChat?.unread_count ?? 0;
  useEffect(() => {
    if (!selectedChat || !activeChat) return;
    const opening = justOpenedRef.current;
    justOpenedRef.current = false;
    if (unreadCount === 0 || unreadMark?.chat === selectedChat) return;
    if (opening || !atBottomRef.current) {
      scrollToUnreadRef.current = opening;
      setUnreadMark({ chat: selectedChat, readAt: activeChat.last_read_at ?? '' });
    }
  }, [selectedChat, activeChat, unreadCount, unreadMark]);

  const unreadInThread = useMemo(
    () =>
      unreadMark?.chat === selectedChat ? unreadMessages(ordered, unreadMark.readAt) : [],
    [ordered, unreadMark, selectedChat]
  );
  const firstUnreadId = unreadInThread[0]?.message_id ?? '';

  useEffect(() => {
    if (!firstUnreadId || !scrollToUnreadRef.current) return;
    scrollToUnreadRef.current = false;
    threadRef.current
      ?.querySelector('[data-unread-divider]')
      ?.scrollIntoView({ block: 'center' });
    handleScroll();
  }, [firstUnreadId]);

  useEffect(() => {
    const onChange = () => setPageVisible(!document.hidden);
    document.addEventListener('visibilitychange', onChange);
    return () => document.removeEventListener('visibilitychange', onChange);
  }, []);

  // Read means seen: the chat is open on the newest message, in a tab being looked at.
  const newestTimestamp = ordered[ordered.length - 1]?.timestamp ?? '';
  useEffect(() => {
    if (!token || !selectedChat || !newestTimestamp || unreadCount === 0) return;
    if (!pageVisible || !atBottom || !atBottomRef.current) return;
    if (!mobileThread && window.matchMedia('(max-width: 1023px)').matches) return;
    queryClient.setQueryData<ChatSummary[]>(messageKeys.chats(instanceId), (list) =>
      list?.map((c) =>
        c.chat_jid === selectedChat
          ? { ...c, unread_count: 0, last_read_at: newestTimestamp }
          : c
      )
    );
    messagesApi.markChatRead(token, selectedChat, newestTimestamp).catch(() => {
      // The badge comes back on the next refresh, which is the right state.
    });
  }, [
    token,
    selectedChat,
    newestTimestamp,
    unreadCount,
    pageVisible,
    atBottom,
    mobileThread,
    instanceId,
    queryClient,
  ]);

  const openChat = useCallback((chat: string, contactName?: string) => {
    if (!chat) return;
    setContactChatName(contactName ? { jid: chat, name: contactName } : null);
    setContactTarget(null);
    justOpenedRef.current = true;
    setUnreadMark(null);
    setSelectedChat(chat);
    setSearchOpen(false);
    setJumpTarget('');
    setRenderedCount(MESSAGE_RENDER_CHUNK);
    setFocusMessageId('');
    setJumpContext(null);
    setMobileThread(true);
    atBottomRef.current = true;
    setAtBottom(true);
    // Listed so the compiler keeps this callback; both setters are stable.
  }, [
    setContactChatName,
    setContactTarget,
    setSelectedChat,
    setUnreadMark,
    setSearchOpen,
    setJumpTarget,
    setRenderedCount,
    setFocusMessageId,
    setJumpContext,
    setMobileThread,
    setAtBottom,
  ]);

  // A hit can be older than what is loaded. Ask the server for a small context
  // window around it instead of fetching every page back to it.
  const jumpToMessage = useCallback(
    async (messageId: string) => {
      const isLoaded = (pages: HistoryMessage[][] | undefined) =>
        Boolean(pages?.some((page) => page.some((m) => m.message_id === messageId)));
      if (isLoaded(threadQuery.data?.pages)) {
        setJumpContext(null);
        setFocusMessageId(messageId);
        setJumpTarget(messageId);
        return;
      }
      const baselineIds = (threadQuery.data?.pages?.[0] ?? []).map(
        (message) => message.message_id
      );
      try {
        const context = await messagesApi.getHistoryContext(
          token,
          selectedChat,
          messageId,
          PAGE_SIZE
        );
        if (context.messages.length > 0) {
          const ascending = [...context.messages].sort((a, b) => {
            if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? -1 : 1;
            return a.id < b.id ? -1 : 1;
          });
          setJumpContext({
            chat: selectedChat,
            targetId: context.targetMessageId,
            messages: context.messages,
            hasOlder: context.hasOlder,
            hasNewer: context.hasNewer,
            oldestId: ascending[0]?.message_id ?? messageId,
            newestId: ascending[ascending.length - 1]?.message_id ?? messageId,
            baselineIds,
          });
          setFocusMessageId(messageId);
          setJumpTarget(messageId);
          return;
        }
      } catch {
        // Fall through to the toast below.
      }
      toast.info(t('messages.searchTooOld'));
    },
    [
      threadQuery,
      token,
      selectedChat,
      t,
      setJumpContext,
      setFocusMessageId,
      setJumpTarget,
    ]
  );

  const loadJumpContext = useCallback(
    async (direction: 'older' | 'newer') => {
      const context = jumpContext;
      if (!context || context.chat !== selectedChat || jumpContextLoading) return;
      setJumpContextLoading(direction);
      try {
        const page = await messagesApi.getHistoryContext(
          token,
          context.chat,
          direction === 'older' ? context.oldestId : context.newestId,
          PAGE_SIZE,
          direction
        );
        setJumpContext((previous) => {
          if (!previous || previous.chat !== context.chat) return previous;
          const byId = new Map(
            previous.messages.map((message) => [message.message_id, message])
          );
          for (const message of page.messages) byId.set(message.message_id, message);
          const ascending = [...page.messages].sort((a, b) => {
            if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? -1 : 1;
            return a.id < b.id ? -1 : 1;
          });
          return {
            ...previous,
            messages: [...byId.values()],
            hasOlder:
              direction === 'older' ? page.hasOlder : previous.hasOlder,
            hasNewer:
              direction === 'newer' ? page.hasNewer : previous.hasNewer,
            oldestId:
              direction === 'older' && ascending.length > 0
                ? ascending[0].message_id
                : previous.oldestId,
            newestId:
              direction === 'newer' && ascending.length > 0
                ? ascending[ascending.length - 1].message_id
                : previous.newestId,
          };
        });
      } catch {
        toast.error(t('messages.contextLoadError'));
      } finally {
        setJumpContextLoading('');
      }
    },
    [
      jumpContext,
      jumpContextLoading,
      selectedChat,
      token,
      t,
      setJumpContext,
      setJumpContextLoading,
    ]
  );

  useEffect(() => {
    if (!jumpTarget) return;
    const bubble = threadRef.current?.querySelector(
      `[data-message-id="${CSS.escape(jumpTarget)}"]`
    );
    if (!bubble) return; // Rendered by the next update of the thread.
    bubble.scrollIntoView({ block: 'center' });
    const timer = window.setTimeout(() => setJumpTarget(''), JUMP_HIGHLIGHT_MS);
    return () => window.clearTimeout(timer);
  }, [jumpTarget, visibleOrdered.length]);

  // Deep links (palette search, notifications): ?chat= opens the
  // conversation, ?jump= then scrolls to the hit once it is selected.
  useEffect(() => {
    if (!chatParam || !instanceId) return;
    const key = `${instanceId}|${chatParam}`;
    if (appliedChatRef.current === key) return;
    appliedChatRef.current = key;
    openChat(chatParam);
  }, [chatParam, instanceId, openChat]);

  useEffect(() => {
    if (!jumpParam || !chatParam || selectedChat !== chatParam) return;
    if (appliedJumpRef.current === jumpParam) return;
    appliedJumpRef.current = jumpParam;
    void jumpToMessage(jumpParam);
  }, [jumpParam, chatParam, selectedChat, jumpToMessage]);

  const loadOlder = async () => {
    if (!threadQuery.hasNextPage || threadQuery.isFetchingNextPage) return;
    const el = threadRef.current;
    if (el) {
      pendingPrependRef.current = {
        height: el.scrollHeight,
        top: el.scrollTop,
        minLength: virtualActive ? ordered.length + 1 : visibleOrdered.length + 1,
      };
    }
    setFocusMessageId('');
    setRenderedCount((n) => n + PAGE_SIZE);
    await threadQuery.fetchNextPage();
  };

  useEffect(() => {
    if (!virtualActive || activeJumpContext || !hasMore || olderLoading) return;
    if (virtualScrollTop >= 120) return;
    const timer = window.setTimeout(() => {
      void loadOlder();
    }, 0);
    return () => window.clearTimeout(timer);
    // The virtual list scroll position drives automatic pagination.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [virtualActive, virtualScrollTop, activeJumpContext, hasMore, olderLoading]);

  const sendMutation = useMutation<unknown, unknown, SendVars, SendContext>({
    mutationFn: (vars) => {
      if (vars.file) {
        return messagesApi.sendMedia(
          vars.token,
          {
            number: vars.chat,
            type: fileKind(vars.file),
            caption: vars.text || undefined,
            filename: vars.file.name,
            file: vars.file,
            quoted: vars.quoted,
          },
          (percent) => setUploadProgress(percent)
        );
      }
      return messagesApi.sendText(vars.token, {
        number: vars.chat,
        text: vars.text,
        quoted: vars.quoted,
      });
    },
    onMutate: async (vars) => {
      const threadKey = messageKeys.thread(vars.instanceId, vars.chat);
      const chatsKey = messageKeys.chats(vars.instanceId);
      await queryClient.cancelQueries({ queryKey: threadKey });

      const previousThread = queryClient.getQueryData<ThreadData>(threadKey);
      const previousChats = queryClient.getQueryData<ChatSummary[]>(chatsKey);
      const tempId = `local-${Date.now()}-${Math.random()
        .toString(36)
        .slice(2)}`;
      const timestamp = nowDbTimestamp();
      const type = vars.file ? fileKind(vars.file) : 'text';
      const temp: HistoryMessage = {
        id: tempId,
        message_id: tempId,
        instance_id: vars.instanceId,
        timestamp,
        status: 'Sent',
        source: jidUser(vars.chat),
        chat_jid: vars.chat,
        sender_jid: '',
        message_type: type,
        text_content: vars.text,
        media_url: '',
        media_mimetype: vars.file?.type ?? '',
        quoted_message_id: vars.quoted?.messageId ?? '',
        is_from_me: true,
      };

      if (previousThread) {
        queryClient.setQueryData<ThreadData>(threadKey, (old) =>
          addOptimisticMessage(old, temp)
        );
      }
      queryClient.setQueryData<ChatSummary[]>(chatsKey, (old) =>
        upsertChatSummary(old, vars.chat, {
          last_message_id: tempId,
          last_timestamp: timestamp,
          last_message_type: type,
          last_text_content: vars.text,
          last_status: 'Sent',
          last_from_me: true,
          message_count: (old?.find((c) => c.chat_jid === vars.chat)
            ?.message_count ?? 0) + 1,
        })
      );

      return { previousThread, previousChats, tempId };
    },
    onError: (error, vars, context) => {
      if (context?.previousThread) {
        queryClient.setQueryData(
          messageKeys.thread(vars.instanceId, vars.chat),
          context.previousThread
        );
      }
      if (context?.previousChats) {
        queryClient.setQueryData(
          messageKeys.chats(vars.instanceId),
          context.previousChats
        );
      }
      if (isQueueableSendError(error)) {
        const queued = enqueueQueuedSend({
          instanceId: vars.instanceId,
          chat: vars.chat,
          kind: vars.file ? 'media' : 'text',
          text: vars.text,
          quoted: vars.quoted,
          fileName: vars.file?.name,
          fileType: vars.file?.type,
          fileSize: vars.file?.size,
        });
        if (vars.file) void saveQueuedBlob(queued.id, vars.file);
        toast.info(t('messages.sendQueued'));
        return;
      }
      const message =
        (error as { message?: string })?.message || t('messages.errorSend');
      toast.error(message);
    },
    onSuccess: async (_data, vars, context) => {
      // Refetch first so the server message is present before the optimistic
      // row is removed (avoids a brief empty gap).
      await refreshNewestPage(vars.instanceId, vars.chat, vars.token);
      if (context?.tempId) {
        queryClient.setQueryData<ThreadData>(
          messageKeys.thread(vars.instanceId, vars.chat),
          (old) => removeMessage(old, context.tempId!)
        );
      }
      void queryClient.invalidateQueries({
        queryKey: messageKeys.chats(vars.instanceId),
      });
    },
    onSettled: () => {
      setUploadProgress(null);
      setSending(false);
    },
  });

  const selectedChatRef = useRef(selectedChat);
  useEffect(() => {
    selectedChatRef.current = selectedChat;
  }, [selectedChat]);

  const buildQuoted = (target: HistoryMessage): messagesApi.QuotedPayload => ({
    messageId: target.message_id,
    participant:
      !target.is_from_me && target.chat_jid.endsWith('@g.us') ? target.sender_jid : undefined,
    message: target.text_content || undefined,
  });

  const startReply = (target: HistoryMessage) => {
    setReplyTo(target);
    setEditingId(null);
    draftInputRef.current?.focus();
  };

  const startEdit = (target: HistoryMessage) => {
    setEditingId(target.message_id);
    setReplyTo(null);
    setAttachment(null);
    setDraft(target.text_content);
    draftInputRef.current?.focus();
  };

  // Localized toasts for the stable WhatsApp-rule error codes the API
  // returns on edit/delete; anything else falls back to the server text.
  const actionErrorText = (error: unknown): string => {
    switch ((error as { code?: string })?.code) {
      case 'WHATSAPP_DELETE_TIME_EXPIRED':
        return t('messages.deleteExpired');
      case 'WHATSAPP_DELETE_RESTRICTED':
        return t('messages.deleteRestricted');
      case 'WHATSAPP_EDIT_TIME_EXPIRED':
        return t('messages.editExpired');
      case 'WHATSAPP_EDIT_RESTRICTED':
        return t('messages.editRestricted');
      default:
        return (error as { message?: string })?.message || t('messages.errorSend');
    }
  };

  const confirmDelete = async () => {
    const target = deleteTarget;
    setDeleteTarget(null);
    if (!target || !token) return;
    try {
      await messagesApi.deleteMessage(token, {
        chat: target.chat_jid,
        messageId: target.message_id,
      });
      await refreshNewestPage(instanceId, selectedChat, token);
    } catch (error) {
      toast.error(actionErrorText(error));
    }
  };

  const send = async () => {
    const text = draft.trim();
    if (!token || !selectedChat || sending) return;

    // Editing reuses the composer: no attachment, no quote, straight to
    // the edit endpoint, then the thread refetches the edited row.
    if (editingId) {
      if (!text) return;
      setSending(true);
      try {
        await messagesApi.editMessage(token, {
          chat: selectedChat,
          message: text,
          messageId: editingId,
        });
        setEditingId(null);
        setDraft('');
        await refreshNewestPage(instanceId, selectedChat, token);
      } catch (error) {
        toast.error(actionErrorText(error));
      } finally {
        setSending(false);
      }
      return;
    }

    if (!text && !attachFile) return;

    // Refused here because the server cuts the upload off, which reaches the browser
    // as a connection error instead of the reason.
    if (attachFile && flags.maxUploadBytes && attachFile.size > flags.maxUploadBytes) {
      toast.error(t('messages.fileTooLarge', { limit: humanSize(flags.maxUploadBytes) }));
      return;
    }

    const file = attachFile;
    const chatAtSend = selectedChat;
    const quotedAtSend = replyTo ? buildQuoted(replyTo) : undefined;
    setSending(true);
    setUploadProgress(file ? 0 : null);
    atBottomRef.current = true;
    setAtBottom(true);
    setUnreadMark(null);
    try {
      await sendMutation.mutateAsync({
        instanceId,
        token,
        chat: selectedChat,
        text,
        file,
        quoted: quotedAtSend,
      });
      if (selectedChatRef.current === chatAtSend) {
        setDraft((current) => (current === text ? '' : current));
        setAttachment(null);
        setReplyTo(null);
      }
    } catch (error) {
      // A queued send already left the optimistic bubble; clear the composer so
      // the user does not accidentally send the same text/file twice.
      if (isQueueableSendError(error) && selectedChatRef.current === chatAtSend) {
        setDraft((current) => (current === text ? '' : current));
        setAttachment(null);
        setReplyTo(null);
      }
    }
  };

  const postStatus = async () => {
    const text = draft.trim();
    if (!token || !selectedChat || sendingStatus) return;
    if (!text && !statusFile) return;
    if (statusFile) {
      if (!statusFile.type.startsWith('image/') && !statusFile.type.startsWith('video/')) {
        setStatusError(t('messages.statusMediaUnsupported'));
        toast.error(t('messages.statusMediaUnsupported'));
        return;
      }
    }
    setSendingStatus(true);
    setStatusError(null);
    setUploadProgress(statusFile ? 0 : null);
    const statusAtSend = selectedChat;
    const fileAtSend = statusFile;
    try {
      if (fileAtSend) {
        await messagesApi.sendStatusMedia(
          token,
          {
            file: fileAtSend,
            type: fileAtSend.type.startsWith('video/') ? 'video' : 'image',
            caption: text || undefined,
          },
          (percent) => setUploadProgress(percent)
        );
        setStatusFile(null);
      } else {
        await messagesApi.sendStatusText(token, text);
      }
      setDraft('');
      setStatusError(null);
      toast.success(t('messages.statusPosted'));
      void queryClient.invalidateQueries({ queryKey: messageKeys.chats(instanceId) });
      void queryClient.invalidateQueries({
        queryKey: messageKeys.thread(instanceId, statusAtSend),
      });
    } catch (error) {
      if (isQueueableSendError(error)) {
        const queued = enqueueQueuedSend({
          instanceId,
          chat: statusAtSend,
          kind: fileAtSend ? 'media' : 'text',
          text,
          fileName: fileAtSend?.name,
          fileType: fileAtSend?.type,
          fileSize: fileAtSend?.size,
          statusPost: true,
        });
        if (fileAtSend) void saveQueuedBlob(queued.id, fileAtSend);
        setStatusFile(null);
        setDraft('');
        setStatusError(null);
        toast.info(t('messages.statusQueued'));
      } else {
        const message =
          (error as { message?: string })?.message || t('messages.statusError');
        setStatusError(message);
        toast.error(message);
      }
    } finally {
      setSendingStatus(false);
      setUploadProgress(null);
    }
  };

  const startVoiceNote = async () => {
    try {
      await voice.start();
    } catch {
      toast.error(t('messages.voiceError'));
    }
  };

  const sendVoiceNote = async () => {
    previewAudioRef.current?.pause();
    const recording = await voice.stop();
    if (!recording || !token || !selectedChat || sending) return;
    const ext = recording.mimeType.includes('ogg')
      ? 'ogg'
      : recording.mimeType.includes('mp4')
        ? 'm4a'
        : 'webm';
    const file = new File([recording.blob], `voice-note.${ext}`, {
      type: recording.mimeType || 'audio/webm',
    });
    if (flags.maxUploadBytes && file.size > flags.maxUploadBytes) {
      toast.error(t('messages.fileTooLarge', { limit: humanSize(flags.maxUploadBytes) }));
      return;
    }
    atBottomRef.current = true;
    setAtBottom(true);
    setUnreadMark(null);
    try {
      await sendMutation.mutateAsync({
        instanceId,
        token,
        chat: selectedChat,
        text: '',
        file,
        quoted: replyTo ? buildQuoted(replyTo) : undefined,
      });
      setReplyTo(null);
    } catch (error) {
      if (isQueueableSendError(error)) setReplyTo(null);
    }
  };

  const handleReact = async (message: HistoryMessage, reaction: string) => {
    if (!token || !selectedChat) return;

    // Optimistic: show (or clear) my chip immediately; the persisted server
    // row replaces the temp one after refresh, and a failure rolls back.
    const threadKey = messageKeys.thread(instanceId, selectedChat);
    await queryClient.cancelQueries({ queryKey: threadKey });
    const previous = queryClient.getQueryData<ThreadData>(threadKey);
    const temp = optimisticReactionMessage(message, reaction);
    const tempId = temp.message_id;
    if (previous) {
      queryClient.setQueryData<ThreadData>(threadKey, (old) => addOptimisticMessage(old, temp));
    }

    try {
      await messagesApi.reactToMessage(token, {
        // Cloud rows can key the chat by BSUID ("bsuid:US.…"); the react
        // endpoint wants the bare recipient there.
        number: message.chat_jid.startsWith('bsuid:')
          ? message.chat_jid.slice('bsuid:'.length)
          : message.chat_jid,
        id: message.message_id,
        reaction,
        fromMe: message.is_from_me,
        participant:
          !message.is_from_me && message.chat_jid.endsWith('@g.us')
            ? message.sender_jid
            : undefined,
      });
      await refreshNewestPage(instanceId, selectedChat, token);
      queryClient.setQueryData<ThreadData>(threadKey, (old) => removeMessage(old, tempId));
    } catch (error) {
      if (previous) queryClient.setQueryData(threadKey, previous);
      toast.error(
        (error as { message?: string })?.message || t('messages.errorSend')
      );
    }
  };

  // Stable dispatchers for memoized bubbles. The ref always carries the latest
  // closures, so callbacks never go stale and never change identity per render.
  const liveBubbleActions = useRef({ handleReact, startReply, startEdit });
  useEffect(() => {
    liveBubbleActions.current = { handleReact, startReply, startEdit };
  });
  const handleBubbleReact = useCallback((message: HistoryMessage, emoji: string) => {
    void liveBubbleActions.current.handleReact(message, emoji);
  }, []);
  const handleBubbleReply = useCallback((message: HistoryMessage) => {
    liveBubbleActions.current.startReply(message);
  }, []);
  const handleBubbleEdit = useCallback((message: HistoryMessage) => {
    liveBubbleActions.current.startEdit(message);
  }, []);
  const handleBubbleDelete = useCallback(
    (message: HistoryMessage) => {
      setDeleteTarget(message);
    },
    [setDeleteTarget]
  );

  const manualRefresh = async () => {
    if (refreshing) return;
    setRefreshing(true);
    const startedAt = Date.now();
    try {
      await Promise.all([
        chatsQuery.refetch(),
        selectedChat ? threadQuery.refetch() : Promise.resolve(),
      ]);
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < 600) {
        await new Promise((resolve) => setTimeout(resolve, 600 - elapsed));
      }
      setRefreshing(false);
    }
  };

  // Ask WhatsApp for historical messages, then reload as they get stored.
  // Uses the newest known message of the selected chat as the cursor.
  const recoverHistory = async () => {
    if (!token || syncing) return;
    if (!selectedChat) {
      toast.error(t('messages.errorNoChatToRecover'));
      return;
    }
    setSyncing(true);
    try {
      const isGroup = selectedChat.endsWith('@g.us');
      const newest = messages[0];
      let messageInfo = {
        Chat: selectedChat,
        IsFromMe: newest?.is_from_me ?? false,
        IsGroup: isGroup,
        ID: newest?.message_id ?? '',
        Timestamp: newest?.timestamp
          ? newest.timestamp.replace(' ', 'T') + 'Z'
          : new Date().toISOString(),
      };
      if (!newest) {
        const page = await messagesApi.getHistory(token, selectedChat, 1);
        if (page[0]) {
          messageInfo = {
            Chat: selectedChat,
            IsFromMe: page[0].is_from_me,
            IsGroup: isGroup,
            ID: page[0].message_id,
            Timestamp: page[0].timestamp.replace(' ', 'T') + 'Z',
          };
        }
      }
      await messagesApi.requestHistorySync(token, messageInfo, PAGE_SIZE);
      toast.success(t('messages.syncRequested'));
      // The phone answers on its own time, with no reply to wait on.
      for (const delay of RECOVER_RELOAD_DELAYS_MS) {
        window.setTimeout(() => {
          void threadQuery.refetch();
          void chatsQuery.refetch();
        }, delay);
      }
    } catch {
      toast.error(t('messages.errorSync'));
    } finally {
      setSyncing(false);
    }
  };

  const recoverMedia = useCallback(
    async (message: HistoryMessage) => {
      if (!token || !instanceId) return;
      try {
        let recovered = false;
        let mediaUrl = '';
        let mediaMimetype = '';
        for (const delay of MEDIA_RECOVERY_RETRY_DELAYS_MS) {
          if (delay) {
            await new Promise((resolve) => window.setTimeout(resolve, delay));
          }
          const result = await messagesApi.recoverMessageMedia(token, message.message_id);
          if (result.status === 'recovered') {
            recovered = true;
            mediaUrl = result.media_url ?? '';
            mediaMimetype = result.media_mimetype ?? '';
            break;
          }
        }
        if (recovered) {
          if (mediaUrl) {
            queryClient.setQueryData<ThreadData>(
              messageKeys.thread(instanceId, selectedChat || message.chat_jid),
              (old) =>
                patchThreadMessage(old, message.message_id, {
                  media_url: mediaUrl,
                  media_mimetype: mediaMimetype || message.media_mimetype,
                })
            );
          } else if (selectedChat) {
            await refreshNewestPage(instanceId, selectedChat, token);
          }
          await queryClient.invalidateQueries({
            queryKey: messageKeys.chats(instanceId),
          });
          toast.success(t('messages.mediaRecovered'));
        } else {
          toast.info(t('messages.mediaRecoveryPending'));
          refreshThreadAndChats(true);
          // Slow history syncs can finish after the foreground retries; the
          // server watcher still completes the download, so refresh the thread
          // once more in the background.
          for (const delay of [15000, 30000, 60000]) {
            const timer = window.setTimeout(() => {
              refreshThreadAndChats(true);
            }, delay);
            batchRefreshTimers.current.push(timer);
          }
        }
      } catch (error) {
        if ((error as { code?: string })?.code === 'media_reference_unavailable') {
          toast.info(t('messages.mediaRecoveryUnavailable'));
        } else {
          toast.error(t('messages.mediaRecoveryError'));
        }
      }
    },
    [
      token,
      instanceId,
      selectedChat,
      refreshNewestPage,
      refreshThreadAndChats,
      queryClient,
      t,
    ]
  );

  const recoverMissingMedia = useCallback(async () => {
    if (!token || !instanceId || !selectedChat || recoveringMissing) return;
    setRecoveringMissing(true);
    try {
      const result = await messagesApi.recoverChatMedia(
        token,
        selectedChat,
        PAGE_SIZE
      );
      if (result.total === 0 && (result.unavailable ?? 0) === 0) {
        toast.info(t('messages.mediaBatchNone'));
      } else if (result.pending > 0) {
        const now = new Date().toISOString();
        if (result.job_id) {
          setRecoveryJob({
            job_id: result.job_id,
            chat_jid: selectedChat,
            status: 'pending',
            total: result.total,
            recovered: result.recovered,
            pending: result.pending,
            unavailable: result.unavailable ?? 0,
            errors: 0,
            started_at: now,
            updated_at: now,
          });
        } else {
          toast.info(t('messages.mediaBatchRequested'));
        }
      } else if ((result.unavailable ?? 0) > 0) {
        toast.info(
          t('messages.mediaBatchSummary', {
            recovered: result.recovered,
            pending: result.pending,
            unavailable: result.unavailable ?? 0,
          })
        );
      } else {
        toast.success(t('messages.mediaRecovered'));
      }
      if (result.recovered > 0 || result.pending === 0) {
        void queryClient.refetchQueries({
          queryKey: messageKeys.thread(instanceId, selectedChat),
        });
        void queryClient.invalidateQueries({
          queryKey: messageKeys.chats(instanceId),
        });
      }
    } catch {
      toast.error(t('messages.mediaRecoveryError'));
    } finally {
      setRecoveringMissing(false);
    }
  }, [token, instanceId, selectedChat, recoveringMissing, queryClient, t]);

  const recoveryJobId = recoveryJob?.job_id ?? '';
  const recoveryJobPending = recoveryJob?.status === 'pending';
  useEffect(() => {
    if (!token || !recoveryJobId || !recoveryJobPending) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const jobs = await messagesApi.listMediaRecoveryJobs(token);
        const next = jobs.find((job) => job.job_id === recoveryJobId);
        if (cancelled || !next) return;
        setRecoveryJob(next);
        if (next.status !== 'pending') {
          if (next.recovered > 0 || next.unavailable > 0 || next.errors > 0) {
            toast.info(
              t('messages.mediaBatchSummary', {
                recovered: next.recovered,
                pending: next.pending,
                unavailable: next.unavailable,
              })
            );
          }
          void queryClient.invalidateQueries({
            queryKey: messageKeys.thread(instanceId, next.chat_jid),
          });
          void queryClient.invalidateQueries({
            queryKey: messageKeys.chats(instanceId),
          });
          window.setTimeout(() => {
            setRecoveryJob((current) =>
              current?.job_id === recoveryJobId ? null : current
            );
          }, 3500);
        }
      } catch {
        // Polling retries on the next tick.
      }
    };
    void poll();
    const timer = window.setInterval(() => void poll(), 1000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [token, recoveryJobId, recoveryJobPending, instanceId, queryClient, t]);

  // Chats matching the text filter, then the active tab.
  const filteredChats = useMemo(() => {
    const q = chatQuery.trim().toLowerCase();
    if (!q) return chats;
    return chats.filter(
      (c) =>
        c.chat_jid.toLowerCase().includes(q) ||
        (c.name ?? '').toLowerCase().includes(q)
    );
  }, [chats, chatQuery]);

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

  // The tab actually shown: if the active category has no rows (e.g. a filter
  // excluded them all), fall back to "all" without a state write, so the list is
  // never mysteriously empty.
  const activeTab: TabId = tabs.some((tabDef) => tabDef.id === tab)
    ? tab
    : 'all';

  const visibleChats = useMemo(() => {
    if (activeTab === 'all') return filteredChats;
    return filteredChats.filter((c) => chatKind(c.chat_jid) === activeTab);
  }, [filteredChats, activeTab]);

  const wsBadge = (
    <span
      className={`hidden items-center gap-1 text-xs sm:inline-flex ${
        wsStatus === 'open'
          ? 'text-green-600'
          : wsStatus === 'connecting'
            ? 'text-amber-600'
            : 'text-red-600'
      }`}
      title={
        wsStatus === 'open'
          ? t('messages.wsConnectedTitle')
          : wsStatus === 'connecting'
            ? t('messages.wsConnectingTitle')
            : t('messages.wsOfflineTitle')
      }
    >
      {wsStatus === 'open' ? (
        <Wifi className="h-3.5 w-3.5" />
      ) : (
        <WifiOff className="h-3.5 w-3.5" />
      )}
      {wsStatus === 'open'
        ? t('messages.wsConnected')
        : wsStatus === 'connecting'
          ? t('messages.wsConnecting')
          : t('messages.wsOffline')}
    </span>
  );

  const openMedia = useCallback(
    (message: HistoryMessage) => {
      const index = mediaMessages.findIndex(
        (m) => m.message_id === message.message_id
      );
      // Gallery hits may be older than the loaded pages: show the item alone
      // rather than pointing the viewer at the wrong message.
      setViewer(
        index >= 0
          ? { items: mediaMessages, index }
          : { items: [message], index: 0 }
      );
    },
    [mediaMessages, setViewer]
  );

  const acceptStatusMedia = (file: File | null | undefined) => {
    if (!file) return;
    if (!file.type.startsWith('image/') && !file.type.startsWith('video/')) {
      toast.error(t('messages.statusMediaUnsupported'));
      return;
    }
    setStatusFile(file);
    setStatusError(null);
  };

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    const file = e.dataTransfer.files?.[0];
    if (!file) return;
    if (activeKind === 'status') acceptStatusMedia(file);
    else setAttachment(file);
  };

  const handlePaste = (e: ClipboardEvent) => {
    const file = e.clipboardData.files?.[0];
    if (!file) return;
    e.preventDefault();
    if (activeKind === 'status') acceptStatusMedia(file);
    else setAttachment(file);
  };

  if (instancesLoading && instances.length === 0) {
    return (
      <div className="flex h-full items-center justify-center p-8 text-sm text-muted-foreground">
        {t('messages.loadingInstances')}
      </div>
    );
  }

  const requestedOffline = Boolean(requested && !requested.connected);
  if (connected.length === 0 || requestedOffline) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <MessageSquare className="h-10 w-10 text-muted-foreground" />
        <p className="max-w-sm text-sm text-muted-foreground">
          {requestedOffline
            ? t('messages.instanceOffline', { name: requested?.instanceName ?? '' })
            : t('messages.noConnectedInstance')}
        </p>
        <Button asChild>
          <Link to="/manager/instances">{t('messages.connectInstance')}</Link>
        </Button>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-border p-3 sm:gap-3 sm:p-4">
        <h1 className="hidden text-xl font-semibold sm:block">
          {t('messages.title')}
        </h1>
        <select
          value={instanceId}
          onChange={(e) =>
            setSearchParams({ instance: e.target.value }, { replace: true })
          }
          aria-label={t('messages.title')}
          className="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-3 text-sm sm:max-w-xs sm:flex-none"
        >
          {connected.map((i) => (
            <option key={i.id} value={i.id}>
              {i.instanceName}
              {i.owner ? ` (${i.owner})` : ''}
            </option>
          ))}
        </select>
        {instanceId && (
          <Button
            variant="outline"
            size="sm"
            asChild
            title={t('messages.instanceSettings')}
          >
            <Link
              to={`/manager/instances/${instanceId}/settings`}
              aria-label={t('messages.instanceSettings')}
            >
              <Settings />
              <span className="hidden lg:inline">
                {t('messages.instanceSettings')}
              </span>
            </Link>
          </Button>
        )}
        <Button
          variant="outline"
          size="sm"
          onClick={() => setNewChatOpen(true)}
          title={t('messages.newConversation')}
        >
          <MessageSquarePlus />
          <span className="hidden sm:inline">
            {t('messages.newConversation')}
          </span>
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void manualRefresh()}
          disabled={refreshing}
          title={t('messages.refresh')}
        >
          <RefreshCw className={refreshing ? 'animate-spin' : ''} />
          <span className="hidden sm:inline">{t('messages.refresh')}</span>
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setTestModalOpen(true)}
          title={t('messages.testMessagesTitle')}
        >
          <FlaskConical />
          <span className="hidden lg:inline">{t('messages.testMessages')}</span>
        </Button>
        {wsEnabled ? (
          wsBadge
        ) : (
          <span
            className="hidden items-center gap-1 text-xs text-amber-600 sm:inline-flex"
            title={t('messages.wsDisabledTitle')}
          >
            <WifiOff className="h-3.5 w-3.5" /> {t('messages.wsDisabled')}
          </span>
        )}
      </div>

      {flags.loaded && !flags.mediaLocal && (
        <FeatureNotice
          summary={t('messages.mediaLocalDisabled')}
          howLabel={t('messages.showHow')}
          how={t('messages.mediaLocalDisabledHow')}
        />
      )}
      {flags.loaded && !flags.historyEnabled && (
        <FeatureNotice
          summary={t('messages.historyDisabled')}
          howLabel={t('messages.showHow')}
          how={t('messages.historyDisabledHow')}
        />
      )}

      <div
        ref={panesRef}
        style={{ '--list-w': `${listPane.width}px` } as CSSProperties}
        className={cn(
          'relative grid min-h-0 flex-1 lg:grid-cols-[min(var(--list-w),calc(100%_-_360px))_minmax(0,1fr)]',
          listPane.dragging && 'cursor-col-resize select-none'
        )}
      >
        {/* Drag to resize the list, like WhatsApp Desktop. */}
        <div
          role="separator"
          tabIndex={0}
          aria-orientation="vertical"
          aria-label={t('messages.resizeList')}
          aria-valuemin={PANE_MIN}
          aria-valuemax={PANE_MAX}
          aria-valuenow={listPane.width}
          {...listPane.handleProps}
          className={cn(
            'absolute inset-y-0 z-20 hidden w-2 -translate-x-1/2 cursor-col-resize touch-none transition-colors hover:bg-primary/30 focus-visible:bg-primary/30 focus-visible:outline-none lg:left-[min(var(--list-w),calc(100%_-_360px))] lg:block',
            listPane.dragging && 'bg-primary/30'
          )}
        />

        {/* Conversation list */}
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

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            {chatsLoading && chats.length === 0 ? (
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
              visibleChats.map((c) => {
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
                return (
                  <button
                    key={c.chat_jid}
                    onClick={() => openChat(c.chat_jid)}
                    className={`flex w-full items-center gap-3 border-b border-border px-3 py-2 text-left hover:bg-accent ${
                      selectedChat === c.chat_jid ? 'bg-accent' : ''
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
                            className="flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-semibold text-primary-foreground"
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
              })
            )}
          </div>
        </aside>

        {/* Thread */}
        <section
          className={cn(
            'relative min-h-0 flex-col',
            mobileThread ? 'flex' : 'hidden lg:flex',
            contactTarget && selectedChat && 'sm:pr-80'
          )}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={(e) => {
            const next = e.relatedTarget as Node | null;
            if (!next || !e.currentTarget.contains(next)) setDragging(false);
          }}
          onDrop={handleDrop}
        >
          {selectedChat && (
            <ContactInfoPanel
              contact={contactTarget}
              token={token}
              onClose={() => setContactTarget(null)}
              onOpenChat={(chatJid, name) => openChat(chatJid, name)}
            />
          )}
          {!selectedChat ? (
            <div className="flex flex-1 items-center justify-center p-8 text-sm text-muted-foreground">
              {t('messages.selectChat')}
            </div>
          ) : (
            <>
              <div className="flex shrink-0 items-center gap-3 border-b border-border bg-background p-3">
                <Button
                  variant="ghost"
                  size="icon"
                  className="lg:hidden"
                  onClick={() => setMobileThread(false)}
                >
                  <ArrowLeft />
                </Button>
                <ChatAvatar
                  jid={selectedChat}
                  token={token}
                  label={activeHeading.title}
                  size={36}
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{activeHeading.title}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {[
                      activeHeading.detail,
                      activeChat
                        ? t('messages.messageCount', {
                            count: activeChat.message_count,
                          })
                        : '',
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                <Button
                  variant="outline"
                  size="icon"
                  onClick={() => setGalleryOpen(true)}
                  title={t('messages.mediaGallery')}
                  aria-label={t('messages.mediaGallery')}
                >
                  <Images />
                </Button>
                <Button
                  variant="outline"
                  size="icon"
                  onClick={() => setSearchOpen((open) => !open)}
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
                    onClick={() => void recoverMissingMedia()}
                    disabled={recoveringMissing}
                    title={t('messages.recoverMissingMedia')}
                    aria-label={t('messages.recoverMissingMedia')}
                    className="gap-1.5"
                  >
                    {recoveringMissing ? (
                      <Loader2 className="animate-spin" />
                    ) : (
                      <Download />
                    )}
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
                  onClick={() => void recoverHistory()}
                  disabled={syncing}
                  title={t('messages.recoverTitle')}
                  aria-label={t('messages.recoverTitle')}
                >
                  <History className={syncing ? 'animate-spin' : ''} />
                </Button>
              </div>

              {searchOpen && (
                <ThreadSearch
                  key={selectedChat}
                  token={token}
                  chat={selectedChat}
                  onOpen={(id) => void jumpToMessage(id)}
                  onClose={() => setSearchOpen(false)}
                />
              )}

              {/* The jump button lives in here, so whatever opens below the thread
                  (a media preview, the composer) can never end up under it. */}
              <div className="relative flex min-h-0 flex-1 flex-col">
              <div
                ref={threadRef}
                onScroll={handleScroll}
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
                          onClick={() => void loadJumpContext('older')}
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
                          onClick={() => void loadJumpContext('newer')}
                          disabled={Boolean(jumpContextLoading)}
                        >
                          {jumpContextLoading === 'newer' && (
                            <Loader2 className="mr-1 h-3.5 w-3.5 animate-spin" />
                          )}
                          {t('messages.loadNewer')}
                        </Button>
                      )}
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => {
                          setJumpContext(null);
                          setFocusMessageId('');
                          setJumpTarget('');
                          setRenderedCount(MESSAGE_RENDER_CHUNK);
                          pendingBottomRef.current = true;
                          atBottomRef.current = true;
                          setAtBottom(true);
                        }}
                      >
                        {t('messages.backToLatest')}
                      </Button>
                    </div>
                  </div>
                )}
                {!virtualActive && !activeJumpContext && hiddenLoadedCount > 0 && !focusMessageId && (
                  <div className="mb-3 flex justify-center">
                    <Button variant="outline" size="sm" onClick={showEarlierLoaded}>
                      {t('messages.showEarlierLoaded', { count: hiddenLoadedCount })}
                    </Button>
                  </div>
                )}
                {!virtualActive && !activeJumpContext && hasMore && messages.length > 0 && (
                  <div className="mb-3 flex justify-center">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => void loadOlder()}
                      disabled={olderLoading}
                    >
                      {olderLoading
                        ? t('common.loading')
                        : t('messages.loadOlder')}
                    </Button>
                  </div>
                )}
                {messagesLoading ? (
                  <div className="space-y-2">
                    {Array.from({ length: 8 }).map((_, i) => (
                      <Skeleton key={i} className="h-10 w-2/3" />
                    ))}
                  </div>
                ) : ordered.length === 0 ? (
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
                                mediaLocal={flags.mediaLocal}
                                senderName={
                                  namesForChat[jidUser(item.sender_jid)] ||
                                  (activeKind === 'contact' &&
                                  item.sender_jid === selectedChat
                                    ? activeChat?.name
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
                                  activeKind === 'status' ? undefined : handleBubbleReact
                                }
                                onReply={
                                  activeKind === 'status' ? undefined : handleBubbleReply
                                }
                                onEdit={
                                  activeKind !== 'status' &&
                                  item.is_from_me &&
                                  item.message_type === 'text'
                                    ? handleBubbleEdit
                                    : undefined
                                }
                                onDeleteRequest={
                                  activeKind !== 'status' && item.is_from_me
                                    ? handleBubbleDelete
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

              {!atBottom && ordered.length > 0 && (
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  onClick={scrollToBottom}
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

              {dragging && (
                <div className="pointer-events-none absolute inset-3 z-20 flex items-center justify-center rounded-xl border-2 border-dashed border-primary bg-background/80 text-sm font-medium text-primary">
                  {activeKind === 'status' ? t('messages.statusDropFile') : t('messages.dropFile')}
                </div>
              )}

              {recoveryJob && recoveryJob.status === 'pending' && (
                <div
                  data-testid="media-recovery-progress"
                  className="shrink-0 border-t border-border bg-primary/5 px-3 py-2 text-xs"
                >
                  <div className="flex items-center gap-2">
                    <Loader2 className="h-3.5 w-3.5 animate-spin text-primary" />
                    <span className="flex-1">
                      {t('messages.mediaBatchProgress', {
                        recovered: recoveryJob.recovered,
                        total: recoveryJob.total,
                        pending: recoveryJob.pending,
                        unavailable: recoveryJob.unavailable,
                      })}
                    </span>
                  </div>
                  <div className="mt-1 h-1 overflow-hidden rounded-full bg-muted">
                    <div
                      className="h-full bg-primary transition-all"
                      style={{
                        width: `${
                          recoveryJob.total > 0
                            ? Math.round(
                                ((recoveryJob.recovered + recoveryJob.unavailable) /
                                  recoveryJob.total) *
                                  100
                              )
                            : 0
                        }%`,
                      }}
                    />
                  </div>
                </div>
              )}

              {queuedSends.length > 0 && (
                <div
                  data-testid="send-queue"
                  className="shrink-0 border-t border-border bg-muted/30 px-3 py-2 text-xs"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <WifiOff className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="font-medium">
                      {queueForChat.length > 0
                        ? t('messages.sendQueueTitle', { count: queueForChat.length })
                        : t('messages.sendQueueOtherChats', { count: queuedSends.length })}
                    </span>
                    {queueProcessing && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                    {queueForChat.some((item) => item.status === 'failed') && (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => void retryAllQueued()}
                      >
                        {t('messages.retryAll')}
                      </Button>
                    )}
                  </div>
                  {queueForChat.length > 0 && (
                    <div className="mt-1.5 max-h-28 space-y-1 overflow-y-auto">
                      {queueForChat.map((item) => (
                        <div
                          key={item.id}
                          className="flex items-center gap-2 rounded border border-border/60 bg-background/60 px-2 py-1"
                        >
                          {item.status === 'sending' ? (
                            <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin" />
                          ) : item.kind === 'media' ? (
                            <Paperclip className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                          ) : (
                            <SendHorizontal className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                          )}
                          <div className="min-w-0 flex-1">
                            <p className="truncate">
                              {item.text || item.fileName || t('messages.mediaFallback')}
                            </p>
                            <p className="truncate text-[10px] text-muted-foreground">
                              {item.status === 'failed'
                                ? item.error || t('messages.sendQueueFailed')
                                : item.status === 'sending'
                                  ? t('messages.sendQueueSending')
                                  : t('messages.sendQueueWaiting')}
                            </p>
                          </div>
                          {item.status !== 'sending' && (
                            <button
                              type="button"
                              onClick={() => void retryQueuedSend(item.id)}
                              title={t('messages.retrySend')}
                              aria-label={t('messages.retrySend')}
                              className="rounded p-1 text-muted-foreground hover:text-foreground"
                            >
                              <RefreshCw className="h-3.5 w-3.5" />
                            </button>
                          )}
                          <button
                            type="button"
                            onClick={() => removeQueuedSend(item.id)}
                            title={t('messages.removeQueuedSend')}
                            aria-label={t('messages.removeQueuedSend')}
                            className="rounded p-1 text-muted-foreground hover:text-destructive"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {attachFile && (
                <div className="shrink-0 border-t border-border p-3">
                  <div className="flex items-center gap-3">
                    {attachPreview ? (
                      attachFile.type.startsWith('video/') ? (
                        <video
                          src={attachPreview}
                          className="h-14 w-14 rounded-md object-cover"
                          muted
                        />
                      ) : (
                        <img
                          src={attachPreview}
                          alt={attachFile.name}
                          className="h-14 w-14 rounded-md object-cover"
                        />
                      )
                    ) : (
                      <div className="flex h-14 w-14 items-center justify-center rounded-md bg-muted">
                        <Paperclip className="h-5 w-5 text-muted-foreground" />
                      </div>
                    )}
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-xs font-medium">
                        {attachFile.name}
                      </p>
                      <p className="text-[11px] text-muted-foreground">
                        {humanSize(attachFile.size)}
                      </p>
                      {uploadProgress !== null && (
                        <div className="mt-1 h-1 w-full overflow-hidden rounded-full bg-muted">
                          <div
                            className="h-full bg-primary transition-all"
                            style={{ width: `${uploadProgress}%` }}
                          />
                        </div>
                      )}
                    </div>
                    <button
                      onClick={() => setAttachment(null)}
                      title={t('messages.removeAttachment')}
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              )}

              {editingId && (
                <div className="flex shrink-0 items-center gap-2 border-t border-border bg-primary/5 px-3 py-1.5 text-xs">
                  <span className="font-medium">{t('messages.editing')}</span>
                  <span className="min-w-0 flex-1" />
                  <button
                    type="button"
                    onClick={() => {
                      setEditingId(null);
                      setDraft('');
                    }}
                    aria-label={t('common.close')}
                    title={t('common.close')}
                    className="rounded p-0.5 text-muted-foreground hover:text-foreground"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              )}
              {replyTo && !editingId && (
                <div className="flex shrink-0 items-center gap-2 border-t border-l-2 border-l-primary border-border bg-muted/50 px-3 py-1.5 text-xs">
                  <span className="shrink-0 font-medium">{t('messages.reply')}</span>
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">
                    {replyTo.text_content || `[${replyTo.message_type}]`}
                  </span>
                  <button
                    type="button"
                    onClick={() => setReplyTo(null)}
                    aria-label={t('common.close')}
                    title={t('common.close')}
                    className="rounded p-0.5 text-muted-foreground hover:text-foreground"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              )}

              {activeKind !== 'status' ? (
              <div className="flex shrink-0 items-end gap-2 border-t border-border bg-background p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
                {voice.status !== 'idle' ? (
                  <>
                    <Button
                      variant="ghost"
                      size="icon"
                      onClick={deleteVoiceNote}
                      title={t('messages.voiceDelete')}
                      aria-label={t('messages.voiceDelete')}
                    >
                      <Trash2 />
                    </Button>
                    {voice.status === 'recording' ? (
                      <span
                        className="h-2.5 w-2.5 shrink-0 animate-pulse rounded-full bg-red-500"
                        aria-hidden
                      />
                    ) : (
                      <Button
                        variant="outline"
                        size="icon"
                        onClick={togglePreview}
                        disabled={!previewUrl}
                        title={previewPlaying ? t('messages.voicePausePreview') : t('messages.voicePlayPreview')}
                        aria-label={previewPlaying ? t('messages.voicePausePreview') : t('messages.voicePlayPreview')}
                      >
                        {previewPlaying ? <Pause /> : <Play />}
                      </Button>
                    )}
                    <span className="shrink-0 font-mono text-sm tabular-nums" data-testid="voice-timer">
                      {`${Math.floor(voice.seconds / 60)}:${String(voice.seconds % 60).padStart(2, '0')}`}
                    </span>
                    {voice.status === 'recording' ? (
                      <>
                        <VoiceWaveform levels={voice.levels} label={t('messages.voiceRecording')} />
                        <Button
                          variant="outline"
                          size="icon"
                          onClick={() => voice.pause()}
                          title={t('messages.voicePause')}
                          aria-label={t('messages.voicePause')}
                        >
                          <Pause />
                        </Button>
                      </>
                    ) : (
                      <>
                        <VoiceWaveform
                          levels={voice.levels}
                          progress={previewProgress}
                          onSeek={seekPreview}
                          label={t('messages.voicePlayPreview')}
                        />
                        <Button
                          variant="outline"
                          size="icon"
                          onClick={resumeVoiceNote}
                          title={t('messages.voiceContinue')}
                          aria-label={t('messages.voiceContinue')}
                        >
                          <Mic />
                        </Button>
                      </>
                    )}
                    <Button
                      onClick={() => void sendVoiceNote()}
                      disabled={sending}
                      title={t('messages.voiceSend')}
                      aria-label={t('messages.voiceSend')}
                    >
                      {sending ? <Loader2 className="animate-spin" /> : <SendHorizontal />}
                    </Button>
                    {previewUrl && (
                      <audio
                        ref={previewAudioRef}
                        src={previewUrl}
                        preload="metadata"
                        className="hidden"
                        onPlay={() => setPreviewUi((prev) => ({ ...prev, playing: true }))}
                        onPause={() => setPreviewUi((prev) => ({ ...prev, playing: false }))}
                        onEnded={() =>
                          setPreviewUi((prev) => ({ ...prev, playing: false, progress: 0 }))
                        }
                        onTimeUpdate={(e) => {
                          const el = e.currentTarget;
                          if (Number.isFinite(el.duration) && el.duration > 0) {
                            const progress = el.currentTime / el.duration;
                            setPreviewUi((prev) =>
                              prev.progress === progress ? prev : { ...prev, progress }
                            );
                          }
                        }}
                      />
                    )}
                  </>
                ) : (
                  <>
                    <input
                      ref={fileInputRef}
                      type="file"
                      className="hidden"
                      onChange={(e) => setAttachment(e.target.files?.[0] ?? null)}
                    />
                    <div className="relative">
                      <Button
                        variant="outline"
                        size="icon"
                        onClick={() => setEmojiOpen((open) => !open)}
                        title={t('messages.emojiPicker')}
                        aria-label={t('messages.emojiPicker')}
                        aria-expanded={emojiOpen}
                      >
                        <Smile />
                      </Button>
                      {emojiOpen && (
                        <>
                          <button
                            type="button"
                            aria-label={t('messages.emojiPicker')}
                            className="fixed inset-0 z-20 cursor-default"
                            onClick={() => setEmojiOpen(false)}
                          />
                          <div className="absolute bottom-full left-0 z-30 mb-2">
                            <EmojiPicker
                              onPick={(emoji) => {
                                setDraft((current) => current + emoji);
                                draftInputRef.current?.focus();
                              }}
                            />
                          </div>
                        </>
                      )}
                    </div>
                    <Button
                      variant="outline"
                      size="icon"
                      onClick={() => fileInputRef.current?.click()}
                      title={t('messages.attachTitle')}
                    >
                      <Paperclip />
                    </Button>
                    <Input
                      ref={draftInputRef}
                      value={draft}
                      onChange={(e) => setDraft(e.target.value)}
                      onPaste={handlePaste}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' && !e.shiftKey) {
                          e.preventDefault();
                          if (!sending) void send();
                        }
                      }}
                      placeholder={t('messages.messagePlaceholder')}
                    />
                    {draft.trim() || attachFile ? (
                      <Button
                        onClick={() => void send()}
                        disabled={sending}
                      >
                        {sending ? (
                          <Loader2 className="animate-spin" />
                        ) : (
                          <SendHorizontal />
                        )}
                        <span className="hidden sm:inline">{t('messages.send')}</span>
                      </Button>
                    ) : (
                      <Button
                        variant="outline"
                        size="icon"
                        onClick={() => void startVoiceNote()}
                        disabled={!voice.supported || sending}
                        title={voice.supported ? t('messages.voiceRecord') : t('messages.voiceUnsupported')}
                        aria-label={t('messages.voiceRecord')}
                      >
                        <Mic />
                      </Button>
                    )}
                  </>
                )}
              </div>
              ) : (
                <div className="shrink-0 border-t border-border bg-background p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
                  <input
                    ref={statusFileInputRef}
                    type="file"
                    accept="image/*,video/mp4"
                    className="hidden"
                    onChange={(event) => {
                      const file = event.target.files?.[0] ?? null;
                      acceptStatusMedia(file);
                      event.target.value = '';
                    }}
                  />
                  {statusFile && (
                    <div className="mb-2 flex items-center gap-2 rounded-md border border-border bg-muted/40 px-2 py-1.5 text-xs">
                      {statusFile.type.startsWith('image/') ? (
                        <span aria-hidden>🖼️</span>
                      ) : (
                        <span aria-hidden>🎬</span>
                      )}
                      <span className="min-w-0 flex-1 truncate">{statusFile.name}</span>
                      <span className="text-muted-foreground">{humanSize(statusFile.size)}</span>
                      <button
                        type="button"
                        onClick={() => setStatusFile(null)}
                        aria-label={t('messages.removeAttachment')}
                        title={t('messages.removeAttachment')}
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  )}
                  {statusError && !sendingStatus && (
                    <div
                      data-testid="status-error"
                      className="mb-2 flex items-center gap-2 rounded-md border border-destructive/40 bg-destructive/5 px-2 py-1.5 text-xs text-destructive"
                    >
                      <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                      <span className="min-w-0 flex-1 truncate">{statusError}</span>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => void postStatus()}
                        disabled={sendingStatus}
                      >
                        {t('common.retry')}
                      </Button>
                    </div>
                  )}
                  {uploadProgress !== null && (
                    <div className="mb-2">
                      <div className="h-1 overflow-hidden rounded-full bg-muted">
                        <div
                          className="h-full bg-primary transition-all"
                          style={{ width: `${uploadProgress}%` }}
                        />
                      </div>
                      <p className="mt-0.5 text-right text-[10px] text-muted-foreground">
                        {uploadProgress}%
                      </p>
                    </div>
                  )}
                  <div className="flex items-end gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      size="icon"
                      onClick={() => statusFileInputRef.current?.click()}
                      title={t('messages.statusAddMedia')}
                      aria-label={t('messages.statusAddMedia')}
                      disabled={!token || sendingStatus}
                    >
                      <Paperclip />
                    </Button>
                    <Input
                      ref={draftInputRef}
                      value={draft}
                      onChange={(e) => setDraft(e.target.value)}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' && !e.shiftKey) {
                          e.preventDefault();
                          if (!sendingStatus) void postStatus();
                        }
                      }}
                      onPaste={handlePaste}
                      placeholder={t('messages.statusPlaceholder')}
                    />
                    <Button
                      type="button"
                      onClick={() => void postStatus()}
                      disabled={sendingStatus || (!draft.trim() && !statusFile)}
                    >
                      {sendingStatus ? (
                        <Loader2 className="animate-spin" />
                      ) : (
                        <SendHorizontal />
                      )}
                      <span className="hidden sm:inline">{t('messages.postStatus')}</span>
                    </Button>
                  </div>
                  <p className="mt-2 text-center text-[11px] text-muted-foreground">
                    {t('messages.statusComposerHint')}
                  </p>
                </div>
              )}
            </>
          )}
        </section>
      </div>

      <NewChatDialog
        open={newChatOpen}
        onOpenChange={setNewChatOpen}
        instanceId={instanceId}
        instanceToken={token}
        recentChats={chats}
        onSelect={openChat}
      />

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        title={t('messages.deleteForEveryone')}
        description={t('messages.deleteConfirmDesc')}
        confirmLabel={t('messages.deleteForEveryone')}
        cancelLabel={t('common.cancel')}
        destructive
        onConfirm={() => void confirmDelete()}
        onCancel={() => setDeleteTarget(null)}
      />

      <div aria-live="polite" className="sr-only">
        {announce}
      </div>

      <MediaGallery
        open={galleryOpen}
        onOpenChange={setGalleryOpen}
        token={token}
        chat={selectedChat}
        onOpen={openMedia}
        onRecover={recoverMedia}
      />

      <MediaViewer
        open={Boolean(viewer)}
        items={viewer?.items ?? []}
        initialIndex={viewer?.index ?? 0}
        token={token}
        onClose={() => setViewer(null)}
      />

      <TestMessageModal
        open={testModalOpen}
        onClose={() => setTestModalOpen(false)}
        instance={instance ?? null}
      />
    </div>
  );
}
