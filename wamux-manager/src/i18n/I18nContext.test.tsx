import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider, useI18n } from './I18nContext';
import type { Lang } from './translations';

function Probe() {
  const { lang, locale, setLang, t } = useI18n();
  return (
    <div>
      <span data-testid="lang">{lang}</span>
      <span data-testid="locale">{locale}</span>
      <span data-testid="translated">{t('common.cancel')}</span>
      <button onClick={() => setLang('es')}>es</button>
      <button onClick={() => setLang('fr')}>fr</button>
      <button data-lang="pt" onClick={() => setLang('pt' as Lang)}>
        pt
      </button>
    </div>
  );
}

describe('I18nProvider', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.clear();
    vi.stubGlobal('navigator', { language: 'pt-BR' });
    ui = mountUI();
  });

  afterEach(() => {
    ui.unmount();
    localStorage.clear();
    vi.unstubAllGlobals();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <Probe />
        </I18nProvider>
      );
    });
  };

  const click = async (label: string) => {
    const button = [...document.querySelectorAll('button')].find(
      (b) => (b.textContent ?? '').trim() === label
    );
    await act(async () => {
      button?.click();
    });
  };

  it('updates <html lang> and the locale for es and fr', async () => {
    await render();
    expect(document.documentElement.lang).toBe('pt-BR');
    expect(document.body.textContent).toContain('Cancelar');

    await click('es');
    expect(document.documentElement.lang).toBe('es-ES');
    expect(document.querySelector('[data-testid="lang"]')?.textContent).toBe('es');
    expect(document.querySelector('[data-testid="translated"]')?.textContent).toBe('Cancelar');
    expect(localStorage.getItem('wamux-lang')).toBe('es');

    await click('fr');
    expect(document.documentElement.lang).toBe('fr-FR');
    expect(document.querySelector('[data-testid="lang"]')?.textContent).toBe('fr');
    expect(document.querySelector('[data-testid="translated"]')?.textContent).toBe('Annuler');
    expect(localStorage.getItem('wamux-lang')).toBe('fr');
  });
});
