export const PAGE_SIZE = 50;
// Windowing bounds the DOM on long loaded threads. Older loaded messages stay
// one click away, and a deep search jump renders a window around the hit plus
// the newest tail instead of mounting every loaded page.
export const MESSAGE_RENDER_CHUNK = 120;
export const MESSAGE_FOCUS_RADIUS = 30;

export interface FeatureFlags {
  historyEnabled: boolean;
  mediaLocal: boolean;
  webhookFiles: boolean;
  maxUploadBytes?: number;
  loaded: boolean;
}

export interface JumpContext {
  chat: string;
  targetId: string;
  messages: import('@/types/messages').HistoryMessage[];
  hasOlder: boolean;
  hasNewer: boolean;
  oldestId: string;
  newestId: string;
  baselineIds: string[];
}

export const messageKeys = {
  chats: (instanceId: string) => ['message-chats', instanceId] as const,
  thread: (instanceId: string, chat: string) =>
    ['message-thread', instanceId, chat] as const,
  senders: (instanceId: string, chat: string) =>
    ['message-senders', instanceId, chat] as const,
  // Share the sidebar's server-stats query rather than issuing a duplicate
  // /server/stats request under a second key.
  flags: ['server-stats'] as const,
};
