import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import { ApiError } from '@/services/api/client';
import * as aiApi from '@/services/api/aiagent';
import AISection from './AISection';

vi.mock('@/services/api/aiagent', async (original) => ({
  ...(await original<typeof aiApi>()),
  getAIConfig: vi.fn(),
  createAIConfig: vi.fn(),
  updateAIConfig: vi.fn(),
  deleteAIConfig: vi.fn(),
  listAISessions: vi.fn(),
  deleteAISession: vi.fn(),
}));

const EXISTING: aiApi.AIConfig = {
  id: 'ai-1',
  instanceId: 'inst-1',
  enabled: true,
  provider: 'openai',
  name: 'Atendente',
  baseUrl: 'https://api.openai.com/v1',
  apiKeyConfigured: true,
  model: 'gpt-4o-mini',
  systemPrompt: 'Seja breve',
  contextMessages: 12,
  temperature: 0.7,
  maxTokens: 0,
  timeoutMs: 30000,
  ignoreGroups: true,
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

async function typeInto(el: HTMLInputElement | HTMLTextAreaElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')!.set!;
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

function buttonByText(text: string): HTMLButtonElement {
  const btn = [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
    b.textContent?.includes(text)
  );
  if (!btn) throw new Error(`no button with text ${text}`);
  return btn;
}

describe('AISection', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    ui = mountUI();
    vi.mocked(aiApi.listAISessions).mockResolvedValue([]);
    vi.mocked(aiApi.createAIConfig).mockResolvedValue(EXISTING);
    vi.mocked(aiApi.updateAIConfig).mockResolvedValue(EXISTING);
    vi.mocked(aiApi.deleteAIConfig).mockResolvedValue(undefined);
  });

  afterEach(() => {
    ui.unmount();
    vi.clearAllMocks();
    localStorage.clear();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <AISection token="tok" />
        </I18nProvider>
      );
    });
    await flush();
  };

  it('creates an OpenAI-compatible agent from an empty state', async () => {
    vi.mocked(aiApi.getAIConfig).mockRejectedValue(
      new ApiError('ai config not found', { status: 404 })
    );
    await render();

    await typeInto(inputByPlaceholder('https://api.openai.com/v1'), 'https://llm.example.com/v1');
    await typeInto(inputByPlaceholder('gpt-4o-mini'), 'llama-3.1');
    const apiKey = document.querySelector<HTMLInputElement>('input[type="password"]')!;
    await typeInto(apiKey, 'sk-secret');

    await act(async () => {
      buttonByText('Salvar IA').click();
    });
    await flush();

    expect(aiApi.createAIConfig).toHaveBeenCalledWith(
      'tok',
      expect.objectContaining({
        enabled: true,
        provider: 'openai',
        baseUrl: 'https://llm.example.com/v1',
        model: 'llama-3.1',
        apiKey: 'sk-secret',
        contextMessages: 12,
        ignoreGroups: true,
      })
    );
    expect(aiApi.updateAIConfig).not.toHaveBeenCalled();
  });

  it('updates an existing Dify config without resending the stored key', async () => {
    const dify = {
      ...EXISTING,
      provider: 'dify',
      baseUrl: 'https://dify.example.com/v1',
      apiKeyConfigured: true,
    };
    vi.mocked(aiApi.getAIConfig).mockResolvedValue(dify);
    vi.mocked(aiApi.updateAIConfig).mockResolvedValue(dify);
    vi.mocked(aiApi.listAISessions).mockResolvedValue([
      {
        id: 'sess-1',
        instanceId: 'inst-1',
        remoteJid: '5511999999999@s.whatsapp.net',
        conversationId: 'conv-9',
        createdAt: '2026-01-01T00:00:00Z',
        updatedAt: '2026-01-01T00:00:00Z',
      },
    ]);
    await render();
    await flush();

    expect(document.querySelector<HTMLInputElement>('input[type="password"]')?.placeholder)
      .toContain('já salva');
    expect(document.body.textContent).toContain('conv-9');
    await act(async () => {
      buttonByText('Salvar IA').click();
    });
    await flush();

    expect(aiApi.updateAIConfig).toHaveBeenCalledWith(
      'tok',
      'ai-1',
      expect.objectContaining({
        provider: 'dify',
        baseUrl: 'https://dify.example.com/v1',
        apiKey: undefined,
      })
    );

    vi.mocked(aiApi.deleteAISession).mockResolvedValue(undefined);
    await act(async () => {
      buttonByText('Limpar').click();
    });
    await flush();
    expect(aiApi.deleteAISession).toHaveBeenCalledWith('tok', 'sess-1');
  });

  it('switches provider to webhook and deletes the config after confirmation', async () => {
    vi.mocked(aiApi.getAIConfig).mockResolvedValue(EXISTING);
    await render();
    await flush();

    const webhookTab = [...document.querySelectorAll<HTMLButtonElement>('button[role="tab"]')].find(
      (b) => b.textContent?.includes('Webhook')
    )!;
    await act(async () => {
      webhookTab.click();
    });
    expect(document.body.textContent).toContain('POST JSON');

    await act(async () => {
      buttonByText('Remover IA').click();
    });
    await flush();
    const confirm = [...document.querySelectorAll<HTMLButtonElement>('button')]
      .filter((b) => b.textContent?.trim() === 'Remover IA')
      .pop();
    await act(async () => {
      confirm?.click();
    });
    await flush();
    expect(aiApi.deleteAIConfig).toHaveBeenCalledWith('tok', 'ai-1');
  });
});
