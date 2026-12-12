import { describe, expect, it } from 'vitest';

import type { InstanceEvent } from '@/types/messages';
import { notificationForEvent } from './notifications';

const messageEvent = (over: Partial<InstanceEvent> = {}): InstanceEvent => ({
  queue: 'inst-1.message',
  event: 'Message',
  data: {
    Info: { Chat: '5511999999999@s.whatsapp.net', ID: 'M1' },
    Message: { conversation: 'hello there' },
  },
  raw: {
    event: 'Message',
    instanceId: 'inst-1',
    instanceName: 'Desk',
    data: {
      Info: { Chat: '5511999999999@s.whatsapp.net', ID: 'M1' },
      Message: { conversation: 'hello there' },
    },
  },
  ...over,
});

describe('notificationForEvent', () => {
  it('builds title/body/chat from a Message event', () => {
    const note = notificationForEvent(messageEvent(), 1);

    expect(note?.title).toBe('Desk');
    expect(note?.chat).toBe('5511999999999@s.whatsapp.net');
    expect(note?.instanceId).toBe('inst-1');
    expect(note?.body).toContain('hello');
  });

  it('ignores non-message events and events without a chat', () => {
    expect(notificationForEvent(messageEvent({ event: 'Receipt' }), 1)).toBeNull();
    expect(
      notificationForEvent(
        messageEvent({
          raw: { event: 'Message', instanceId: 'i', data: { Message: { conversation: 'x' } } },
          data: { Message: { conversation: 'x' } },
        }),
        2
      )
    ).toBeNull();
  });
});
