import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as messagesApi from '@/services/api/messages';
import { mountUI, type MountedUI } from '@/test/render';

import MediaRecoveryPanel from './MediaRecoveryPanel';

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

vi.mock('@/services/api/messages', async (original) => ({
  ...(await original<typeof messagesApi>()),
  getMediaAudit: vi.fn(),
  listMediaRecoveryJobs: vi.fn(),
  listHistorySyncJobs: vi.fn(),
  startMediaAudit: vi.fn(),
  cancelMediaAudit: vi.fn(),
  createHistorySyncJob: vi.fn(),
  cancelHistorySyncJob: vi.fn(),
  resumeHistorySyncJob: vi.fn(),
}));

const idleAudit: messagesApi.MediaAuditState = {
  status: 'idle',
  updated_at: '2026-01-02T10:00:00Z',
  totals: { chats: 0, total: 0, recoverable: 0, needs_history_sync: 0, unavailable: 0 },
  chats: [],
  recover: true,
  limit: 20,
  processed: 0,
  recovered: 0,
  pending: 0,
  unavailable: 0,
  errors: 0,
};

const doneAudit: messagesApi.MediaAuditState = {
  ...idleAudit,
  status: 'completed',
  totals: { chats: 1, total: 4, recoverable: 2, needs_history_sync: 1, unavailable: 1 },
  chats: [
    {
      chat_jid: '5511999999999@s.whatsapp.net',
      total: 4,
      recoverable: 2,
      needs_history_sync: 1,
      unavailable: 1,
      processed: 2,
      recovered: 1,
      pending: 1,
      unavailable_result: 1,
      errors: 0,
      status: 'pending',
    },
  ],
  processed: 2,
  recovered: 1,
  pending: 1,
  unavailable: 1,
};

describe('MediaRecoveryPanel', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    vi.mocked(messagesApi.getMediaAudit).mockReset().mockResolvedValue(doneAudit);
    vi.mocked(messagesApi.listMediaRecoveryJobs).mockReset().mockResolvedValue([]);
    vi.mocked(messagesApi.listHistorySyncJobs).mockReset().mockResolvedValue([]);
    vi.mocked(messagesApi.startMediaAudit)
      .mockReset()
      .mockResolvedValue({ ...doneAudit, status: 'running' });
    vi.mocked(messagesApi.cancelMediaAudit)
      .mockReset()
      .mockResolvedValue({ ...doneAudit, status: 'cancelled' });
    vi.mocked(messagesApi.createHistorySyncJob).mockReset().mockResolvedValue({
      job_id: 'sync-1',
      instance_id: 'inst-1',
      chat: '5511888888888@s.whatsapp.net',
      status: 'queued',
      count: 50,
      attempts: 0,
      created_at: '2026-01-02T10:00:00Z',
      updated_at: '2026-01-02T10:00:00Z',
    });
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    ui.host.remove();
    document.body.innerHTML = '';
    localStorage.clear();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <MediaRecoveryPanel token="token" instanceId="inst-1" />
        </I18nProvider>
      );
      await Promise.resolve();
    });
  };

  it('loads audit diagnostics, renders totals/chats, and starts/cancels a scan', async () => {
    await render();
    expect(document.body.textContent).toContain('Nenhuma auditoria executada ainda.');
    const refresh = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizar diagnóstico')
    ) as HTMLButtonElement;
    await act(async () => refresh.click());
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(messagesApi.getMediaAudit).toHaveBeenCalledWith('token');
    expect(document.body.textContent).toContain('Auditoria concluída');
    expect(document.body.textContent).toContain('5511999999999@s.whatsapp.net');
    expect(document.body.textContent).toContain('Recuperáveis');

    vi.mocked(messagesApi.getMediaAudit).mockResolvedValue({
      ...doneAudit,
      status: 'running',
    });
    const scan = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Escanear e recuperar')
    ) as HTMLButtonElement;
    await act(async () => scan.click());
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(messagesApi.startMediaAudit).toHaveBeenCalledWith('token', {
      limit: 20,
      recover: true,
    });
    const cancel = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Cancelar auditoria')
    ) as HTMLButtonElement;
    expect(cancel).toBeTruthy();
    await act(async () => cancel.click());
    await act(async () => {
      await Promise.resolve();
    });
    expect(messagesApi.cancelMediaAudit).toHaveBeenCalledWith('token');
  });

  it('queues and resumes background history-sync jobs', async () => {
    vi.mocked(messagesApi.listHistorySyncJobs).mockResolvedValue([
      {
        job_id: 'sync-1',
        instance_id: 'inst-1',
        chat: '5511888888888@s.whatsapp.net',
        status: 'timeout',
        count: 50,
        attempts: 1,
        error: 'timed out',
        created_at: '2026-01-02T10:00:00Z',
        updated_at: '2026-01-02T10:00:00Z',
      },
    ]);
    vi.mocked(messagesApi.resumeHistorySyncJob).mockResolvedValue({
      job_id: 'sync-1',
      instance_id: 'inst-1',
      chat: '5511888888888@s.whatsapp.net',
      status: 'queued',
      count: 50,
      attempts: 1,
      created_at: '2026-01-02T10:00:00Z',
      updated_at: '2026-01-02T10:00:00Z',
    });
    await render();
    const refresh = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Atualizar diagnóstico')
    ) as HTMLButtonElement;
    await act(async () => refresh.click());
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(document.body.textContent).toContain('timeout');

    const resume = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Retomar')
    ) as HTMLButtonElement;
    expect(resume).toBeTruthy();
    await act(async () => resume.click());
    await act(async () => {
      await Promise.resolve();
    });
    expect(messagesApi.resumeHistorySyncJob).toHaveBeenCalledWith('token', 'sync-1');

    const input = document.querySelector<HTMLInputElement>(
      'input[aria-label="JID da conversa (ex.: 5511999999999@s.whatsapp.net)"]'
    ) as HTMLInputElement;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(
        input,
        '5511777777777@s.whatsapp.net'
      );
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    const queue = [...document.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Enfileirar sincronização')
    ) as HTMLButtonElement;
    await act(async () => queue.click());
    await act(async () => {
      await Promise.resolve();
    });
    expect(messagesApi.createHistorySyncJob).toHaveBeenCalledWith('token', {
      chat: '5511777777777@s.whatsapp.net',
      count: 50,
    });
  });
});
