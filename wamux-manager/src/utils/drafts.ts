/**
 * Per-chat composer drafts, persisted across reloads. One JSON map per
 * instance: { [chatJid]: draftText }. Attachments (Files) cannot persist
 * and stay session-only. All storage access is guarded — drafts are a
 * convenience, never a reason to break the composer.
 */

const KEY_PREFIX = 'wamux-drafts:';

function storageKey(instanceId: string): string {
  return `${KEY_PREFIX}${instanceId}`;
}

function readAll(instanceId: string): Record<string, string> {
  try {
    const raw = localStorage.getItem(storageKey(instanceId));
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
    const out: Record<string, string> = {};
    for (const [chat, text] of Object.entries(parsed)) {
      if (typeof text === 'string' && text !== '') out[chat] = text;
    }
    return out;
  } catch {
    return {};
  }
}

export function loadDraft(instanceId: string, chat: string): string {
  if (!instanceId || !chat) return '';
  return readAll(instanceId)[chat] ?? '';
}

export function saveDraft(instanceId: string, chat: string, text: string): void {
  if (!instanceId || !chat) return;
  try {
    const all = readAll(instanceId);
    if (text) all[chat] = text;
    else delete all[chat];
    localStorage.setItem(storageKey(instanceId), JSON.stringify(all));
  } catch {
    // Storage full/blocked: the in-memory draft still works for the session.
  }
}
