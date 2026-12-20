import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  clearQueuedSendsForTests,
  deleteQueuedBlob,
  enqueueQueuedSend,
  isQueueableSendError,
  listQueuedSends,
  loadQueuedBlob,
  removeQueuedSend,
  saveQueuedBlob,
  subscribeSendQueue,
  updateQueuedSend,
} from './sendQueue';

afterEach(() => {
  localStorage.clear();
  clearQueuedSendsForTests();
  vi.restoreAllMocks();
});

describe('offline send queue', () => {
  it('stores, updates, orders and removes queued sends per instance', () => {
    const listener = vi.fn();
    const unsubscribe = subscribeSendQueue(listener);
    const first = enqueueQueuedSend({
      instanceId: 'inst',
      chat: '5511@s.whatsapp.net',
      kind: 'text',
      text: 'one',
    });
    const second = enqueueQueuedSend({
      instanceId: 'inst',
      chat: '5512@s.whatsapp.net',
      kind: 'media',
      text: 'caption',
      fileName: 'a.jpg',
      fileType: 'image/jpeg',
      fileSize: 4,
    });
    expect(listQueuedSends('inst').map((item) => item.id)).toEqual([first.id, second.id]);
    expect(listQueuedSends('inst', '5511@s.whatsapp.net')).toHaveLength(1);
    expect(listQueuedSends('other')).toEqual([]);

    updateQueuedSend('inst', first.id, { status: 'failed', attempts: 2, error: 'offline' });
    expect(listQueuedSends('inst')[0]).toMatchObject({
      status: 'failed',
      attempts: 2,
      error: 'offline',
    });
    removeQueuedSend('inst', first.id);
    expect(listQueuedSends('inst').map((item) => item.id)).toEqual([second.id]);
    expect(listener).toHaveBeenCalled();
    unsubscribe();
  });

  it('keeps media blobs in memory when IndexedDB is unavailable', async () => {
    await saveQueuedBlob('q1', new Blob(['image'], { type: 'image/jpeg' }));
    const blob = await loadQueuedBlob('q1');
    expect(blob).toBeTruthy();
    expect(blob?.size).toBe(5);
    await deleteQueuedBlob('q1');
    expect(await loadQueuedBlob('q1')).toBeUndefined();
  });

  it('queues only transport-level failures', () => {
    Object.defineProperty(navigator, 'onLine', { value: true, configurable: true });
    expect(
      isQueueableSendError({ code: 'ERR_NETWORK', isAxiosError: true, message: 'Network Error' })
    ).toBe(true);
    expect(
      isQueueableSendError({
        code: 'ECONNABORTED',
        isAxiosError: true,
        message: 'timeout of 0ms exceeded',
      })
    ).toBe(true);
    expect(
      isQueueableSendError({
        response: { status: 400 },
        isAxiosError: true,
        message: 'Request failed with status code 400',
      })
    ).toBe(false);
    Object.defineProperty(navigator, 'onLine', { value: false, configurable: true });
    expect(isQueueableSendError({ response: { status: 500 }, message: 'server error' })).toBe(true);
  });
});
