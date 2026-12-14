import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as typebotApi from '@/services/api/typebot';
import TypebotSection from './TypebotSection';

vi.mock('@/services/api/typebot', async (original) => ({
  ...(await original<typeof typebotApi>()),
  listTypebotBots: vi.fn(),
  createTypebotBot: vi.fn(),
  updateTypebotBot: vi.fn(),
  deleteTypebotBot: vi.fn(),
  listTypebotSessions: vi.fn(),
  updateTypebotSessionStatus: vi.fn(),
  deleteTypebotSession: vi.fn(),
}));

const BOT: typebotApi.TypebotConfig = {
  id: 'bot-1',
  instanceId: 'inst-1',
  enabled: true,
  description: 'Atendimento',
  url: 'https://viewer.example.com',
  typebot: 'meu-fluxo',
  expire: 30,
  keywordFinish: '#sair',
  unknownMessage: 'Não entendi',
  delayMessage: 500,
  listeningFromMe: false,
  stopBotFromMe: true,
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

function buttonByText(text: string): HTMLButtonElement {
  const btn = [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
    b.textContent?.includes(text)
  );
  if (!btn) throw new Error(`no button with text ${text}`);
  return btn;
}

describe('TypebotSection', () => {
  let ui: MountedUI;

  beforeEach(() => {
    ui = mountUI();
    vi.mocked(typebotApi.listTypebotSessions).mockResolvedValue([]);
    vi.mocked(typebotApi.createTypebotBot).mockResolvedValue(BOT);
    vi.mocked(typebotApi.updateTypebotBot).mockResolvedValue(BOT);
    vi.mocked(typebotApi.updateTypebotSessionStatus).mockResolvedValue(undefined);
    vi.mocked(typebotApi.deleteTypebotSession).mockResolvedValue(undefined);
  });

  afterEach(() => {
    ui.unmount();
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <TypebotSection token="tok" />
        </I18nProvider>
      );
    });
    await flush();
  };

  it('creates a bot when none exists', async () => {
    vi.mocked(typebotApi.listTypebotBots).mockResolvedValue([]);
    await render();

    await typeInto(inputByPlaceholder('https://viewer.typebot.io'), 'https://viewer.example.com');
    await typeInto(inputByPlaceholder('meu-fluxo'), 'meu-fluxo');

    await act(async () => {
      buttonByText('Save Typebot').click();
    });
    await flush();

    expect(typebotApi.createTypebotBot).toHaveBeenCalledWith('tok', {
      enabled: true,
      description: '',
      url: 'https://viewer.example.com',
      typebot: 'meu-fluxo',
      expire: 0,
      keywordFinish: '',
      unknownMessage: '',
      delayMessage: 0,
      listeningFromMe: false,
      stopBotFromMe: true,
    });
    expect(typebotApi.updateTypebotBot).not.toHaveBeenCalled();
  });

  it('edits the first enabled bot and pauses a session in place', async () => {
    vi.mocked(typebotApi.listTypebotBots).mockResolvedValue([
      { ...BOT, id: 'bot-off', enabled: false, url: 'https://off.example.com' },
      BOT,
    ]);
    vi.mocked(typebotApi.listTypebotSessions).mockResolvedValue([
      {
        id: 'sess-1',
        instanceId: 'inst-1',
        typebotId: 'bot-1',
        remoteJid: '5511999999999@s.whatsapp.net',
        pushName: 'Maria',
        sessionId: 's1',
        status: 'opened',
        awaitUser: false,
        msgCount: 2,
      },
    ]);
    await render();
    await flush();

    // The enabled bot wins over the earlier disabled one.
    expect(inputByPlaceholder('https://viewer.typebot.io').value).toBe(
      'https://viewer.example.com'
    );
    expect(document.body.textContent).toContain('Maria');

    await act(async () => {
      buttonByText('Save Typebot').click();
    });
    await flush();
    expect(typebotApi.updateTypebotBot).toHaveBeenCalledWith(
      'tok',
      'bot-1',
      expect.objectContaining({ url: 'https://viewer.example.com', typebot: 'meu-fluxo', expire: 30 })
    );
    expect(typebotApi.createTypebotBot).not.toHaveBeenCalled();

    await act(async () => {
      buttonByText('Pause').click();
    });
    await flush();
    expect(typebotApi.updateTypebotSessionStatus).toHaveBeenCalledWith('tok', 'sess-1', 'paused');
    expect(document.body.textContent).toContain('paused');
    expect(document.body.textContent).toContain('Resume');
  });

  it('refuses to save without url and flow', async () => {
    vi.mocked(typebotApi.listTypebotBots).mockResolvedValue([]);
    await render();

    await act(async () => {
      buttonByText('Save Typebot').click();
    });
    await flush();

    expect(typebotApi.createTypebotBot).not.toHaveBeenCalled();
    expect(typebotApi.updateTypebotBot).not.toHaveBeenCalled();
  });
});
