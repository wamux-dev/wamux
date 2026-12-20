import { act } from 'react';
import { mountUI, waitForUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import { ApiError } from '@/services/api/client';
import * as chatwootApi from '@/services/api/chatwoot';
import ChatwootSection from './ChatwootSection';

vi.mock('@/services/api/chatwoot', async (original) => ({
  ...(await original<typeof chatwootApi>()),
  getChatwootConfig: vi.fn(),
  createChatwootConfig: vi.fn(),
  updateChatwootConfig: vi.fn(),
  deleteChatwootConfig: vi.fn(),
  listChatwootSessions: vi.fn(),
  deleteChatwootSession: vi.fn(),
}));

const EXISTING: chatwootApi.ChatwootConfigResponse = {
  id: 'cfg-1',
  instanceId: 'inst-1',
  enabled: true,
  baseUrl: 'https://cw.example.com',
  accountId: 2,
  inboxId: 7,
  markAsReadOnPhoneReply: true,
  tokenConfigured: true,
  webhookSecretConfigured: false,
  signMessages: false,
  signDelimiter: "\n",
  conversationPending: false,
  reopenConversation: false,
  ignoreJids: "",
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

const flush = async () => {
  await act(async () => {
    await Promise.resolve();
  });
  await act(async () => {
    await Promise.resolve();
  });
};

async function typeInto(el: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(
    window.HTMLInputElement.prototype,
    'value'
  )!.set!;
  await act(async () => {
    setter.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

function inputByPlaceholder(text: string): HTMLInputElement {
  const el = document.querySelector<HTMLInputElement>(`input[placeholder="${text}"]`);
  if (!el) throw new Error(`no input with placeholder ${text}`);
  return el;
}

function numberInputs(): HTMLInputElement[] {
  return [...document.querySelectorAll<HTMLInputElement>('input[type="number"]')];
}

function passwordInputs(): HTMLInputElement[] {
  return [...document.querySelectorAll<HTMLInputElement>('input[type="password"]')];
}

function buttonByText(text: string): HTMLButtonElement {
  const btn = [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
    b.textContent?.includes(text)
  );
  if (!btn) throw new Error(`no button with text ${text}`);
  return btn;
}

describe('ChatwootSection', () => {
  let ui: MountedUI;

  beforeEach(() => {
    ui = mountUI();
    vi.mocked(chatwootApi.listChatwootSessions).mockResolvedValue([]);
    vi.mocked(chatwootApi.createChatwootConfig).mockResolvedValue({
      ...EXISTING,
      tokenConfigured: true,
    });
    vi.mocked(chatwootApi.updateChatwootConfig).mockResolvedValue(EXISTING);
  });

  afterEach(() => {
    ui.unmount();
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <ChatwootSection token="tok" instanceId="inst-1" />
        </I18nProvider>
      );
    });
    await flush();
  };

  it('creates a config when none exists, keeping secret fields write-only after save', async () => {
    vi.mocked(chatwootApi.getChatwootConfig).mockRejectedValue(
      new ApiError('chatwoot config not found', { status: 404 })
    );
    await render();

    await typeInto(inputByPlaceholder('https://app.chatwoot.com'), 'https://cw.example.com');
    await typeInto(numberInputs()[0], '2');
    await typeInto(numberInputs()[1], '7');
    await typeInto(passwordInputs()[0], 'cw-token');

    const webhook = document.querySelector<HTMLInputElement>('input[readonly]');
    expect(webhook?.value).toContain('/chatwoot/webhook/inst-1');

    await act(async () => {
      buttonByText('Save Chatwoot').click();
    });
    await flush();

    expect(chatwootApi.createChatwootConfig).toHaveBeenCalledWith('tok', {
      enabled: true,
      baseUrl: 'https://cw.example.com',
      accountId: 2,
      inboxId: 7,
      markAsReadOnPhoneReply: true,
      token: 'cw-token',
      webhookSecret: undefined,
      signMessages: false,
      signDelimiter: '\n',
      conversationPending: false,
      reopenConversation: false,
      ignoreJids: '',
    });
    expect(chatwootApi.updateChatwootConfig).not.toHaveBeenCalled();
    // After save the token field is cleared and shows the "stored" hint.
    await waitForUI(() => {
      expect(passwordInputs()[0].placeholder).toContain('Token already saved');
    });
  });

  it('loads an existing config and saves without touching stored secrets', async () => {
    vi.mocked(chatwootApi.getChatwootConfig).mockResolvedValue(EXISTING);
    vi.mocked(chatwootApi.listChatwootSessions).mockResolvedValue([
      {
        id: 'sess-1',
        instanceId: 'inst-1',
        configId: 'cfg-1',
        remoteJid: '5511999999999@s.whatsapp.net',
        pushName: 'Maria',
        contactId: 42,
        conversationId: 99,
      },
    ]);
    await render();
    await flush();
    await flush();

    expect(inputByPlaceholder('https://app.chatwoot.com').value).toBe(
      'https://cw.example.com'
    );
    expect(passwordInputs()[0].placeholder).toContain('Token already saved');
    expect(document.body.textContent).toContain('Maria');

    await act(async () => {
      buttonByText('Save Chatwoot').click();
    });
    await flush();

    expect(chatwootApi.updateChatwootConfig).toHaveBeenCalledWith('tok', 'cfg-1', {
      enabled: true,
      baseUrl: 'https://cw.example.com',
      accountId: 2,
      inboxId: 7,
      markAsReadOnPhoneReply: true,
      token: undefined,
      webhookSecret: undefined,
      signMessages: false,
      signDelimiter: '\n',
      conversationPending: false,
      reopenConversation: false,
      ignoreJids: '',
    });
    expect(chatwootApi.createChatwootConfig).not.toHaveBeenCalled();
  });

  it('can turn off marking conversations read on phone replies', async () => {
    vi.mocked(chatwootApi.getChatwootConfig).mockResolvedValue(EXISTING);
    await render();
    await flush();
    await flush();

    const markAsRead = document.querySelector<HTMLInputElement>('#markAsReadOnPhoneReply');
    expect(markAsRead?.checked).toBe(true);
    await act(async () => {
      markAsRead?.click();
    });
    await act(async () => {
      buttonByText('Save Chatwoot').click();
    });
    await flush();

    expect(chatwootApi.updateChatwootConfig).toHaveBeenCalledWith('tok', 'cfg-1', {
      enabled: true,
      baseUrl: 'https://cw.example.com',
      accountId: 2,
      inboxId: 7,
      markAsReadOnPhoneReply: false,
      token: undefined,
      webhookSecret: undefined,
      signMessages: false,
      signDelimiter: '\n',
      conversationPending: false,
      reopenConversation: false,
      ignoreJids: '',
    });
  });

  it('refuses to save an incomplete form', async () => {
    vi.mocked(chatwootApi.getChatwootConfig).mockRejectedValue(
      new ApiError('chatwoot config not found', { status: 404 })
    );
    await render();

    await act(async () => {
      buttonByText('Save Chatwoot').click();
    });
    await flush();

    expect(chatwootApi.createChatwootConfig).not.toHaveBeenCalled();
    expect(chatwootApi.updateChatwootConfig).not.toHaveBeenCalled();
  });

  it('unlinks a session', async () => {
    vi.mocked(chatwootApi.getChatwootConfig).mockResolvedValue(EXISTING);
    vi.mocked(chatwootApi.listChatwootSessions).mockResolvedValue([
      {
        id: 'sess-1',
        instanceId: 'inst-1',
        configId: 'cfg-1',
        remoteJid: '5511999999999@s.whatsapp.net',
        pushName: 'Maria',
        contactId: 42,
        conversationId: 99,
      },
    ]);
    vi.mocked(chatwootApi.deleteChatwootSession).mockResolvedValue(undefined);
    await render();
    await flush();
    await flush();
    await act(async () => {
      buttonByText('Unlink').click();
    });
    await flush();

    expect(chatwootApi.deleteChatwootSession).toHaveBeenCalledWith('tok', 'sess-1');
    expect(document.body.textContent).not.toContain('Maria');
  });
});
