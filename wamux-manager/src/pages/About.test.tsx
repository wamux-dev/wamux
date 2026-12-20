import { act } from 'react';
import { mountUI, waitForUI, type MountedUI } from '@/test/render';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import { DarkModeProvider } from '@/contexts/ThemeContext';
import * as serverApi from '@/services/api/server';
import About from './About';

vi.mock('@/services/api/server', async (original) => ({
  ...(await original<typeof serverApi>()),
  fetchServerStats: vi.fn(),
}));

const STATS: serverApi.ServerStats = {
  system: { version: '1.4.2', goVersion: 'go1.26' },
  messages: {},
  build: { commit: 'abcdef1234567890', commitDate: '2026-12-17T02:00:00Z' },
  config: [
    { key: 'DATABASE_SAVE_MESSAGES', value: 'true' },
    { key: 'WEBHOOK_BASE64_MAX_BYTES', value: '5 MiB' },
  ],
};

describe('About page', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'pt');
    vi.mocked(serverApi.fetchServerStats).mockResolvedValue(STATS);
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    vi.clearAllMocks();
    localStorage.clear();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
          <I18nProvider>
            <DarkModeProvider>
              <About />
            </DarkModeProvider>
          </I18nProvider>
        </QueryClientProvider>
      );
    });
    await act(async () => {
      await Promise.resolve();
    });
  };

  it('shows the build version, commit hash/date and safe effective config', async () => {
    await render();
    await waitForUI(() => {
      expect(document.body.textContent).toContain('abcdef1');
    });
    const text = document.body.textContent ?? '';
    expect(text).toContain('1.4.2');
    expect(text).toContain('2026');
    expect(text).toContain('DATABASE_SAVE_MESSAGES');
    expect(text).toContain('true');
    expect(text).toContain('WEBHOOK_BASE64_MAX_BYTES');
    expect(text).toContain('5 MiB');
    expect(text).toContain('Persiste mensagens no banco');
    expect(text).toContain('Build em execução');
    expect(text).toContain('Aparência');
    expect(text).toContain('Confortável');
  });

  it('renders the translated About page in Spanish', async () => {
    localStorage.setItem('wamux-lang', 'es');
    await render();
    await waitForUI(() => {
      expect(document.body.textContent).toContain('Acerca de');
    });
    expect(document.body.textContent).toContain('Compilación en ejecución');
  });
});
