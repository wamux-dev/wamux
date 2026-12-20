import type { QuotedPayload } from '@/services/api/messages';

export type QueuedSendStatus = 'queued' | 'sending' | 'failed';

export interface QueuedSend {
  id: string;
  instanceId: string;
  chat: string;
  kind: 'text' | 'media';
  text: string;
  quoted?: QuotedPayload;
  fileName?: string;
  fileType?: string;
  fileSize?: number;
  /** True for a WhatsApp Status post (status@broadcast) rather than a chat message. */
  statusPost?: boolean;
  status: QueuedSendStatus;
  attempts: number;
  error?: string;
  createdAt: number;
  lastAttemptAt?: number;
}

const STORAGE_PREFIX = 'wamux-send-queue:';
const DB_NAME = 'wamux-send-queue';
const STORE_NAME = 'blobs';
const listeners = new Set<() => void>();
const memoryBlobs = new Map<string, Blob>();

function storageKey(instanceId: string): string {
  return `${STORAGE_PREFIX}${instanceId}`;
}

function notify() {
  for (const listener of listeners) listener();
}

export function subscribeSendQueue(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function readAll(instanceId: string): QueuedSend[] {
  try {
    const raw = localStorage.getItem(storageKey(instanceId));
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is QueuedSend =>
        Boolean(item) &&
        typeof item === 'object' &&
        typeof (item as QueuedSend).id === 'string' &&
        typeof (item as QueuedSend).chat === 'string' &&
        typeof (item as QueuedSend).text === 'string'
    );
  } catch {
    return [];
  }
}

function writeAll(instanceId: string, items: QueuedSend[]) {
  try {
    if (items.length === 0) localStorage.removeItem(storageKey(instanceId));
    else localStorage.setItem(storageKey(instanceId), JSON.stringify(items));
  } catch {
    // Local storage full/blocked: the in-memory UI still hides the item after
    // delivery, and a reload simply loses the queued record.
  }
  notify();
}

export function listQueuedSends(instanceId: string, chat?: string): QueuedSend[] {
  if (!instanceId) return [];
  const items = readAll(instanceId).sort((a, b) => a.createdAt - b.createdAt);
  return chat ? items.filter((item) => item.chat === chat) : items;
}

export function enqueueQueuedSend(input: {
  instanceId: string;
  chat: string;
  kind: 'text' | 'media';
  text: string;
  quoted?: QuotedPayload;
  fileName?: string;
  fileType?: string;
  fileSize?: number;
  statusPost?: boolean;
}): QueuedSend {
  const item: QueuedSend = {
    id: `queue-${Date.now()}-${Math.random().toString(36).slice(2)}`,
    instanceId: input.instanceId,
    chat: input.chat,
    kind: input.kind,
    text: input.text,
    quoted: input.quoted,
    fileName: input.fileName,
    fileType: input.fileType,
    fileSize: input.fileSize,
    statusPost: input.statusPost,
    status: 'queued',
    attempts: 0,
    createdAt: Date.now(),
  };
  const all = readAll(input.instanceId);
  all.push(item);
  // Keep the queue bounded; drop the oldest failed entry if runaway retries
  // filled local storage.
  while (all.length > 100) {
    const index = all.findIndex((entry) => entry.status === 'failed');
    if (index < 0) all.shift();
    else all.splice(index, 1);
  }
  writeAll(input.instanceId, all);
  return item;
}

export function updateQueuedSend(
  instanceId: string,
  id: string,
  patch: Partial<Omit<QueuedSend, 'id' | 'instanceId'>>
): QueuedSend | undefined {
  const all = readAll(instanceId);
  const index = all.findIndex((item) => item.id === id);
  if (index < 0) return undefined;
  all[index] = { ...all[index], ...patch };
  writeAll(instanceId, all);
  return all[index];
}

export function removeQueuedSend(instanceId: string, id: string): void {
  const all = readAll(instanceId).filter((item) => item.id !== id);
  writeAll(instanceId, all);
  void deleteQueuedBlob(id);
}

export function isOnline(): boolean {
  return typeof navigator === 'undefined' || navigator.onLine !== false;
}

/**
 * A failed request is queued only when it may have failed before reaching the
 * server (offline, network error, or timeout). HTTP validation errors are real
 * failures and are shown to the user instead of being retried later.
 */
export function isQueueableSendError(error: unknown): boolean {
  if (!isOnline()) return true;
  const candidate = error as {
    code?: string;
    response?: unknown;
    message?: string;
    isAxiosError?: boolean;
  };
  const code = String(candidate?.code || '').toUpperCase();
  if (code === 'ERR_NETWORK' || code === 'ECONNABORTED' || code === 'ETIMEDOUT') return true;
  if (candidate?.isAxiosError && !candidate.response) return true;
  const message = String(candidate?.message || '').toLowerCase();
  return message.includes('network error') || message.includes('timeout');
}

async function openBlobDb(): Promise<IDBDatabase | null> {
  if (typeof indexedDB === 'undefined') return null;
  return new Promise((resolve) => {
    try {
      const request = indexedDB.open(DB_NAME, 1);
      request.onupgradeneeded = () => {
        const db = request.result;
        if (!db.objectStoreNames.contains(STORE_NAME)) db.createObjectStore(STORE_NAME);
      };
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => resolve(null);
    } catch {
      resolve(null);
    }
  });
}

export async function saveQueuedBlob(id: string, blob: Blob): Promise<void> {
  memoryBlobs.set(id, blob);
  const db = await openBlobDb();
  if (!db) return;
  await new Promise<void>((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).put(blob, id);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    } catch {
      resolve();
    }
  });
  db.close();
}

export async function loadQueuedBlob(id: string): Promise<Blob | undefined> {
  const memory = memoryBlobs.get(id);
  if (memory) return memory;
  const db = await openBlobDb();
  if (!db) return undefined;
  const blob = await new Promise<Blob | undefined>((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const request = tx.objectStore(STORE_NAME).get(id);
      request.onsuccess = () =>
        resolve(request.result instanceof Blob ? request.result : undefined);
      request.onerror = () => resolve(undefined);
    } catch {
      resolve(undefined);
    }
  });
  db.close();
  if (blob) memoryBlobs.set(id, blob);
  return blob;
}

export async function deleteQueuedBlob(id: string): Promise<void> {
  memoryBlobs.delete(id);
  const db = await openBlobDb();
  if (!db) return;
  await new Promise<void>((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).delete(id);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
      tx.onabort = () => resolve();
    } catch {
      resolve();
    }
  });
  db.close();
}

export function clearQueuedSendsForTests(): void {
  memoryBlobs.clear();
}
