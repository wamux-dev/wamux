import { memo } from 'react';

import Bubble from '@/components/messages/Bubble';
import type { HistoryMessage, ReactionSummary } from '@/types/messages';

export interface ThreadBubbleProps {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  senderName?: string;
  showSender: boolean;
  quotedMessage?: HistoryMessage;
  quotedSenderName?: string;
  highlighted: boolean;
  isStatus: boolean;
  showStatusAuthor: boolean;
  reactions?: ReactionSummary[];
  myReaction?: string;
  onOpenMedia?: (message: HistoryMessage) => void;
  onRecoverMedia?: (message: HistoryMessage) => Promise<void>;
  onOpenContact?: (jid: string, fallbackName?: string) => void;
  onReact?: (message: HistoryMessage, emoji: string) => void;
  onReply?: (message: HistoryMessage) => void;
  onEdit?: (message: HistoryMessage) => void;
  onDeleteRequest?: (message: HistoryMessage) => void;
}

/**
 * Memoized boundary around one bubble. The page passes stable dispatcher
 * callbacks (which receive the message) so unrelated composer/search/dialog
 * state changes do not re-render every mounted bubble.
 */
const ThreadBubble = memo(function ThreadBubble({
  message,
  token,
  mediaLocal,
  senderName,
  showSender,
  quotedMessage,
  quotedSenderName,
  highlighted,
  isStatus,
  showStatusAuthor,
  reactions,
  myReaction,
  onOpenMedia,
  onRecoverMedia,
  onOpenContact,
  onReact,
  onReply,
  onEdit,
  onDeleteRequest,
}: ThreadBubbleProps) {
  return (
    <Bubble
      message={message}
      token={token}
      mediaLocal={mediaLocal}
      senderName={senderName}
      showSender={showSender}
      quotedMessage={quotedMessage}
      quotedSenderName={quotedSenderName}
      highlighted={highlighted}
      isStatus={isStatus}
      showStatusAuthor={showStatusAuthor}
      reactions={reactions}
      myReaction={myReaction}
      onOpenMedia={onOpenMedia}
      onRecoverMedia={onRecoverMedia}
      onOpenContact={onOpenContact}
      onReact={onReact ? (emoji) => onReact(message, emoji) : undefined}
      onReply={onReply ? () => onReply(message) : undefined}
      onEdit={onEdit ? () => onEdit(message) : undefined}
      onDeleteRequest={onDeleteRequest ? () => onDeleteRequest(message) : undefined}
    />
  );
});

export default ThreadBubble;
