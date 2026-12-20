import { useEffect, useMemo, type RefObject } from 'react';

import type { HistoryMessage } from '@/types/messages';
import type { ThreadData } from '@/utils/chatThread';
import { aggregateReactions } from '@/utils/chatThread';
import { applyEdits } from '@/utils/messageEdits';
import { saveThreadCache } from '@/utils/threadCache';
import { showsInline } from '@/utils/fileInfo';
import { useVirtualRows } from '@/hooks/useVirtualRows';
import {
  MESSAGE_FOCUS_RADIUS,
  MESSAGE_RENDER_CHUNK,
  type JumpContext,
} from '@/constants/messages';

export interface MessageGroup {
  key: string;
  albumId: string;
  items: HistoryMessage[];
}

/** Group consecutive album items while preserving every other message as a single row. */
export function buildMessageGroups(rows: HistoryMessage[]): MessageGroup[] {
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

export interface ThreadViewOptions {
  instanceId: string;
  selectedChat: string;
  threadData: ThreadData | undefined;
  activeJumpContext: JumpContext | null;
  renderedCount: number;
  focusMessageId: string;
  jumpTarget: string;
  threadRef: RefObject<HTMLDivElement | null>;
}

/**
 * Derives the rendered thread from the query cache: merged/sorted messages,
 * reaction chips, album groups, the non-virtualized fallback window and the
 * dynamic-height virtual window.
 */
export function useThreadView({
  instanceId,
  selectedChat,
  threadData,
  activeJumpContext,
  renderedCount,
  focusMessageId,
  jumpTarget,
  threadRef,
}: ThreadViewOptions) {
  const messages = useMemo(() => {
    const byId = new Map<string, HistoryMessage>();
    if (activeJumpContext) {
      for (const message of activeJumpContext.messages) byId.set(message.message_id, message);
      // Stream live/unseen newest-page messages into the jump context without
      // pulling the whole gap between the hit and the newest stored page.
      const baseline = new Set(activeJumpContext.baselineIds);
      for (const message of threadData?.pages?.[0] ?? []) {
        if (!baseline.has(message.message_id)) byId.set(message.message_id, message);
      }
    } else {
      for (const page of threadData?.pages ?? []) {
        for (const message of page) byId.set(message.message_id, message);
      }
    }
    const sorted = Array.from(byId.values()).sort((a, b) => {
      if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? 1 : -1;
      return a.id < b.id ? 1 : -1;
    });
    return applyEdits(sorted);
  }, [threadData, activeJumpContext]);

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

  return {
    messages,
    reactionsByTarget,
    ordered,
    visibleOrdered,
    allGroups,
    allGroupKeys,
    focusGroupKey,
    virtual,
    virtualActive,
    renderedGroups,
    hiddenLoadedCount,
    missingMediaCount,
    messagesById,
    mediaMessages,
  };
}
